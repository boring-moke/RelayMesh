package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/netguard"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

const (
	streamReadHeaderTimeout = 15 * time.Second
	defaultDialTimeout      = 15 * time.Second
	minDialTimeout          = 200 * time.Millisecond
	maxDialTimeout          = 60 * time.Second
	agentSpliceBufSize      = 32 * 1024
)

var agentBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, agentSpliceBufSize)
		return &buf
	},
}

type writerOnly struct {
	io.Writer
}

type writeCloser interface {
	CloseWrite() error
}

func halfCloseWrite(c io.Closer) {
	if wc, ok := c.(writeCloser); ok {
		_ = wc.CloseWrite()
		return
	}
	_ = c.Close()
}

func (a *Agent) handleStream(ctx context.Context, stream *yamux.Stream) {
	defer stream.Close()

	_ = stream.SetReadDeadline(time.Now().Add(streamReadHeaderTimeout))
	req, err := protocol.ReadStreamOpenReq(stream)
	if err != nil {
		return
	}
	_ = stream.SetReadDeadline(time.Time{})

	switch req.Kind {
	case protocol.StreamKindPing:
		_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status: protocol.StatusOK,
		})
		return

	case protocol.StreamKindCatalogSync:
		a.handleCatalogSyncStream(stream)

	case protocol.StreamKindTCP:
		a.handleTCPStream(ctx, stream, req)

	case protocol.StreamKindAppTunnel:
		a.handleAppTunnelStream(ctx, stream, req)

	default:
		_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrBadRequest,
			ErrMsg: fmt.Sprintf("unsupported stream kind %d", req.Kind),
		})
	}
}

func (a *Agent) handleCatalogSyncStream(stream *yamux.Stream) {
	_ = stream.SetDeadline(time.Now().Add(streamReadHeaderTimeout))
	var snap appcatalog.CatalogSnapshot
	if err := protocol.ReadJSONFrame(stream, &snap); err != nil {
		_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrBadRequest,
			ErrMsg: "invalid catalog sync frame",
		})
		return
	}
	a.setAppCatalog(snap)
	a.telemetry.addLog("info", fmt.Sprintf("实时收到服务端应用服务列表更新（版本 v%d，共 %d 项应用）", snap.Version, len(snap.Apps)))
	_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
		Status: protocol.StatusOK,
	})

	// Push updated effective AllowedApps back to Relay so Master sees newly evaluated consent immediately.
	a.mu.Lock()
	sess := a.activeSess
	a.mu.Unlock()
	if sess != nil && !sess.IsClosed() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), metaUpdateStreamTimeout)
			defer cancel()
			_ = a.sendMetaUpdate(ctx, sess, protocol.AgentMetaUpdate{
				AllowedApps: a.AllowedAppIDs(),
				AppPolicies: a.SnapshotAppPolicies(),
			})
		}()
	}
}

