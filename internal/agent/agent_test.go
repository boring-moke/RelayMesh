package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	"github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/netguard"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestCollectSystemInfo(t *testing.T) {
	info := CollectSystemInfo()
	if info.OS != runtime.GOOS {
		t.Fatalf("expected OS %q, got %q", runtime.GOOS, info.OS)
	}
	if info.Arch != runtime.GOARCH {
		t.Fatalf("expected Arch %q, got %q", runtime.GOARCH, info.Arch)
	}
	if info.Hostname == "" {
		t.Fatalf("expected non-empty hostname")
	}
}

func TestExitIPResolver(t *testing.T) {
	// 1. Explicit override takes immediate precedence.
	rOverride := newExitIPResolver("198.51.100.77", false)
	if got := rOverride.Current(); got != "198.51.100.77" {
		t.Fatalf("expected override IP, got %q", got)
	}
	if rOverride.Enabled() {
		t.Fatalf("expected probe disabled when override is set")
	}

	// 2. Disabled probe returns non-empty local fallback immediately.
	rDisabled := newExitIPResolver("", true)
	if got := rDisabled.Current(); got == "" {
		t.Fatalf("expected non-empty local fallback IP")
	}
	if rDisabled.Enabled() {
		t.Fatalf("expected probe disabled when disableProbe=true")
	}

	// 3. Async HTTP probe updates Current() and signals Changed() without blocking.
	var probeIP atomic.Value
	probeIP.Store("203.0.113.99")

	rProbe := newExitIPResolver("", false)
	rProbe.endpoints = []string{"https://ip-echo.local/ip"}
	rProbe.httpClient = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(probeIP.Load().(string) + "\n")),
				Header:     make(http.Header),
			}, nil
		}),
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rProbe.StartAsyncProbe(ctx)

	select {
	case <-rProbe.Changed():
	case <-time.After(3 * time.Second):
		t.Fatalf("expected Changed() notification on initial probe")
	}
	if got := rProbe.Current(); got != "203.0.113.99" {
		t.Fatalf("expected probed IP 203.0.113.99, got %q", got)
	}

	// 4. Subsequent ProbeNow detects IP rotation (e.g. residential PPPoE redial).
	probeIP.Store("198.51.100.123")
	newIP, changed := rProbe.ProbeNow(ctx)
	if !changed || newIP != "198.51.100.123" || rProbe.Current() != "198.51.100.123" {
		t.Fatalf("expected IP rotation to 198.51.100.123, got ip=%q changed=%v", newIP, changed)
	}
}

func TestJitteredBackoffBounds(t *testing.T) {
	base := time.Second
	minExpected := time.Duration(float64(base) * 0.8)
	maxExpected := time.Duration(float64(base) * 1.2)
	for i := 0; i < 100; i++ {
		got := jitteredBackoff(base)
		if got < minExpected || got > maxExpected {
			t.Fatalf("jittered backoff %v outside [%v, %v]", got, minExpected, maxExpected)
		}
	}
}

func TestAgentStopBeforeRun(t *testing.T) {
	ag := New(Config{
		RelayAddr:      "127.0.0.1:1",
		AuthToken:      "tok",
		DisableIPProbe: true,
	})
	if ag.NodeID() == "" {
		t.Fatalf("expected auto-generated NodeID")
	}
	if ag.IsConnected() {
		t.Fatalf("expected agent not connected before Run")
	}

	ag.Stop()
	if err := ag.Run(context.Background()); err != nil {
		t.Fatalf("expected clean nil return after Stop(), got %v", err)
	}
}

