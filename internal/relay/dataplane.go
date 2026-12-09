package relay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/netguard"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

const (
	handshakeTimeout     = 15 * time.Second
	streamHeaderTimeout  = 15 * time.Second
	metaUpdateTimeout    = 5 * time.Second
	defaultOpenTimeout   = 15 * time.Second
	minOpenTimeout       = 200 * time.Millisecond
	maxOpenTimeout       = 60 * time.Second
	agentPingInterval    = 15 * time.Second
	agentPingTimeout     = 8 * time.Second
	agentMaxPingFailures = 2
	spliceBufSize        = 32 * 1024
)

var copyBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, spliceBufSize)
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
	// yamux.Stream.Close transitions into local half-close (sends FIN on write
	// side while still allowing Reads until remote FIN or StreamCloseTimeout).
	_ = c.Close()
}

// relayYamuxConfig returns a Yamux configuration tuned for 1,000+ concurrent sessions.
func relayYamuxConfig() *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.AcceptBacklog = 256
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = 20 * time.Second
	cfg.ConnectionWriteTimeout = 10 * time.Second
	cfg.MaxStreamWindowSize = 512 * 1024
	cfg.StreamOpenTimeout = 15 * time.Second
	cfg.StreamCloseTimeout = 30 * time.Second
	cfg.LogOutput = io.Discard
	return cfg
}

type tcpKeepAliveListener struct {
	*net.TCPListener
}

func (ln tcpKeepAliveListener) Accept() (net.Conn, error) {
	tc, err := ln.AcceptTCP()
	if err != nil {
		return nil, err
	}
	_ = tc.SetNoDelay(true)
	_ = tc.SetKeepAlive(true)
	_ = tc.SetKeepAlivePeriod(30 * time.Second)
	return tc, nil
}

func (s *Server) serveTunnel(ctx context.Context, ln net.Listener) {
	defer s.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			return
		}
		s.wg.Add(1)
		go func(c net.Conn) {
			defer s.wg.Done()
			s.handleTunnelConn(ctx, c)
		}(conn)
	}
}

func (s *Server) verifyHandshake(req *protocol.HandshakeReq) error {
	if req.Magic != protocol.MagicString {
		return errors.New(protocol.StatusText(protocol.StatusErrAuthFailed))
	}
	if req.Role != protocol.RoleAgent && req.Role != protocol.RoleClient {
		return fmt.Errorf("unsupported role %q", req.Role)
	}
	// Verify HMAC-SHA256 proof BEFORE touching ReplayGuard so unauthenticated
	// attackers cannot pollute the replay cache with bogus nonces.
	if err := crypto.VerifyHandshakeProof(
		s.cfg.AuthToken,
		req.Role,
		req.Identity(),
		req.Timestamp,
		req.Nonce,
		req.AuthProof,
		crypto.DefaultMaxClockSkew,
	); err != nil {
		return fmt.Errorf("%s: %w", protocol.StatusText(protocol.StatusErrAuthFailed), err)
	}
	if s.replayGuard != nil {
		if err := s.replayGuard.CheckAndRecord(req.Nonce); err != nil {
			return fmt.Errorf("%s: %w", protocol.StatusText(protocol.StatusErrAuthFailed), err)
		}
	}
	return nil
}