func (a *Agent) handleAppTunnelStream(ctx context.Context, stream *yamux.Stream, req *protocol.StreamOpenReq) {
	appID, reqHost := appcatalog.DecodeAppStreamHost(req.Host)
	catSnap := a.AppCatalogSnapshot()
	policies := a.SnapshotAppPolicies()

	start := time.Now()
	targetHost, targetPort, appDef, err := appcatalog.ResolveAppTunnelTarget(catSnap.Apps, policies, appID, reqHost, req.Port)
	if err != nil {
		a.telemetry.blockedStreams.Add(1)
		a.telemetry.addLog("warn", fmt.Sprintf("已拒绝应用连接请求 [%s]: %v", appID, err))
		_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status:        protocol.StatusErrAppDenied,
			DialLatencyMs: elapsedMs(start),
			ErrMsg:        err.Error(),
		})
		return
	}

	// Built-in zero-config interactive Remote Desktop Control / Remote Shell services!
	if targetHost == "builtin" && targetPort == 0 {
		if a.remoteCtrlSem != nil {
			select {
			case a.remoteCtrlSem <- struct{}{}:
				defer func() { <-a.remoteCtrlSem }()
			default:
				a.telemetry.blockedStreams.Add(1)
				a.telemetry.addLog("warn", fmt.Sprintf("已拦截超出并发上限的远程控制连接 [%s]（最多同时允许 2 路交互远程控制）", appDef.Name))
				_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
					Status:        protocol.StatusErrRateLimited,
					DialLatencyMs: elapsedMs(start),
					ErrMsg:        "远端同时在线的远程控制会话已达安全上限 (2)，请先断开旧会话",
				})
				return
			}
		}
		if err := protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status:        protocol.StatusOK,
			DialLatencyMs: elapsedMs(start),
			BoundAddr:     "builtin:" + appDef.ID,
		}); err != nil {
			return
		}
		a.telemetry.totalStreams.Add(1)
		a.telemetry.activeStreams.Add(1)
		defer a.telemetry.activeStreams.Add(-1)

		switch appDef.AccessMode {
		case appcatalog.AccessModeRemoteDesktop:
			a.serveRemoteDesktop(ctx, stream)
		case appcatalog.AccessModeRemoteShell:
			a.serveRemoteShell(ctx, stream)
		}
		return
	}

	// Authorized loopback / LAN TCP application tunnel (e.g. RDP 3389, VNC 5900, SSH 22, or custom Plugin port).
	dialTimeout := clampDialTimeout(req.TimeoutMs)
	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()

	targetAddr := net.JoinHostPort(targetHost, strconv.Itoa(int(targetPort)))
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}
	appConn, err := dialer.DialContext(dialCtx, "tcp", targetAddr)
	if err != nil {
		a.telemetry.addLog("warn", fmt.Sprintf("应用隧道拨号失败 [%s -> %s]: %v", appDef.Name, targetAddr, err))
		_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status:        protocol.StatusErrDialFailed,
			DialLatencyMs: elapsedMs(start),
			ErrMsg:        fmt.Sprintf("连接本机应用端口 %s 失败: %v", targetAddr, err),
		})
		return
	}
	defer appConn.Close()

	if tcpConn, ok := appConn.(*net.TCPConn); ok {
		_ = tcpConn.SetNoDelay(true)
	}
	boundAddr := targetAddr
	if appConn.LocalAddr() != nil {
		boundAddr = appConn.LocalAddr().String()
	}
	if err := protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
		Status:        protocol.StatusOK,
		DialLatencyMs: elapsedMs(start),
		BoundAddr:     boundAddr,
	}); err != nil {
		return
	}

	a.telemetry.addLog("info", fmt.Sprintf("已放行应用连接 [%s -> %s]", appDef.Name, targetAddr))
	a.telemetry.totalStreams.Add(1)
	a.telemetry.activeStreams.Add(1)
	defer a.telemetry.activeStreams.Add(-1)

	tunCtx, tunCancel := context.WithCancel(ctx)
	defer tunCancel()
	_, unregister := a.sessions.Register(appDef.ID, appDef.AccessMode == appcatalog.AccessModeRemoteDesktop || appDef.AccessMode == appcatalog.AccessModeRemoteShell, tunCancel, appConn, nil)
	defer unregister()

	spliceWithLimiterAndCounters(
		tunCtx,
		stream,
		appConn,
		a.limiter,
		func(n int64) { a.telemetry.txBytes.Add(n) },
		func(n int64) { a.telemetry.rxBytes.Add(n) },
	)
}