func TestAgentReconnectBackoffCancelsPromptly(t *testing.T) {
	ag := New(Config{
		RelayAddr:          "127.0.0.1:1",
		AuthToken:          "tok",
		InsecureSkipVerify: true,
		DisableIPProbe:     true,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := ag.Run(ctx)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("expected context error when cancelled")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("expected Run to exit promptly on ctx cancel, took %v", elapsed)
	}
}

// asyncWriteConn buffers writes up to cap so TLS 1.3 multi-record flights
// over net.Pipe() behave like real kernel-buffered TCP sockets during error alerts.
type asyncWriteConn struct {
	net.Conn
	wch    chan []byte
	done   chan struct{}
	closed sync.Once
}

func newBufferedPipe() (net.Conn, net.Conn) {
	a, b := net.Pipe()
	return wrapAsyncWrite(a), wrapAsyncWrite(b)
}

func wrapAsyncWrite(c net.Conn) *asyncWriteConn {
	aw := &asyncWriteConn{
		Conn: c,
		wch:  make(chan []byte, 64),
		done: make(chan struct{}),
	}
	go func() {
		for {
			select {
			case buf := <-aw.wch:
				if _, err := c.Write(buf); err != nil {
					return
				}
			case <-aw.done:
				return
			}
		}
	}()
	return aw
}

func (a *asyncWriteConn) Write(p []byte) (int, error) {
	cp := make([]byte, len(p))
	copy(cp, p)
	select {
	case <-a.done:
		return 0, net.ErrClosed
	case a.wch <- cp:
		return len(p), nil
	}
}

func (a *asyncWriteConn) Close() error {
	a.closed.Do(func() { close(a.done) })
	return a.Conn.Close()
}

func TestAgentV2HMACHandshakeAndStrictTLS(t *testing.T) {
	const token = "agent-v2-hmac-secret"
	srvTLS, fp, err := crypto.LoadOrCreateServerTLS("", "", "", "relay.test.local")
	if err != nil {
		t.Fatalf("LoadOrCreateServerTLS: %v", err)
	}

	// 1. Strict TLS by default: PinnedSHA256=="" && !InsecureSkipVerify MUST reject self-signed server!
	{
		agStrict := New(Config{
			RelayAddr:          "relay.test.local:33000",
			AuthToken:          token,
			NodeID:             "strict-node",
			PinnedSHA256:       "",
			InsecureSkipVerify: false,
			DisableIPProbe:     true,
		})
		agStrict.dialFn = func(_ context.Context, _, _ string) (net.Conn, error) {
			sPipe, cPipe := newBufferedPipe()
			go func() {
				tlsSrv := tls.Server(sPipe, srvTLS)
				_ = tlsSrv.Handshake()
				_ = tlsSrv.Close()
			}()
			return cPipe, nil
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		established, err := agStrict.connectAndServe(ctx)
		if established || err == nil {
			t.Fatalf("expected strict TLS without pin/insecure to reject self-signed cert, got established=%v err=%v", established, err)
		}
		if errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected immediate x509 cert verification failure, got timeout: %v", err)
		}
		if !strings.Contains(strings.ToLower(err.Error()), "certificate") && !strings.Contains(strings.ToLower(err.Error()), "x509") {
			t.Fatalf("expected TLS certificate verification error, got: %v", err)
		}
	}

	// 2. Wrong SHA-256 pin MUST also reject immediately with fingerprint mismatch!
	{
		agWrongPin := New(Config{
			RelayAddr:      "relay.test.local:33000",
			AuthToken:      token,
			NodeID:         "wrong-pin-node",
			PinnedSHA256:   strings.Repeat("0", 64),
			DisableIPProbe: true,
		})
		agWrongPin.dialFn = func(_ context.Context, _, _ string) (net.Conn, error) {
			sPipe, cPipe := newBufferedPipe()
			go func() {
				tlsSrv := tls.Server(sPipe, srvTLS)
				_ = tlsSrv.Handshake()
				_ = tlsSrv.Close()
			}()
			return cPipe, nil
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		established, err := agWrongPin.connectAndServe(ctx)
		if established || err == nil {
			t.Fatalf("expected wrong pin to reject server cert, got established=%v err=%v", established, err)
		}
		if !strings.Contains(err.Error(), "fingerprint mismatch") {
			t.Fatalf("expected fingerprint mismatch error, got: %v", err)
		}
	}

	// 3. Valid pinned SHA-256 performs Protocol v2 HMAC-SHA256 handshake with AgentVersion!
	{
		ag := New(Config{
			RelayAddr:      "relay.test.local:33000",
			AuthToken:      token,
			NodeID:         "hmac-node-1",
			NodeName:       "HMAC Node",
			Region:         "ap-tokyo",
			PinnedSHA256:   "SHA256:" + strings.ToUpper(fp), // verify fingerprint normalization too
			ExitIPOverride: "203.0.113.55",
			DisableIPProbe: true,
		})

		gotReqCh := make(chan protocol.HandshakeReq, 1)
		ag.dialFn = func(_ context.Context, _, _ string) (net.Conn, error) {
			sPipe, cPipe := net.Pipe()
			go func() {
				tlsSrv := tls.Server(sPipe, srvTLS)
				defer tlsSrv.Close()
				if err := tlsSrv.Handshake(); err != nil {
					return
				}
				var req protocol.HandshakeReq
				if err := protocol.ReadJSONFrame(tlsSrv, &req); err != nil {
					return
				}
				gotReqCh <- req
				_ = protocol.WriteJSONFrame(tlsSrv, &protocol.HandshakeResp{
					OK:              true,
					AssignedID:      req.NodeID,
					RelayID:         "mock-relay",
					CertFingerprint: fp,
					ServerTime:      time.Now().UnixMilli(),
				})
				sess, err := yamux.Client(tlsSrv, agentYamuxConfig())
				if err != nil {
					return
				}
				// Wait briefly then close cleanly to end connectAndServe.
				time.Sleep(40 * time.Millisecond)
				_ = sess.Close()
			}()
			return cPipe, nil
		}

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		established, _ := ag.connectAndServe(ctx)
		if !established {
			t.Fatalf("expected established session with valid SHA-256 pin")
		}

		select {
		case req := <-gotReqCh:
			if req.Magic != protocol.MagicString || req.Version != protocol.ProtocolVersion || req.Role != protocol.RoleAgent {
				t.Fatalf("unexpected handshake header: %+v", req)
			}
			if req.AgentVersion != buildinfo.Version {
				t.Fatalf("expected AgentVersion %q, got %q", buildinfo.Version, req.AgentVersion)
			}
			if err := crypto.VerifyHandshakeProof(token, req.Role, req.Identity(), req.Timestamp, req.Nonce, req.AuthProof, crypto.DefaultMaxClockSkew); err != nil {
				t.Fatalf("HMAC verification failed on agent handshake: %v", err)
			}
		case <-time.After(time.Second):
			t.Fatalf("mock server never received HandshakeReq")
		}
	}
}

type freezeConn struct {
	net.Conn
	frozen    atomic.Bool
	closed    chan struct{}
	closeOnce sync.Once
}

func newFreezeConn(c net.Conn) *freezeConn {
	return &freezeConn{Conn: c, closed: make(chan struct{})}
}

func (f *freezeConn) Read(p []byte) (int, error) {
	if f.frozen.Load() {
		<-f.closed
		return 0, net.ErrClosed
	}
	return f.Conn.Read(p)
}

func (f *freezeConn) Write(p []byte) (int, error) {
	if f.frozen.Load() {
		return len(p), nil
	}
	return f.Conn.Write(p)
}

func (f *freezeConn) Close() error {
	f.closeOnce.Do(func() { close(f.closed) })
	return f.Conn.Close()
}

func TestAgentDeadPeerWatchdogReconnects(t *testing.T) {
	const token = "wd-agent-token"
	srvTLS, fp, err := crypto.LoadOrCreateServerTLS("", "", "", "localhost")
	if err != nil {
		t.Fatalf("LoadOrCreateServerTLS: %v", err)
	}

	ag := New(Config{
		RelayAddr:      "localhost:33000",
		AuthToken:      token,
		NodeID:         "wd-agent",
		PinnedSHA256:   fp,
		DisableIPProbe: true,
	})
	ag.watchdogInterval = 30 * time.Millisecond
	ag.watchdogTimeout = 45 * time.Millisecond
	ag.watchdogMaxFailures = 2

	var dialCount atomic.Int32
	reconnected := make(chan struct{}, 1)
	var firstFreeze *freezeConn
	firstReady := make(chan struct{}, 1)

	ag.dialFn = func(_ context.Context, _, _ string) (net.Conn, error) {
		n := dialCount.Add(1)
		sPipe, cPipe := net.Pipe()
		fc := newFreezeConn(cPipe)
		if n == 1 {
			firstFreeze = fc
		}
		go func(attempt int32) {
			tlsSrv := tls.Server(sPipe, srvTLS)
			defer tlsSrv.Close()
			if err := tlsSrv.Handshake(); err != nil {
				return
			}
			var req protocol.HandshakeReq
			if err := protocol.ReadJSONFrame(tlsSrv, &req); err != nil {
				return
			}
			_ = protocol.WriteJSONFrame(tlsSrv, &protocol.HandshakeResp{
				OK:              true,
				AssignedID:      req.NodeID,
				RelayID:         "mock-relay",
				CertFingerprint: fp,
				ServerTime:      time.Now().UnixMilli(),
			})
			sess, err := yamux.Client(tlsSrv, agentYamuxConfig())
			if err != nil {
				return
			}
			defer sess.Close()
			if attempt == 1 {
				firstReady <- struct{}{}
			} else if attempt == 2 {
				select {
				case reconnected <- struct{}{}:
				default:
				}
			}
			<-sess.CloseChan()
		}(n)
		return fc, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- ag.Run(ctx)
	}()

	// Wait for initial session to establish, then silently freeze the socket.
	select {
	case <-firstReady:
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatalf("first agent connection did not establish")
	}
	time.Sleep(25 * time.Millisecond)
	firstFreeze.frozen.Store(true)

	// Watchdog must close the frozen session after 2 ping timeouts and trigger reconnect!
	select {
	case <-reconnected:
	case <-time.After(4 * time.Second):
		cancel()
		t.Fatalf("expected agent dead-peer watchdog to close frozen session and reconnect")
	}

	ag.Stop()
	cancel()
	select {
	case <-runDone:
	case <-time.After(3 * time.Second):
		t.Fatalf("agent.Run did not exit cleanly after Stop")
	}
}

func TestAgentLiveExitIPRefreshSendsMetaUpdate(t *testing.T) {
	const token = "ip-refresh-token"
	srvTLS, fp, err := crypto.LoadOrCreateServerTLS("", "", "", "localhost")
	if err != nil {
		t.Fatalf("LoadOrCreateServerTLS: %v", err)
	}

	var currentIP atomic.Value
	currentIP.Store("203.0.113.10")

	ag := New(Config{
		RelayAddr:    "localhost:33000",
		AuthToken:    token,
		NodeID:       "ip-refresh-agent",
		PinnedSHA256: fp,
	})
	ag.ipRefreshInterval = 35 * time.Millisecond
	ag.ipProbe.current.Store("203.0.113.10")
	ag.ipProbe.endpoints = []string{"https://ip-echo.local/ip"}
	ag.ipProbe.httpClient = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(currentIP.Load().(string))),
				Header:     make(http.Header),
			}, nil
		}),
	}

	metaCh := make(chan protocol.AgentMetaUpdate, 2)
	ag.dialFn = func(_ context.Context, _, _ string) (net.Conn, error) {
		sPipe, cPipe := net.Pipe()
		go func() {
			tlsSrv := tls.Server(sPipe, srvTLS)
			defer tlsSrv.Close()
			if err := tlsSrv.Handshake(); err != nil {
				return
			}
			var req protocol.HandshakeReq
			if err := protocol.ReadJSONFrame(tlsSrv, &req); err != nil {
				return
			}
			_ = protocol.WriteJSONFrame(tlsSrv, &protocol.HandshakeResp{
				OK:              true,
				AssignedID:      req.NodeID,
				RelayID:         "mock-relay",
				CertFingerprint: fp,
				ServerTime:      time.Now().UnixMilli(),
			})
			sess, err := yamux.Client(tlsSrv, agentYamuxConfig())
			if err != nil {
				return
			}
			defer sess.Close()
			for {
				st, err := sess.AcceptStream()
				if err != nil {
					return
				}
				go func(stream *yamux.Stream) {
					defer stream.Close()
					openReq, err := protocol.ReadStreamOpenReq(stream)
					if err != nil || openReq.Kind != protocol.StreamKindMetaUpdate {
						return
					}
					var meta protocol.AgentMetaUpdate
					if err := protocol.ReadJSONFrame(stream, &meta); err != nil {
						return
					}
					_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{Status: protocol.StatusOK})
					metaCh <- meta
				}(st)
			}
		}()
		return cPipe, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- ag.Run(ctx)
	}()

	// Wait until connected, then simulate residential PPPoE redial changing public IP!
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !ag.IsConnected() {
		time.Sleep(10 * time.Millisecond)
	}
	if !ag.IsConnected() {
		cancel()
		t.Fatalf("agent never connected")
	}

	currentIP.Store("198.51.100.88")

	select {
	case meta := <-metaCh:
		if meta.ExitIP != "198.51.100.88" {
			t.Fatalf("expected MetaUpdate ExitIP 198.51.100.88, got %q", meta.ExitIP)
		}
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatalf("timed out waiting for StreamKindMetaUpdate after IP change")
	}

	ag.Stop()
	cancel()
	select {
	case <-runDone:
	case <-time.After(3 * time.Second):
		t.Fatalf("agent.Run did not exit cleanly")
	}
}