func (s *Server) handleTunnelConn(ctx context.Context, conn net.Conn) {
	remoteIP := ""
	if conn.RemoteAddr() != nil {
		remoteIP = extractClientIP(conn.RemoteAddr().String())
	}

	// Reject brute-force / scanner IPs immediately before allocating frames or running HMAC.
	if s.authGuard != nil && s.authGuard.IsBlocked(remoteIP) {
		_ = conn.Close()
		return
	}

	// Bound TLS + application handshake to protect against slowloris abuse.
	_ = conn.SetDeadline(time.Now().Add(handshakeTimeout))

	var req protocol.HandshakeReq
	if err := protocol.ReadJSONFrame(conn, &req); err != nil {
		if s.authGuard != nil && !errors.Is(err, io.EOF) {
			s.authGuard.RecordFailure(remoteIP)
		}
		_ = conn.Close()
		return
	}

	if err := s.verifyHandshake(&req); err != nil {
		if s.authGuard != nil {
			s.authGuard.RecordFailure(remoteIP)
		}
		_ = protocol.WriteJSONFrame(conn, &protocol.HandshakeResp{
			OK:              false,
			Error:           err.Error(),
			RelayID:         s.cfg.RelayID,
			CertFingerprint: s.certFP,
			ServerTime:      time.Now().UnixMilli(),
		})
		_ = conn.Close()
		return
	}

	switch req.Role {
	case protocol.RoleAgent:
		s.handleAgentConn(ctx, conn, &req)
	case protocol.RoleClient:
		s.handleClientConn(ctx, conn, &req)
	default:
		_ = protocol.WriteJSONFrame(conn, &protocol.HandshakeResp{
			OK:              false,
			Error:           fmt.Sprintf("unsupported role %q", req.Role),
			RelayID:         s.cfg.RelayID,
			CertFingerprint: s.certFP,
			ServerTime:      time.Now().UnixMilli(),
		})
		_ = conn.Close()
	}
}

func (s *Server) handleAgentConn(ctx context.Context, conn net.Conn, req *protocol.HandshakeReq) {
	nodeID := strings.TrimSpace(req.NodeID)
	if nodeID == "" {
		nodeID = "node-" + uuid.NewString()[:8]
	}

	if !s.ctrl.CanAccept(nodeID) {
		_ = protocol.WriteJSONFrame(conn, &protocol.HandshakeResp{
			OK:              false,
			Error:           ErrMaxNodesReached.Error(),
			RelayID:         s.cfg.RelayID,
			CertFingerprint: s.certFP,
			ServerTime:      time.Now().UnixMilli(),
		})
		_ = conn.Close()
		return
	}

	exitIP := strings.TrimSpace(req.ExitIP)
	remoteAddr := ""
	if conn.RemoteAddr() != nil {
		remoteAddr = conn.RemoteAddr().String()
		if exitIP == "" {
			if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
				exitIP = host
			}
		}
	}

	// Write handshake response strictly BEFORE constructing Yamux so frames never interleave.
	catSnap := s.ctrl.GetCatalog()
	if err := protocol.WriteJSONFrame(conn, &protocol.HandshakeResp{
		OK:              true,
		AssignedID:      nodeID,
		RelayID:         s.cfg.RelayID,
		CertFingerprint: s.certFP,
		ServerTime:      time.Now().UnixMilli(),
		AppCatalog:      &catSnap,
	}); err != nil {
		_ = conn.Close()
		return
	}

	// Clear handshake deadline before handing connection to Yamux.
	_ = conn.SetDeadline(time.Time{})

	// Relay acts as yamux.Client so it can open outbound logical streams INTO the agent
	// over the agent's reverse TCP/TLS connection.
	sess, err := yamux.Client(conn, relayYamuxConfig())
	if err != nil {
		_ = conn.Close()
		return
	}

	rec := NewAgentRecord(nodeID, req, s.cfg.RelayID, remoteAddr, exitIP, sess)
	replaced, err := s.ctrl.Register(rec)
	if err != nil {
		_ = sess.Close()
		return
	}
	if replaced != nil {
		_ = replaced.Close()
	}

	defer func() {
		_ = sess.Close()
		s.ctrl.Unregister(nodeID, rec.connID)
	}()

	s.monitorAgentSession(ctx, rec)
}

type pingResult struct {
	rtt time.Duration
	err error
}