func (a *Agent) handleTCPStream(ctx context.Context, stream *yamux.Stream, req *protocol.StreamOpenReq) {
	if !a.isProxyAccessAllowed() {
		a.telemetry.blockedStreams.Add(1)
		a.telemetry.addLog("warn", fmt.Sprintf("已拒绝网络代理转发 %s:%d（本机已关闭网络代理出口授权）", req.Host, req.Port))
		_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrAppDenied,
			ErrMsg: "exit node denied network proxy access (exit-proxy disabled)",
		})
		return
	}
	if req.Host == "" || req.Port == 0 {
		_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrBadRequest,
			ErrMsg: "missing destination host or port",
		})
		return
	}

	if a.sem != nil {
		select {
		case a.sem <- struct{}{}:
			defer func() { <-a.sem }()
		default:
			_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
				Status: protocol.StatusErrRateLimited,
				ErrMsg: protocol.StatusText(protocol.StatusErrRateLimited),
			})
			return
		}
	}

	dialTimeout := clampDialTimeout(req.TimeoutMs)
	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()

	start := time.Now()
	ip, err := netguard.ResolveAndValidate(dialCtx, req.Host, a.cfg.AllowPrivate)
	if err != nil {
		status := protocol.StatusErrDialFailed
		if errors.Is(err, netguard.ErrPrivateTargetBlocked) {
			status = protocol.StatusErrPrivateBlocked
			a.telemetry.blockedStreams.Add(1)
			a.telemetry.addLog("warn", fmt.Sprintf("防私网 SSRF 拦截: %s:%d", req.Host, req.Port))
		}
		_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status:        status,
			DialLatencyMs: elapsedMs(start),
			ErrMsg:        err.Error(),
		})
		return
	}

	targetAddr := net.JoinHostPort(ip.String(), strconv.Itoa(int(req.Port)))
	dialer := &net.Dialer{
		Timeout:   dialTimeout,
		KeepAlive: 30 * time.Second,
	}
	egressConn, err := dialer.DialContext(dialCtx, "tcp", targetAddr)
	if err != nil {
		_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status:        protocol.StatusErrDialFailed,
			DialLatencyMs: elapsedMs(start),
			ErrMsg:        err.Error(),
		})
		return
	}
	defer egressConn.Close()

	if tcpConn, ok := egressConn.(*net.TCPConn); ok {
		_ = tcpConn.SetNoDelay(true)
	}

	boundAddr := ""
	if egressConn.LocalAddr() != nil {
		boundAddr = egressConn.LocalAddr().String()
	}

	if err := protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
		Status:        protocol.StatusOK,
		DialLatencyMs: elapsedMs(start),
		BoundAddr:     boundAddr,
	}); err != nil {
		return
	}

	a.telemetry.totalStreams.Add(1)
	a.telemetry.activeStreams.Add(1)
	defer a.telemetry.activeStreams.Add(-1)

	spliceWithLimiterAndCounters(
		ctx,
		stream,
		egressConn,
		a.limiter,
		func(n int64) { a.telemetry.txBytes.Add(n) },
		func(n int64) { a.telemetry.rxBytes.Add(n) },
	)
}

func elapsedMs(start time.Time) uint32 {
	ms := time.Since(start).Milliseconds()
	if ms < 0 {
		return 0
	}
	return uint32(ms)
}

func clampDialTimeout(timeoutMs uint32) time.Duration {
	if timeoutMs == 0 {
		return defaultDialTimeout
	}
	d := time.Duration(timeoutMs) * time.Millisecond
	if d < minDialTimeout {
		return minDialTimeout
	}
	if d > maxDialTimeout {
		return maxDialTimeout
	}
	return d
}

// spliceWithLimiter proxies bytes in full-duplex between the Yamux stream and
// the remote egress TCP connection, enforcing optional bandwidth limiting and half-close.
func spliceWithLimiter(ctx context.Context, stream *yamux.Stream, egress net.Conn, limiter *netguard.TokenBucket) {
	spliceWithLimiterAndCounters(ctx, stream, egress, limiter, nil, nil)
}

func spliceWithLimiterAndCounters(
	ctx context.Context,
	stream *yamux.Stream,
	egress net.Conn,
	limiter *netguard.TokenBucket,
	onOutbound func(int64),
	onInbound func(int64),
) {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			now := time.Now()
			_ = stream.SetDeadline(now)
			_ = egress.SetDeadline(now)
			_ = stream.Close()
			_ = egress.Close()
		case <-done:
		}
	}()
	defer close(done)

	var wg sync.WaitGroup
	wg.Add(1)

	// Tunnel stream -> Remote egress TCP (outbound Tx)
	go func() {
		defer wg.Done()
		bufPtr := agentBufPool.Get().(*[]byte)
		defer agentBufPool.Put(bufPtr)

		var src io.Reader = stream
		if limiter != nil || onOutbound != nil {
			src = &netguard.CountingReader{R: stream, Limiter: limiter, OnBytes: onOutbound}
		}
		_, err := io.CopyBuffer(writerOnly{egress}, src, *bufPtr)
		if err != nil {
			_ = egress.SetDeadline(time.Now())
			_ = egress.Close()
		} else {
			halfCloseWrite(egress)
		}
	}()

	// Remote egress TCP -> Tunnel stream (inbound Rx)
	bufPtr := agentBufPool.Get().(*[]byte)
	var src io.Reader = egress
	if limiter != nil || onInbound != nil {
		src = &netguard.CountingReader{R: egress, Limiter: limiter, OnBytes: onInbound}
	}
	_, err := io.CopyBuffer(writerOnly{stream}, src, *bufPtr)
	agentBufPool.Put(bufPtr)
	if err != nil {
		_ = stream.SetDeadline(time.Now())
		_ = stream.Close()
	} else {
		halfCloseWrite(stream)
	}

	wg.Wait()
}