func TestAgentHandleStreamInMemory(t *testing.T) {
	relayConn, agentConn := net.Pipe()
	defer relayConn.Close()
	defer agentConn.Close()

	relaySess, err := yamux.Client(relayConn, agentYamuxConfig())
	if err != nil {
		t.Fatalf("yamux.Client: %v", err)
	}
	defer relaySess.Close()

	agentSess, err := yamux.Server(agentConn, agentYamuxConfig())
	if err != nil {
		t.Fatalf("yamux.Server: %v", err)
	}
	defer agentSess.Close()

	ag := New(Config{
		RelayAddr:            "127.0.0.1:33000",
		AuthToken:            "tok",
		NodeID:               "inmem-agent",
		AllowPrivate:         false,
		MaxConcurrentStreams: 1,
		DisableIPProbe:       true,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var acceptWg sync.WaitGroup
	acceptWg.Add(1)
	go func() {
		defer acceptWg.Done()
		for {
			st, err := agentSess.AcceptStream()
			if err != nil {
				return
			}
			go ag.handleStream(ctx, st)
		}
	}()

	// 1. StreamKindPing returns StatusOK immediately.
	stPing, err := relaySess.OpenStream()
	if err != nil {
		t.Fatalf("open ping stream: %v", err)
	}
	if err := protocol.WriteStreamOpenReq(stPing, &protocol.StreamOpenReq{
		Version:      protocol.WireVersion,
		Kind:         protocol.StreamKindPing,
		TargetNodeID: "inmem-agent",
	}); err != nil {
		t.Fatalf("write ping req: %v", err)
	}
	respPing, err := protocol.ReadStreamOpenResp(stPing)
	_ = stPing.Close()
	if err != nil {
		t.Fatalf("read ping resp: %v", err)
	}
	if respPing.Status != protocol.StatusOK {
		t.Fatalf("expected ping StatusOK, got %d (%s)", respPing.Status, respPing.ErrMsg)
	}

	// 2. Private IP destination is blocked with StatusErrPrivateBlocked when AllowPrivate=false.
	stBlock, err := relaySess.OpenStream()
	if err != nil {
		t.Fatalf("open block stream: %v", err)
	}
	if err := protocol.WriteStreamOpenReq(stBlock, &protocol.StreamOpenReq{
		Version:      protocol.WireVersion,
		Kind:         protocol.StreamKindTCP,
		TargetNodeID: "inmem-agent",
		AddrType:     protocol.AddrTypeIPv4,
		Host:         "127.0.0.1",
		Port:         8080,
		TimeoutMs:    2000,
	}); err != nil {
		t.Fatalf("write block req: %v", err)
	}
	respBlock, err := protocol.ReadStreamOpenResp(stBlock)
	_ = stBlock.Close()
	if err != nil {
		t.Fatalf("read block resp: %v", err)
	}
	if respBlock.Status != protocol.StatusErrPrivateBlocked {
		t.Fatalf("expected StatusErrPrivateBlocked (%d), got %d (%s)",
			protocol.StatusErrPrivateBlocked, respBlock.Status, respBlock.ErrMsg)
	}

	// 3. Invalid request (missing host/port) returns StatusErrBadRequest.
	stBad, err := relaySess.OpenStream()
	if err != nil {
		t.Fatalf("open bad stream: %v", err)
	}
	_ = protocol.WriteStreamOpenReq(stBad, &protocol.StreamOpenReq{
		Version:      protocol.WireVersion,
		Kind:         protocol.StreamKindTCP,
		TargetNodeID: "inmem-agent",
		Host:         "",
		Port:         0,
	})
	respBad, err := protocol.ReadStreamOpenResp(stBad)
	_ = stBad.Close()
	if err != nil {
		t.Fatalf("read bad resp: %v", err)
	}
	if respBad.Status != protocol.StatusErrBadRequest {
		t.Fatalf("expected StatusErrBadRequest (%d), got %d", protocol.StatusErrBadRequest, respBad.Status)
	}

	// 4. MaxConcurrentStreams semaphore saturation returns StatusErrRateLimited.
	ag.sem <- struct{}{} // occupy the single slot
	stLim, err := relaySess.OpenStream()
	if err != nil {
		t.Fatalf("open limited stream: %v", err)
	}
	_ = protocol.WriteStreamOpenReq(stLim, &protocol.StreamOpenReq{
		Version:      protocol.WireVersion,
		Kind:         protocol.StreamKindTCP,
		TargetNodeID: "inmem-agent",
		Host:         "127.0.0.1",
		Port:         8080,
	})
	respLim, err := protocol.ReadStreamOpenResp(stLim)
	_ = stLim.Close()
	<-ag.sem
	if err != nil {
		t.Fatalf("read limited resp: %v", err)
	}
	if respLim.Status != protocol.StatusErrRateLimited {
		t.Fatalf("expected StatusErrRateLimited (%d), got %d", protocol.StatusErrRateLimited, respLim.Status)
	}

	_ = agentSess.Close()
	_ = relaySess.Close()
	acceptWg.Wait()
}

func TestSpliceWithLimiterFullDuplex(t *testing.T) {
	// Create a Yamux stream pair and an egress net.Pipe pair to test spliceWithLimiter end-to-end.
	yClientPipe, yServerPipe := net.Pipe()
	defer yClientPipe.Close()
	defer yServerPipe.Close()

	yClient, err := yamux.Client(yClientPipe, agentYamuxConfig())
	if err != nil {
		t.Fatalf("yamux.Client: %v", err)
	}
	defer yClient.Close()

	yServer, err := yamux.Server(yServerPipe, agentYamuxConfig())
	if err != nil {
		t.Fatalf("yamux.Server: %v", err)
	}
	defer yServer.Close()

	streamCh := make(chan *yamux.Stream, 1)
	go func() {
		st, err := yServer.AcceptStream()
		if err == nil {
			streamCh <- st
		}
	}()

	clientSideStream, err := yClient.OpenStream()
	if err != nil {
		t.Fatalf("OpenStream: %v", err)
	}
	agentSideStream := <-streamCh

	egressAgentEnd, egressRemoteEnd := net.Pipe()
	defer egressAgentEnd.Close()
	defer egressRemoteEnd.Close()

	// Remote echo server over net.Pipe.
	go func() {
		defer egressRemoteEnd.Close()
		buf := make([]byte, 4096)
		n, err := egressRemoteEnd.Read(buf)
		if err != nil && n == 0 {
			return
		}
		_, _ = egressRemoteEnd.Write(append([]byte("ECHO:"), buf[:n]...))
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	limiter := netguard.NewTokenBucket(100000) // 100 Mbps
	spliceDone := make(chan struct{})
	go func() {
		defer close(spliceDone)
		spliceWithLimiter(ctx, agentSideStream, egressAgentEnd, limiter)
	}()

	payload := bytes.Repeat([]byte("relaymesh-payload-"), 128)
	if _, err := clientSideStream.Write(payload); err != nil {
		t.Fatalf("write payload: %v", err)
	}

	got, err := io.ReadAll(clientSideStream)
	_ = clientSideStream.Close()
	if err != nil {
		t.Fatalf("read echoed payload: %v", err)
	}
	expected := append([]byte("ECHO:"), payload...)
	if !bytes.Equal(got, expected) {
		t.Fatalf("echo mismatch: got %d bytes, expected %d bytes", len(got), len(expected))
	}

	select {
	case <-spliceDone:
	case <-time.After(3 * time.Second):
		t.Fatalf("spliceWithLimiter did not exit cleanly after stream close")
	}
}