// pingSessionWithTimeout runs sess.Ping() inside a goroutine bounded by timeout
// so a dead half-open residential NAT TCP socket can never block the watchdog indefinitely.
func pingSessionWithTimeout(ctx context.Context, sess *yamux.Session, timeout time.Duration) (time.Duration, error) {
	ch := make(chan pingResult, 1)
	go func() {
		rtt, err := sess.Ping()
		ch <- pingResult{rtt: rtt, err: err}
	}()

	timer := time.NewTimer(timeout)
	defer func() {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
	}()

	select {
	case res := <-ch:
		return res.rtt, res.err
	case <-timer.C:
		return 0, context.DeadlineExceeded
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-sess.CloseChan():
		return 0, io.EOF
	}
}

func (s *Server) monitorAgentSession(ctx context.Context, rec *AgentRecord) {
	sess := rec.Session
	pingInterval := s.pingInterval
	if pingInterval <= 0 {
		pingInterval = agentPingInterval
	}
	pingTimeout := s.pingTimeout
	if pingTimeout <= 0 {
		pingTimeout = agentPingTimeout
	}
	maxFailures := s.maxPingFailures
	if maxFailures <= 0 {
		maxFailures = agentMaxPingFailures
	}

	// Accept in-band agent-initiated streams (e.g. StreamKindMetaUpdate for live ExitIP updates).
	var metaWg sync.WaitGroup
	metaWg.Add(1)
	go func() {
		defer metaWg.Done()
		s.acceptAgentMetaStreams(ctx, rec, &metaWg)
	}()
	defer func() {
		// Ensure session is closed before waiting so AcceptStream unblocks immediately.
		_ = sess.Close()
		metaWg.Wait()
	}()

	consecutiveFailures := 0

	// Perform an initial bounded Yamux ping right after registration to populate RTTMs.
	if rtt, err := pingSessionWithTimeout(ctx, sess, pingTimeout); err == nil {
		rec.rttMs.Store(rtt.Milliseconds())
		rec.lastHeartbeat.Store(time.Now().UnixMilli())
	} else {
		if sess.IsClosed() || ctx.Err() != nil {
			return
		}
		consecutiveFailures++
		if consecutiveFailures >= maxFailures {
			_ = sess.Close()
			return
		}
	}

	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-sess.CloseChan():
			return
		case <-ticker.C:
			rtt, err := pingSessionWithTimeout(ctx, sess, pingTimeout)
			if err != nil {
				if sess.IsClosed() || ctx.Err() != nil {
					return
				}
				consecutiveFailures++
				if consecutiveFailures >= maxFailures {
					_ = sess.Close()
					return
				}
				continue
			}
			consecutiveFailures = 0
			rec.rttMs.Store(rtt.Milliseconds())
			rec.lastHeartbeat.Store(time.Now().UnixMilli())
		}
	}
}

func (s *Server) acceptAgentMetaStreams(ctx context.Context, rec *AgentRecord, wg *sync.WaitGroup) {
	sess := rec.Session
	for {
		stream, err := sess.AcceptStream()
		if err != nil {
			return
		}
		wg.Add(1)
		go func(st *yamux.Stream) {
			defer wg.Done()
			s.handleAgentMetaStream(ctx, rec, st)
		}(stream)
	}
}

func (s *Server) handleAgentMetaStream(_ context.Context, rec *AgentRecord, stream *yamux.Stream) {
	defer stream.Close()

	_ = stream.SetDeadline(time.Now().Add(metaUpdateTimeout))
	req, err := protocol.ReadStreamOpenReq(stream)
	if err != nil {
		return
	}
	if req.Kind != protocol.StreamKindMetaUpdate {
		_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrBadRequest,
			ErrMsg: fmt.Sprintf("unsupported agent stream kind %d", req.Kind),
		})
		return
	}

	var meta protocol.AgentMetaUpdate
	if err := protocol.ReadJSONFrame(stream, &meta); err != nil {
		_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrBadRequest,
			ErrMsg: "invalid metadata update frame",
		})
		return
	}

	if ipStr := strings.TrimSpace(meta.ExitIP); ipStr != "" {
		parsed := net.ParseIP(ipStr)
		if parsed == nil {
			_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
				Status: protocol.StatusErrBadRequest,
				ErrMsg: "invalid exit IP address",
			})
			return
		}
		meta.ExitIP = parsed.String()
	}

	changed := rec.ApplyMetaUpdate(meta)
	rec.lastHeartbeat.Store(time.Now().UnixMilli())

	if changed {
		if cur, ok := s.ctrl.Get(rec.ID); ok && cur.connID == rec.connID {
			s.ctrl.NotifyNodeUpsert(rec)
		}
	}

	_ = protocol.WriteStreamOpenResp(stream, &protocol.StreamOpenResp{
		Status: protocol.StatusOK,
	})
}

func (s *Server) probeNode(ctx context.Context, nodeID string) (int64, error) {
	rec, ok := s.ctrl.Get(nodeID)
	if !ok || rec.Session == nil || rec.Session.IsClosed() {
		return 0, fmt.Errorf("%w: %s", ErrNodeNotFound, nodeID)
	}

	start := time.Now()
	agentStream, err := rec.Session.OpenStream()
	if err != nil {
		return 0, fmt.Errorf("open probe stream: %w", err)
	}
	defer agentStream.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = agentStream.SetDeadline(deadline)
	} else {
		_ = agentStream.SetDeadline(time.Now().Add(5 * time.Second))
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = agentStream.Close()
		case <-done:
		}
	}()

	req := &protocol.StreamOpenReq{
		Version:      protocol.WireVersion,
		Kind:         protocol.StreamKindPing,
		TargetNodeID: nodeID,
		TimeoutMs:    5000,
	}
	if err := protocol.WriteStreamOpenReq(agentStream, req); err != nil {
		return 0, fmt.Errorf("write probe request: %w", err)
	}
	resp, err := protocol.ReadStreamOpenResp(agentStream)
	if err != nil {
		return 0, fmt.Errorf("read probe response: %w", err)
	}
	if resp.Status != protocol.StatusOK {
		return 0, fmt.Errorf("probe failed: %s (%s)", protocol.StatusText(resp.Status), resp.ErrMsg)
	}

	rttMs := time.Since(start).Milliseconds()
	rec.rttMs.Store(rttMs)
	rec.lastHeartbeat.Store(time.Now().UnixMilli())
	return rttMs, nil
}

// broadcastCatalogToAgents pushes an updated Master Application Service Catalog snapshot
// over in-band Yamux StreamKindCatalogSync streams to every connected Exit node.
func (s *Server) broadcastCatalogToAgents(snap appcatalog.CatalogSnapshot) {
	records := s.ctrl.SnapshotAgentRecords()
	for _, rec := range records {
		if rec == nil || rec.Session == nil || rec.Session.IsClosed() {
			continue
		}
		go func(r *AgentRecord) {
			stream, err := r.Session.OpenStream()
			if err != nil {
				return
			}
			defer stream.Close()
			_ = stream.SetDeadline(time.Now().Add(metaUpdateTimeout))
			req := &protocol.StreamOpenReq{
				Version:      protocol.WireVersion,
				Kind:         protocol.StreamKindCatalogSync,
				TargetNodeID: r.ID,
				TimeoutMs:    uint32(metaUpdateTimeout / time.Millisecond),
			}
			if err := protocol.WriteStreamOpenReq(stream, req); err != nil {
				return
			}
			if err := protocol.WriteJSONFrame(stream, &snap); err != nil {
				return
			}
			_, _ = protocol.ReadStreamOpenResp(stream)
		}(rec)
	}
}

func (s *Server) handleClientConn(ctx context.Context, conn net.Conn, req *protocol.HandshakeReq) {
	clientID := strings.TrimSpace(req.ClientID)
	if clientID == "" {
		clientID = "client-" + uuid.NewString()[:8]
	}

	catSnap := s.ctrl.GetCatalog()
	if err := protocol.WriteJSONFrame(conn, &protocol.HandshakeResp{
		OK:              true,
		AssignedID:      clientID,
		RelayID:         s.cfg.RelayID,
		CertFingerprint: s.certFP,
		ServerTime:      time.Now().UnixMilli(),
		AppCatalog:      &catSnap,
	}); err != nil {
		_ = conn.Close()
		return
	}

	_ = conn.SetDeadline(time.Time{})

	// Relay acts as yamux.Server for clients so LocalCore can open logical streams to Relay.
	sess, err := yamux.Server(conn, relayYamuxConfig())
	if err != nil {
		_ = conn.Close()
		return
	}

	s.trackClientSession(sess)
	defer func() {
		s.untrackClientSession(sess)
		_ = sess.Close()
	}()

	for {
		stream, err := sess.AcceptStream()
		if err != nil {
			return
		}
		s.wg.Add(1)
		go func(st *yamux.Stream) {
			defer s.wg.Done()
			s.handleClientStream(ctx, st)
		}(stream)
	}
}

func (s *Server) handleClientStream(ctx context.Context, clientStream *yamux.Stream) {
	defer clientStream.Close()

	_ = clientStream.SetReadDeadline(time.Now().Add(streamHeaderTimeout))
	req, err := protocol.ReadStreamOpenReq(clientStream)
	if err != nil {
		return
	}
	_ = clientStream.SetReadDeadline(time.Time{})

	agentRec, ok := s.ctrl.Get(req.TargetNodeID)
	if !ok || agentRec.Session == nil || agentRec.Session.IsClosed() {
		_ = protocol.WriteStreamOpenResp(clientStream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrNodeOffline,
			ErrMsg: protocol.StatusText(protocol.StatusErrNodeOffline),
		})
		return
	}

	switch req.Kind {
	case protocol.StreamKindPing:
		s.handleClientPingStream(ctx, clientStream, agentRec, req)
	case protocol.StreamKindTCP, protocol.StreamKindAppTunnel:
		s.handleClientTCPStream(ctx, clientStream, agentRec, req)
	default:
		_ = protocol.WriteStreamOpenResp(clientStream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrBadRequest,
			ErrMsg: fmt.Sprintf("unsupported stream kind %d", req.Kind),
		})
	}
}

func (s *Server) handleClientPingStream(_ context.Context, clientStream *yamux.Stream, agentRec *AgentRecord, req *protocol.StreamOpenReq) {
	openTimeout := clampOpenTimeout(req.TimeoutMs)
	start := time.Now()

	agentStream, err := agentRec.Session.OpenStream()
	if err != nil {
		_ = protocol.WriteStreamOpenResp(clientStream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrNodeOffline,
			ErrMsg: err.Error(),
		})
		return
	}
	defer agentStream.Close()

	_ = agentStream.SetDeadline(time.Now().Add(openTimeout))
	if err := protocol.WriteStreamOpenReq(agentStream, req); err != nil {
		_ = protocol.WriteStreamOpenResp(clientStream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrDialFailed,
			ErrMsg: err.Error(),
		})
		return
	}

	agentResp, err := protocol.ReadStreamOpenResp(agentStream)
	if err != nil {
		_ = protocol.WriteStreamOpenResp(clientStream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrDialFailed,
			ErrMsg: err.Error(),
		})
		return
	}

	latency := time.Since(start).Milliseconds()
	if latency < 0 {
		latency = 0
	}
	if agentResp.Status == protocol.StatusOK {
		agentRec.rttMs.Store(latency)
		agentRec.lastHeartbeat.Store(time.Now().UnixMilli())
	}

	_ = protocol.WriteStreamOpenResp(clientStream, &protocol.StreamOpenResp{
		Status:        agentResp.Status,
		DialLatencyMs: uint32(latency),
		BoundAddr:     agentResp.BoundAddr,
		ErrMsg:        agentResp.ErrMsg,
	})
}

func (s *Server) handleClientTCPStream(ctx context.Context, clientStream *yamux.Stream, agentRec *AgentRecord, req *protocol.StreamOpenReq) {
	openTimeout := clampOpenTimeout(req.TimeoutMs)

	agentStream, err := agentRec.Session.OpenStream()
	if err != nil {
		status := protocol.StatusErrDialFailed
		if agentRec.Session.IsClosed() {
			status = protocol.StatusErrNodeOffline
		}
		_ = protocol.WriteStreamOpenResp(clientStream, &protocol.StreamOpenResp{
			Status: status,
			ErrMsg: err.Error(),
		})
		return
	}
	defer agentStream.Close()

	_ = agentStream.SetDeadline(time.Now().Add(openTimeout))
	if err := protocol.WriteStreamOpenReq(agentStream, req); err != nil {
		_ = protocol.WriteStreamOpenResp(clientStream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrDialFailed,
			ErrMsg: err.Error(),
		})
		return
	}

	agentResp, err := protocol.ReadStreamOpenResp(agentStream)
	if err != nil {
		_ = protocol.WriteStreamOpenResp(clientStream, &protocol.StreamOpenResp{
			Status: protocol.StatusErrDialFailed,
			ErrMsg: err.Error(),
		})
		return
	}
	_ = agentStream.SetDeadline(time.Time{})

	if err := protocol.WriteStreamOpenResp(clientStream, agentResp); err != nil {
		return
	}
	if agentResp.Status != protocol.StatusOK {
		return
	}

	agentRec.activeStreams.Add(1)
	agentRec.totalStreams.Add(1)
	defer agentRec.activeStreams.Add(-1)

	spliceStreams(ctx, clientStream, agentStream,
		func(n int64) { agentRec.txBytes.Add(n) },
		func(n int64) { agentRec.rxBytes.Add(n) },
	)
}

func clampOpenTimeout(timeoutMs uint32) time.Duration {
	if timeoutMs == 0 {
		return defaultOpenTimeout
	}
	d := time.Duration(timeoutMs) * time.Millisecond
	if d < minOpenTimeout {
		return minOpenTimeout
	}
	if d > maxOpenTimeout {
		return maxOpenTimeout
	}
	return d
}

// spliceStreams performs full-duplex copying between clientStream and agentStream
// using 32KB pooled buffers, half-close propagation, and atomic byte callbacks.
func spliceStreams(ctx context.Context, clientStream, agentStream *yamux.Stream, onTx, onRx func(int64)) {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			now := time.Now()
			_ = clientStream.SetDeadline(now)
			_ = agentStream.SetDeadline(now)
			_ = clientStream.Close()
			_ = agentStream.Close()
		case <-done:
		}
	}()
	defer close(done)

	var wg sync.WaitGroup
	wg.Add(1)

	// Client -> Agent (egress upload = TX)
	go func() {
		defer wg.Done()
		bufPtr := copyBufPool.Get().(*[]byte)
		defer copyBufPool.Put(bufPtr)

		reader := &netguard.CountingReader{
			R:       clientStream,
			OnBytes: onTx,
		}
		_, err := io.CopyBuffer(writerOnly{agentStream}, reader, *bufPtr)
		if err != nil {
			_ = agentStream.SetDeadline(time.Now())
			_ = agentStream.Close()
		} else {
			halfCloseWrite(agentStream)
		}
	}()

	// Agent -> Client (ingress download = RX)
	bufPtr := copyBufPool.Get().(*[]byte)
	reader := &netguard.CountingReader{
		R:       agentStream,
		OnBytes: onRx,
	}
	_, err := io.CopyBuffer(writerOnly{clientStream}, reader, *bufPtr)
	copyBufPool.Put(bufPtr)
	if err != nil {
		_ = clientStream.SetDeadline(time.Now())
		_ = clientStream.Close()
	} else {
		halfCloseWrite(clientStream)
	}

	wg.Wait()
}
