package relay

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	"github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

func makeSignedHandshake(token, role, identity string) protocol.HandshakeReq {
	ts := time.Now().Unix()
	nonce := crypto.GenerateRandomToken(16)
	proof := crypto.ComputeHandshakeProof(token, role, identity, ts, nonce)
	req := protocol.HandshakeReq{
		Magic:        protocol.MagicString,
		Version:      protocol.ProtocolVersion,
		Role:         role,
		Timestamp:    ts,
		Nonce:        nonce,
		AuthProof:    proof,
		OS:           "linux",
		Arch:         "amd64",
		AgentVersion: buildinfo.Version,
	}
	if role == protocol.RoleAgent {
		req.NodeID = identity
	} else {
		req.ClientID = identity
	}
	return req
}

// pipeAddr implements net.Addr with a real IP:port string for in-memory tests.
type pipeAddr string

func (a pipeAddr) Network() string { return "tcp" }
func (a pipeAddr) String() string  { return string(a) }

type addrConn struct {
	net.Conn
	remoteAddr net.Addr
	localAddr  net.Addr
}

func (c *addrConn) RemoteAddr() net.Addr { return c.remoteAddr }
func (c *addrConn) LocalAddr() net.Addr  { return c.localAddr }

// pipeListener is a zero-OS-socket in-memory net.Listener backed by net.Pipe().
type pipeListener struct {
	addr   net.Addr
	ch     chan net.Conn
	done   chan struct{}
	closed sync.Once
}

func newPipeListener(addr string) *pipeListener {
	return &pipeListener{
		addr: pipeAddr(addr),
		ch:   make(chan net.Conn, 128),
		done: make(chan struct{}),
	}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.closed.Do(func() { close(l.done) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return l.addr }

func (l *pipeListener) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	return l.DialWithRemote(ctx, "127.0.0.1:45000")
}

func (l *pipeListener) DialWithRemote(ctx context.Context, remote string) (net.Conn, error) {
	select {
	case <-l.done:
		return nil, net.ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	srvEnd, cliEnd := net.Pipe()
	wrappedSrv := &addrConn{Conn: srvEnd, localAddr: l.addr, remoteAddr: pipeAddr(remote)}
	wrappedCli := &addrConn{Conn: cliEnd, localAddr: pipeAddr(remote), remoteAddr: l.addr}
	select {
	case l.ch <- wrappedSrv:
		return wrappedCli, nil
	case <-l.done:
		_ = srvEnd.Close()
		_ = cliEnd.Close()
		return nil, net.ErrClosed
	case <-ctx.Done():
		_ = srvEnd.Close()
		_ = cliEnd.Close()
		return nil, ctx.Err()
	}
}

// TestInMemoryFullDataPlaneAnd50Agents executes the complete Relay v2 TLS 1.3 HMAC handshake,
// anti-replay protection, Yamux reverse-tunnel multiplexing, StreamKindPing, StreamKindTCP splicing,
// private/offline error propagation, HTTP control endpoints, and 50 concurrent agents
// entirely over in-memory net.Pipe connections (requiring zero OS sockets).
func TestInMemoryFullDataPlaneAnd50Agents(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const token = "inmem-cluster-secret-v2"
	srv, err := NewServer(Config{
		RelayID:         "relay-inmem",
		AuthToken:       token,
		MetricsInterval: 100 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// Verify hardened HTTP /healthz (zero-recon for anonymous callers, full diagnostics when authenticated)
	// and strict zero-anonymous /api/nodes (including query-string secret rejection & HMAC anti-replay).
	handler := srv.ctrl.Handler()
	{
		rrAnon := httptest.NewRecorder()
		handler.ServeHTTP(rrAnon, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if rrAnon.Code != http.StatusOK {
			t.Fatalf("expected 200 on anonymous /healthz, got %d", rrAnon.Code)
		}
		var anonBody map[string]any
		_ = json.Unmarshal(rrAnon.Body.Bytes(), &anonBody)
		if anonBody["status"] != "ok" || anonBody["relayId"] != nil || anonBody["certFingerprint"] != nil {
			t.Fatalf("anonymous /healthz leaked metadata: %+v", anonBody)
		}

		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		crypto.SignControlHTTPHeaders(token, http.MethodGet, "/healthz", req.Header)
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 on authenticated /healthz, got %d", rr.Code)
		}
		var body map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &body)
		if body["relayId"] != "relay-inmem" || body["certFingerprint"] != srv.CertFingerprint() || body["version"] != buildinfo.Version {
			t.Fatalf("unexpected authenticated /healthz body: %+v", body)
		}

		// Replaying the exact same HMAC nonce MUST be rejected on protected endpoints!
		rrReplay := httptest.NewRecorder()
		reqReplay := httptest.NewRequest(http.MethodGet, "/api/nodes", nil)
		crypto.SignControlHTTPHeaders(token, http.MethodGet, "/api/nodes", reqReplay.Header)
		handler.ServeHTTP(rrReplay, reqReplay)
		if rrReplay.Code != http.StatusOK {
			t.Fatalf("expected 200 on first signed /api/nodes, got %d", rrReplay.Code)
		}
		rrReplay2 := httptest.NewRecorder()
		handler.ServeHTTP(rrReplay2, reqReplay)
		if rrReplay2.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on replayed HMAC nonce, got %d", rrReplay2.Code)
		}

		// Query-string ?token= MUST be rejected!
		rrQuery := httptest.NewRecorder()
		handler.ServeHTTP(rrQuery, httptest.NewRequest(http.MethodGet, "/api/nodes?token="+token, nil))
		if rrQuery.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 rejecting query-string token leak, got %d", rrQuery.Code)
		}

		// Unauthorized /api/nodes
		rrUnauth := httptest.NewRecorder()
		handler.ServeHTTP(rrUnauth, httptest.NewRequest(http.MethodGet, "/api/nodes", nil))
		if rrUnauth.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on unauth /api/nodes, got %d", rrUnauth.Code)
		}
	}

	// Helper to connect a simulated agent over TLS 1.3 + net.Pipe directly into handleTunnelConn.
	connectInMemAgent := func(nodeID string, echoHandler func(req *protocol.StreamOpenReq, st *yamux.Stream)) (*yamux.Session, func()) {
		serverRaw, clientRaw := net.Pipe()
		tlsSrvConn := tls.Server(serverRaw, srv.tlsCfg)
		tlsCliConn := tls.Client(clientRaw, crypto.ClientTLSConfig("localhost", false, srv.CertFingerprint()))

		srv.wg.Add(1)
		go func() {
			defer srv.wg.Done()
			srv.handleTunnelConn(ctx, tlsSrvConn)
		}()

		if err := tlsCliConn.Handshake(); err != nil {
			t.Fatalf("agent %s tls handshake: %v", nodeID, err)
		}
		hsReq := makeSignedHandshake(token, protocol.RoleAgent, nodeID)
		hsReq.NodeName = "Node " + nodeID
		hsReq.Region = "us-east"
		hsReq.Tags = []string{"inmem"}
		hsReq.Hostname = nodeID + ".local"
		hsReq.ExitIP = "203.0.113.5"

		if err := protocol.WriteJSONFrame(tlsCliConn, &hsReq); err != nil {
			t.Fatalf("agent %s write handshake: %v", nodeID, err)
		}
		var resp protocol.HandshakeResp
		if err := protocol.ReadJSONFrame(tlsCliConn, &resp); err != nil {
			t.Fatalf("agent %s read handshake resp: %v", nodeID, err)
		}
		if !resp.OK || resp.AssignedID != nodeID || resp.CertFingerprint != srv.CertFingerprint() {
			t.Fatalf("agent %s handshake failed: %+v", nodeID, resp)
		}

		sess, err := yamux.Server(tlsCliConn, relayYamuxConfig())
		if err != nil {
			t.Fatalf("agent %s yamux.Server: %v", nodeID, err)
		}

		go func() {
			for {
				st, err := sess.AcceptStream()
				if err != nil {
					return
				}
				go func(stream *yamux.Stream) {
					defer stream.Close()
					req, err := protocol.ReadStreamOpenReq(stream)
					if err != nil {
						return
					}
					echoHandler(req, stream)
				}(st)
			}
		}()

		return sess, func() {
			_ = clientRaw.Close()
			_ = sess.Close()
		}
	}

	// Connect 50 concurrent in-memory TLS 1.3 + Yamux agents.
	const numAgents = 50
	closers := make([]func(), numAgents)
	var regWg sync.WaitGroup
	for i := 0; i < numAgents; i++ {
		regWg.Add(1)
		go func(idx int) {
			defer regWg.Done()
			nid := fmt.Sprintf("inmem-agent-%03d", idx)
			_, closeFn := connectInMemAgent(nid, func(req *protocol.StreamOpenReq, st *yamux.Stream) {
				switch req.Kind {
				case protocol.StreamKindPing:
					_ = protocol.WriteStreamOpenResp(st, &protocol.StreamOpenResp{Status: protocol.StatusOK})
				case protocol.StreamKindTCP:
					if req.Host == "127.0.0.1" && req.Port == 9999 {
						_ = protocol.WriteStreamOpenResp(st, &protocol.StreamOpenResp{
							Status: protocol.StatusErrPrivateBlocked,
							ErrMsg: "private blocked",
						})
						return
					}
					_ = protocol.WriteStreamOpenResp(st, &protocol.StreamOpenResp{
						Status:        protocol.StatusOK,
						DialLatencyMs: 2,
						BoundAddr:     "203.0.113.5:40000",
					})
					buf := make([]byte, 4096)
					n, err := st.Read(buf)
					if err != nil && n == 0 {
						return
					}
					_, _ = fmt.Fprintf(st, "REPLY(%s):%s", nid, string(buf[:n]))
				}
			})
			closers[idx] = closeFn
		}(i)
	}
	regWg.Wait()
	defer func() {
		for _, fn := range closers {
			if fn != nil {
				fn()
			}
		}
	}()

	// Wait until all 50 agents appear in sharded registry.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && len(srv.SnapshotNodes()) < numAgents {
		time.Sleep(10 * time.Millisecond)
	}
	if got := len(srv.SnapshotNodes()); got != numAgents {
		t.Fatalf("expected %d registered agents, got %d", numAgents, got)
	}

	// Verify /api/nodes returns all 50 nodes with AgentVersion populated.
	{
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/nodes", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 on authed /api/nodes, got %d", rr.Code)
		}
		var snap protocol.ControlMessage
		if err := json.Unmarshal(rr.Body.Bytes(), &snap); err != nil {
			t.Fatalf("unmarshal /api/nodes: %v", err)
		}
		if len(snap.Nodes) != numAgents {
			t.Fatalf("expected %d nodes in /api/nodes, got %d", numAgents, len(snap.Nodes))
		}
		if snap.Nodes[0].AgentVersion != buildinfo.Version {
			t.Fatalf("expected AgentVersion=%q, got %q", buildinfo.Version, snap.Nodes[0].AgentVersion)
		}
	}

	// Verify bad HMAC proof is rejected.
	{
		sPipe, cPipe := net.Pipe()
		srvTLS := tls.Server(sPipe, srv.tlsCfg)
		cliTLS := tls.Client(cPipe, crypto.ClientTLSConfig("localhost", false, srv.CertFingerprint()))
		srv.wg.Add(1)
		go func() {
			defer srv.wg.Done()
			srv.handleTunnelConn(ctx, srvTLS)
		}()
		_ = cliTLS.Handshake()
		badReq := makeSignedHandshake("wrong-secret", protocol.RoleClient, "bad-client")
		_ = protocol.WriteJSONFrame(cliTLS, &badReq)
		var resp protocol.HandshakeResp
		_ = protocol.ReadJSONFrame(cliTLS, &resp)
		_ = cPipe.Close()
		if resp.OK {
			t.Fatalf("expected bad HMAC handshake rejection")
		}
	}

	// Connect an in-memory TLS 1.3 + Yamux Client and verify REPLAY ATTACK rejection.
	clientReq := makeSignedHandshake(token, protocol.RoleClient, "inmem-client")
	sPipe, cPipe := net.Pipe()
	srvTLS := tls.Server(sPipe, srv.tlsCfg)
	cliTLS := tls.Client(cPipe, crypto.ClientTLSConfig("localhost", false, srv.CertFingerprint()))
	srv.wg.Add(1)
	go func() {
		defer srv.wg.Done()
		srv.handleTunnelConn(ctx, srvTLS)
	}()
	if err := cliTLS.Handshake(); err != nil {
		t.Fatalf("client tls handshake: %v", err)
	}
	if err := protocol.WriteJSONFrame(cliTLS, &clientReq); err != nil {
		t.Fatalf("client write handshake: %v", err)
	}
	var cResp protocol.HandshakeResp
	if err := protocol.ReadJSONFrame(cliTLS, &cResp); err != nil || !cResp.OK {
		t.Fatalf("client handshake failed: %+v err=%v", cResp, err)
	}
	if cResp.CertFingerprint != srv.CertFingerprint() {
		t.Fatalf("expected CertFingerprint in HandshakeResp")
	}

	// Replaying the EXACT same valid HandshakeReq (same Nonce + HMAC) MUST be rejected!
	{
		sRep, cRep := net.Pipe()
		srvTLSRep := tls.Server(sRep, srv.tlsCfg)
		cliTLSRep := tls.Client(cRep, crypto.ClientTLSConfig("localhost", false, srv.CertFingerprint()))
		srv.wg.Add(1)
		go func() {
			defer srv.wg.Done()
			srv.handleTunnelConn(ctx, srvTLSRep)
		}()
		_ = cliTLSRep.Handshake()
		_ = protocol.WriteJSONFrame(cliTLSRep, &clientReq)
		var repResp protocol.HandshakeResp
		_ = protocol.ReadJSONFrame(cliTLSRep, &repResp)
		_ = cRep.Close()
		if repResp.OK {
			t.Fatalf("expected replayed handshake nonce to be rejected")
		}
	}

	clientSess, err := yamux.Client(cliTLS, relayYamuxConfig())
	if err != nil {
		t.Fatalf("client yamux: %v", err)
	}
	defer clientSess.Close()

	// Concurrently run Ping + TCP echo streams across all 50 agents!
	var streamWg sync.WaitGroup
	errCh := make(chan error, numAgents*2)
	for i := 0; i < numAgents; i++ {
		nid := fmt.Sprintf("inmem-agent-%03d", i)
		streamWg.Add(2)

		go func(nodeID string) {
			defer streamWg.Done()
			st, err := clientSess.OpenStream()
			if err != nil {
				errCh <- err
				return
			}
			defer st.Close()
			if err := protocol.WriteStreamOpenReq(st, &protocol.StreamOpenReq{
				Version:      protocol.WireVersion,
				Kind:         protocol.StreamKindPing,
				TargetNodeID: nodeID,
			}); err != nil {
				errCh <- err
				return
			}
			resp, err := protocol.ReadStreamOpenResp(st)
			if err != nil || resp.Status != protocol.StatusOK {
				errCh <- fmt.Errorf("ping %s failed: resp=%+v err=%v", nodeID, resp, err)
			}
		}(nid)

		go func(nodeID string) {
			defer streamWg.Done()
			st, err := clientSess.OpenStream()
			if err != nil {
				errCh <- err
				return
			}
			defer st.Close()
			if err := protocol.WriteStreamOpenReq(st, &protocol.StreamOpenReq{
				Version:      protocol.WireVersion,
				Kind:         protocol.StreamKindTCP,
				TargetNodeID: nodeID,
				AddrType:     protocol.AddrTypeDomain,
				Host:         "example.com",
				Port:         80,
			}); err != nil {
				errCh <- err
				return
			}
			resp, err := protocol.ReadStreamOpenResp(st)
			if err != nil || resp.Status != protocol.StatusOK {
				errCh <- fmt.Errorf("open %s failed: resp=%+v err=%v", nodeID, resp, err)
				return
			}
			msg := []byte("hello-" + nodeID)
			if _, err := st.Write(msg); err != nil {
				errCh <- err
				return
			}
			reply, err := io.ReadAll(st)
			if err != nil {
				errCh <- err
				return
			}
			expected := []byte("REPLY(" + nodeID + "):hello-" + nodeID)
			if !bytes.Equal(reply, expected) {
				errCh <- fmt.Errorf("reply mismatch for %s: got %q want %q", nodeID, string(reply), string(expected))
			}
		}(nid)
	}
	streamWg.Wait()
	close(errCh)
	for e := range errCh {
		t.Error(e)
	}

	// Verify private blocked status relay & offline node status.
	{
		st, _ := clientSess.OpenStream()
		_ = protocol.WriteStreamOpenReq(st, &protocol.StreamOpenReq{
			Version: protocol.WireVersion, Kind: protocol.StreamKindTCP,
			TargetNodeID: "inmem-agent-000", Host: "127.0.0.1", Port: 9999,
		})
		resp, err := protocol.ReadStreamOpenResp(st)
		_ = st.Close()
		if err != nil || resp.Status != protocol.StatusErrPrivateBlocked {
			t.Fatalf("expected StatusErrPrivateBlocked, got resp=%+v err=%v", resp, err)
		}

		stOff, _ := clientSess.OpenStream()
		_ = protocol.WriteStreamOpenReq(stOff, &protocol.StreamOpenReq{
			Version: protocol.WireVersion, Kind: protocol.StreamKindTCP,
			TargetNodeID: "missing-node", Host: "example.com", Port: 80,
		})
		respOff, err := protocol.ReadStreamOpenResp(stOff)
		_ = stOff.Close()
		if err != nil || respOff.Status != protocol.StatusErrNodeOffline {
			t.Fatalf("expected StatusErrNodeOffline, got resp=%+v err=%v", respOff, err)
		}
	}

	// Verify probeNode and metrics sampling update counters cleanly.
	if _, err := srv.probeNode(ctx, "inmem-agent-000"); err != nil {
		t.Fatalf("probeNode failed: %v", err)
	}
	srv.ctrl.sampleAndBroadcastMetrics(time.Now().Add(time.Second))

	nodes := srv.SnapshotNodes()
	for _, n := range nodes {
		if n.TotalStreams < 1 || n.TxBytes == 0 || n.RxBytes == 0 {
			t.Fatalf("expected non-zero telemetry for %s, got %+v", n.ID, n)
		}
	}

	// Verify DisconnectNode removes node cleanly.
	if err := srv.DisconnectNode("inmem-agent-000"); err != nil {
		t.Fatalf("DisconnectNode: %v", err)
	}
	if _, ok := srv.ctrl.Get("inmem-agent-000"); ok {
		t.Fatalf("expected inmem-agent-000 to be removed after DisconnectNode")
	}

	cancel()
	_ = cPipe.Close()
	for _, fn := range closers {
		if fn != nil {
			fn()
		}
	}
	srv.shutdownResources()
	srv.wg.Wait()
}

// TestInMemorySinglePortTLSDemuxHTTPSWSSAndYamux exercises the full v2 single-port
// TLS 1.3 multiplexer (HTTPS + WSS + Yamux + Live ExitIP MetaUpdate + Plain-HTTP rejection)
// completely in-memory with zero OS sockets.
func TestInMemorySinglePortTLSDemuxHTTPSWSSAndYamux(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const token = "demux-secret-v2"
	srv, err := NewServer(Config{
		RelayID:         "relay-demux-inmem",
		AuthToken:       token,
		AllowPlainHTTP:  false,
		MetricsInterval: 200 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	pipeLn := newPipeListener("127.0.0.1:33000")
	demux := newSinglePortDemux(ctx, pipeLn, srv.tlsCfg, false)
	demux.start()
	defer demux.close()

	httpSrv := &http.Server{Handler: srv.ctrl.Handler(), ReadHeaderTimeout: 5 * time.Second}
	srv.wg.Add(2)
	go srv.serveTunnel(ctx, demux.tunnelLn)
	go func() {
		defer srv.wg.Done()
		_ = httpSrv.Serve(demux.httpLn)
	}()
	defer func() {
		cancel()
		demux.close()
		srv.ctrl.CloseAllAgents()
		srv.closeAllClientSessions()
		srv.ctrl.Close()
		_ = httpSrv.Close()
		srv.wg.Wait()
	}()

	// 1. Plain HTTP on single-port mode with AllowPlainHTTP=false MUST be rejected immediately!
	{
		rawConn, err := pipeLn.DialContext(ctx, "tcp", "127.0.0.1:33000")
		if err != nil {
			t.Fatalf("dial plain: %v", err)
		}
		_, _ = io.WriteString(rawConn, "GET /healthz HTTP/1.1\r\nHost: localhost\r\n\r\n")
		_ = rawConn.SetReadDeadline(time.Now().Add(2 * time.Second))
		var one [1]byte
		_, readErr := rawConn.Read(one[:])
		_ = rawConn.Close()
		if readErr == nil {
			t.Fatalf("expected plain HTTP connection to be rejected when allowPlainHTTP=false")
		}
	}

	// 2. HTTPS GET /healthz and /api/nodes over TLS 1.3 pinned client on the SAME port!
	httpsClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext:     pipeLn.DialContext,
			TLSClientConfig: crypto.ClientTLSConfig("localhost", false, srv.CertFingerprint()),
		},
	}
	{
		hReq, _ := http.NewRequest(http.MethodGet, "https://localhost:33000/healthz", nil)
		crypto.SignControlHTTPHeaders(token, http.MethodGet, "/healthz", hReq.Header)
		resp, err := httpsClient.Do(hReq)
		if err != nil {
			t.Fatalf("HTTPS GET /healthz: %v", err)
		}
		var health map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&health)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || health["relayId"] != "relay-demux-inmem" {
			t.Fatalf("unexpected HTTPS /healthz: status=%d body=%+v", resp.StatusCode, health)
		}

		req, _ := http.NewRequest(http.MethodGet, "https://localhost:33000/api/nodes", nil)
		crypto.SignControlHTTPHeaders(token, http.MethodGet, "/api/nodes", req.Header)
		apiResp, err := httpsClient.Do(req)
		if err != nil {
			t.Fatalf("HTTPS GET /api/nodes: %v", err)
		}
		_ = apiResp.Body.Close()
		if apiResp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 on HTTPS /api/nodes, got %d", apiResp.StatusCode)
		}
	}

	// 3. WSS /ws/control over TLS 1.3 on the SAME port (zero-secret HMAC headers, never ?token=)!
	wsDialer := websocket.Dialer{
		HandshakeTimeout: 5 * time.Second,
		NetDialContext:   pipeLn.DialContext,
		TLSClientConfig:  crypto.ClientTLSConfig("localhost", false, srv.CertFingerprint()),
	}
	wsHeaders := http.Header{}
	crypto.SignControlHTTPHeaders(token, http.MethodGet, "/ws/control", wsHeaders)
	wsConn, _, err := wsDialer.DialContext(ctx, "wss://localhost:33000/ws/control", wsHeaders)
	if err != nil {
		t.Fatalf("WSS dial /ws/control: %v", err)
	}
	defer wsConn.Close()

	var snapMsg protocol.ControlMessage
	_ = wsConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := wsConn.ReadJSON(&snapMsg); err != nil {
		t.Fatalf("WSS read snapshot: %v", err)
	}
	if snapMsg.Type != protocol.CtrlMsgSnapshot {
		t.Fatalf("expected snapshot frame, got %q", snapMsg.Type)
	}

	// 4. Yamux Exit Agent on the EXACT SAME TLS 1.3 port!
	agentRaw, err := pipeLn.DialContext(ctx, "tcp", "127.0.0.1:33000")
	if err != nil {
		t.Fatalf("dial agent: %v", err)
	}
	agentTLS := tls.Client(agentRaw, crypto.ClientTLSConfig("localhost", false, srv.CertFingerprint()))
	if err := agentTLS.Handshake(); err != nil {
		t.Fatalf("agent TLS handshake: %v", err)
	}
	agReq := makeSignedHandshake(token, protocol.RoleAgent, "demux-agent-1")
	agReq.ExitIP = "203.0.113.1"
	if err := protocol.WriteJSONFrame(agentTLS, &agReq); err != nil {
		t.Fatalf("agent write handshake: %v", err)
	}
	var agResp protocol.HandshakeResp
	if err := protocol.ReadJSONFrame(agentTLS, &agResp); err != nil || !agResp.OK {
		t.Fatalf("agent handshake failed: %+v err=%v", agResp, err)
	}
	agentSess, err := yamux.Server(agentTLS, relayYamuxConfig())
	if err != nil {
		t.Fatalf("agent yamux.Server: %v", err)
	}
	defer agentSess.Close()

	// WSS subscriber receives CtrlMsgNodeUpsert with initial ExitIP.
	var upsertMsg protocol.ControlMessage
	_ = wsConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := wsConn.ReadJSON(&upsertMsg); err != nil {
		t.Fatalf("WSS read upsert: %v", err)
	}
	if upsertMsg.Type != protocol.CtrlMsgNodeUpsert || upsertMsg.Node == nil || upsertMsg.Node.ExitIP != "203.0.113.1" {
		t.Fatalf("unexpected upsert: %+v", upsertMsg)
	}

	// 5. Live In-Band Exit IP Update via StreamKindMetaUpdate!
	{
		metaSt, err := agentSess.OpenStream()
		if err != nil {
			t.Fatalf("agent OpenStream meta: %v", err)
		}
		if err := protocol.WriteStreamOpenReq(metaSt, &protocol.StreamOpenReq{
			Version:      protocol.WireVersion,
			Kind:         protocol.StreamKindMetaUpdate,
			TargetNodeID: "demux-agent-1",
		}); err != nil {
			t.Fatalf("write meta open req: %v", err)
		}
		if err := protocol.WriteJSONFrame(metaSt, &protocol.AgentMetaUpdate{
			ExitIP:  "198.51.100.222",
			Country: "JP",
			City:    "Tokyo",
			ISP:     "NTT",
		}); err != nil {
			t.Fatalf("write meta json: %v", err)
		}
		metaResp, err := protocol.ReadStreamOpenResp(metaSt)
		_ = metaSt.Close()
		if err != nil || metaResp.Status != protocol.StatusOK {
			t.Fatalf("meta update failed: resp=%+v err=%v", metaResp, err)
		}

		// WSS subscriber MUST receive a CtrlMsgNodeUpsert reflecting the new ExitIP!
		var ipUpsert protocol.ControlMessage
		deadline := time.Now().Add(3 * time.Second)
		found := false
		for time.Now().Before(deadline) {
			_ = wsConn.SetReadDeadline(deadline)
			if err := wsConn.ReadJSON(&ipUpsert); err != nil {
				t.Fatalf("WSS read meta upsert: %v", err)
			}
			if ipUpsert.Type == protocol.CtrlMsgNodeUpsert && ipUpsert.Node != nil &&
				ipUpsert.Node.ID == "demux-agent-1" && ipUpsert.Node.ExitIP == "198.51.100.222" {
				if ipUpsert.Node.Country != "JP" || ipUpsert.Node.City != "Tokyo" || ipUpsert.Node.ISP != "NTT" {
					t.Fatalf("expected updated geo/ISP metadata, got %+v", ipUpsert.Node)
				}
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("did not receive CtrlMsgNodeUpsert for live ExitIP change")
		}
	}

	// Invalid ExitIP in MetaUpdate must be rejected and NOT overwrite stored ExitIP.
	{
		badMetaSt, err := agentSess.OpenStream()
		if err != nil {
			t.Fatalf("open bad meta stream: %v", err)
		}
		_ = protocol.WriteStreamOpenReq(badMetaSt, &protocol.StreamOpenReq{
			Version: protocol.WireVersion, Kind: protocol.StreamKindMetaUpdate, TargetNodeID: "demux-agent-1",
		})
		_ = protocol.WriteJSONFrame(badMetaSt, &protocol.AgentMetaUpdate{ExitIP: "not-an-ip"})
		badResp, err := protocol.ReadStreamOpenResp(badMetaSt)
		_ = badMetaSt.Close()
		if err != nil || badResp.Status != protocol.StatusErrBadRequest {
			t.Fatalf("expected StatusErrBadRequest for malformed ExitIP, got resp=%+v err=%v", badResp, err)
		}
		rec, ok := srv.ctrl.Get("demux-agent-1")
		if !ok || rec.ExitIP() != "198.51.100.222" {
			t.Fatalf("stored ExitIP should remain 198.51.100.222, got ok=%v ip=%q", ok, rec.ExitIP())
		}
	}
}

func TestInMemorySinglePortAllowPlainHTTP(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv, err := NewServer(Config{
		RelayID:        "relay-plain-ok",
		AuthToken:      "tok",
		AllowPlainHTTP: true,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	pipeLn := newPipeListener("127.0.0.1:33000")
	demux := newSinglePortDemux(ctx, pipeLn, srv.tlsCfg, true)
	demux.start()
	httpSrv := &http.Server{Handler: srv.ctrl.Handler(), ReadHeaderTimeout: 5 * time.Second}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = httpSrv.Serve(demux.httpLn)
	}()
	defer func() {
		cancel()
		demux.close()
		_ = httpSrv.Close()
		<-done
	}()

	plainConn, err := pipeLn.DialContext(ctx, "tcp", "127.0.0.1:33000")
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer plainConn.Close()
	_, _ = io.WriteString(plainConn, "GET /healthz HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(plainConn), nil)
	if err != nil {
		t.Fatalf("ReadResponse plain HTTP: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 when allowPlainHTTP=true, got %d", resp.StatusCode)
	}
}

func TestAuthGuardBruteForceAndBoundedMemory(t *testing.T) {
	// 1. Deterministic clock sliding-window & cooldown tests.
	now := time.Unix(1_700_000_000, 0)
	guard := NewAuthGuard(20, 5*time.Minute, 60*time.Second)
	guard.nowFn = func() time.Time { return now }

	for i := 0; i < 19; i++ {
		if blocked := guard.RecordFailure("198.51.100.7:54321"); blocked {
			t.Fatalf("should not block before 20th failure (attempt %d)", i+1)
		}
		if guard.IsBlocked("198.51.100.7") {
			t.Fatalf("IP should not be blocked at %d failures", i+1)
		}
	}
	// 20th failure via IPv4-mapped IPv6 form MUST collapse to same IP and trigger block!
	if blocked := guard.RecordFailure("[::ffff:198.51.100.7]:9999"); !blocked {
		t.Fatalf("expected 20th failure to block IP")
	}
	if !guard.IsBlocked("198.51.100.7:1111") {
		t.Fatalf("expected IP to be blocked during cooldown")
	}
	// Advance 59s -> still blocked.
	now = now.Add(59 * time.Second)
	if !guard.IsBlocked("198.51.100.7") {
		t.Fatalf("expected IP to remain blocked at 59s")
	}
	// Advance past 60s -> unblocked!
	now = now.Add(2 * time.Second)
	if guard.IsBlocked("198.51.100.7") {
		t.Fatalf("expected IP to unblock after 60s cooldown")
	}

	// 2. Bounded map size prevents OOM under distributed scan flood.
	bounded := NewAuthGuard(20, 5*time.Minute, 60*time.Second)
	bounded.maxEntries = 100
	for i := 0; i < 500; i++ {
		bounded.RecordFailure(fmt.Sprintf("10.0.%d.%d:1234", i/256, i%256))
	}
	if count := bounded.EntryCount(); count > 100 {
		t.Fatalf("expected bounded map <= 100 entries, got %d", count)
	}

	// 3. HTTP /api/nodes and tunnel handshake enforce AuthGuard (429 + immediate drop).
	const token = "valid-secret"
	srv, err := NewServer(Config{RelayID: "relay-ag", AuthToken: token})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	srv.authGuard = NewAuthGuard(3, 5*time.Minute, 60*time.Second)
	srv.ctrl.authGuard = srv.authGuard

	handler := srv.ctrl.Handler()
	attackerAddr := "203.0.113.66:40001"
	for i := 0; i < 3; i++ {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/nodes", nil)
		req.Header.Set("Authorization", "Bearer wrong")
		req.RemoteAddr = attackerAddr
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, rr.Code)
		}
	}
	// Even with the VALID token, attacker IP must now receive 429 Too Many Requests!
	rrBlocked := httptest.NewRecorder()
	reqValid := httptest.NewRequest(http.MethodGet, "/api/nodes", nil)
	reqValid.Header.Set("Authorization", "Bearer "+token)
	reqValid.RemoteAddr = attackerAddr
	handler.ServeHTTP(rrBlocked, reqValid)
	if rrBlocked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 for blocked IP even with valid token, got %d", rrBlocked.Code)
	}

	// And tunnel handshake from that blocked IP must be immediately dropped!
	sPipe, cPipe := net.Pipe()
	wrappedSrv := &addrConn{Conn: sPipe, remoteAddr: pipeAddr(attackerAddr), localAddr: pipeAddr("127.0.0.1:33000")}
	go srv.handleTunnelConn(context.Background(), wrappedSrv)
	_ = cPipe.SetDeadline(time.Now().Add(2 * time.Second))
	validHS := makeSignedHandshake(token, protocol.RoleClient, "attacker-client")
	_ = protocol.WriteJSONFrame(cPipe, &validHS)
	var resp protocol.HandshakeResp
	if err := protocol.ReadJSONFrame(cPipe, &resp); err == nil {
		t.Fatalf("expected blocked IP tunnel handshake to be closed, got resp=%+v", resp)
	}
	_ = cPipe.Close()
}

// blackholeConn simulates a silent half-open TCP socket (e.g. residential NAT table drop)
// once blackholed is set to true: reads and writes block until Close() or deadline.
type blackholeConn struct {
	net.Conn
	blackholed atomic.Bool
	closed     chan struct{}
	closeOnce  sync.Once
}

func newBlackholeConn(c net.Conn) *blackholeConn {
	return &blackholeConn{Conn: c, closed: make(chan struct{})}
}

func (b *blackholeConn) Read(p []byte) (int, error) {
	if b.blackholed.Load() {
		<-b.closed
		return 0, net.ErrClosed
	}
	return b.Conn.Read(p)
}

func (b *blackholeConn) Write(p []byte) (int, error) {
	if b.blackholed.Load() {
		// Silently swallow writes like a half-open NAT socket until close.
		return len(p), nil
	}
	return b.Conn.Write(p)
}

func (b *blackholeConn) Close() error {
	b.closeOnce.Do(func() { close(b.closed) })
	return b.Conn.Close()
}

func TestDeadPeerWatchdogClosesZombieSession(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const token = "watchdog-secret"
	srv, err := NewServer(Config{
		RelayID:   "relay-wd",
		AuthToken: token,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	// Speed up watchdog for deterministic sub-second test.
	srv.pingInterval = 35 * time.Millisecond
	srv.pingTimeout = 50 * time.Millisecond
	srv.maxPingFailures = 2

	sRaw, cRaw := net.Pipe()
	bhSrv := newBlackholeConn(sRaw)
	defer bhSrv.Close()
	defer cRaw.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.handleTunnelConn(ctx, bhSrv)
	}()

	req := makeSignedHandshake(token, protocol.RoleAgent, "zombie-agent")
	if err := protocol.WriteJSONFrame(cRaw, &req); err != nil {
		t.Fatalf("write handshake: %v", err)
	}
	var resp protocol.HandshakeResp
	if err := protocol.ReadJSONFrame(cRaw, &resp); err != nil || !resp.OK {
		t.Fatalf("handshake failed: %+v err=%v", resp, err)
	}

	agSess, err := yamux.Server(cRaw, relayYamuxConfig())
	if err != nil {
		t.Fatalf("yamux.Server: %v", err)
	}
	defer agSess.Close()

	// Wait for agent registration and initial successful ping.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := srv.ctrl.Get("zombie-agent"); ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, ok := srv.ctrl.Get("zombie-agent"); !ok {
		t.Fatalf("zombie-agent never registered")
	}

	// Simulate residential NAT drop: silently freeze the peer without sending TCP FIN/RST!
	bhSrv.blackholed.Store(true)

	// Watchdog MUST detect 2 consecutive ping timeouts, close the session, and unregister the node!
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("dead-peer watchdog failed to close zombie session promptly")
	}

	if _, ok := srv.ctrl.Get("zombie-agent"); ok {
		t.Fatalf("expected zombie-agent to be unregistered after watchdog close")
	}
}

func TestPersistentCertReloadAcrossServerRestarts(t *testing.T) {
	dataDir := t.TempDir()

	srv1, err := NewServer(Config{
		RelayID:   "relay-persist-1",
		AuthToken: "tok",
		DataDir:   dataDir,
		CertCN:    "relay.mesh.local",
	})
	if err != nil {
		t.Fatalf("NewServer #1: %v", err)
	}
	fp1 := srv1.CertFingerprint()
	if fp1 == "" {
		t.Fatalf("expected non-empty cert fingerprint")
	}

	if _, err := os.Stat(filepath.Join(dataDir, "relay.crt")); err != nil {
		t.Fatalf("expected relay.crt persisted in dataDir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "relay.key")); err != nil {
		t.Fatalf("expected relay.key persisted in dataDir: %v", err)
	}

	srv2, err := NewServer(Config{
		RelayID:   "relay-persist-2",
		AuthToken: "tok",
		DataDir:   dataDir,
		CertCN:    "relay.mesh.local",
	})
	if err != nil {
		t.Fatalf("NewServer #2: %v", err)
	}
	if fp2 := srv2.CertFingerprint(); fp2 != fp1 {
		t.Fatalf("expected identical cert fingerprint across restart: got %s want %s", fp2, fp1)
	}
}

func TestControllerMaxNodesAndReconnectRace(t *testing.T) {
	ctrl := NewController(ControllerOptions{
		RelayID:   "relay-unit",
		AuthToken: "tok",
		MaxNodes:  10,
	})

	// 50 goroutines concurrently attempt to register distinct nodes against MaxNodes=10.
	var wg sync.WaitGroup
	var accepted int64
	var mu sync.Mutex
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			id := fmt.Sprintf("race-node-%02d", idx)
			rec := NewAgentRecord(id, &protocol.HandshakeReq{NodeID: id}, "relay-unit", "127.0.0.1:1000", "1.2.3.4", nil)
			if _, err := ctrl.Register(rec); err == nil {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()

	if accepted != 10 || ctrl.OnlineCount() != 10 {
		t.Fatalf("expected exactly 10 accepted/online nodes, got accepted=%d online=%d", accepted, ctrl.OnlineCount())
	}

	// Reconnecting an existing NodeID must succeed even at capacity and preserve the new connID
	// if the old connID later calls Unregister.
	snap := ctrl.SnapshotNodes()
	targetID := snap[0].ID
	oldRec, ok := ctrl.Get(targetID)
	if !ok {
		t.Fatalf("missing target node %s", targetID)
	}
	oldConnID := oldRec.connID

	newRec := NewAgentRecord(targetID, &protocol.HandshakeReq{NodeID: targetID, NodeName: "Reconnected"}, "relay-unit", "127.0.0.1:2000", "5.6.7.8", nil)
	if _, err := ctrl.Register(newRec); err != nil {
		t.Fatalf("expected reconnect of existing node to succeed at MaxNodes: %v", err)
	}
	if ctrl.OnlineCount() != 10 {
		t.Fatalf("expected online count to remain 10 after reconnect, got %d", ctrl.OnlineCount())
	}

	// Stale Unregister from old session must NOT remove the newer record.
	if removed := ctrl.Unregister(targetID, oldConnID); removed {
		t.Fatalf("stale connID should not evict newer registration")
	}
	cur, ok := ctrl.Get(targetID)
	if !ok || cur.connID != newRec.connID || cur.ExitIP() != "5.6.7.8" {
		t.Fatalf("expected newer registration to remain intact, got ok=%v cur=%+v", ok, cur)
	}

	// Unregister with current connID succeeds once and is idempotent.
	if removed := ctrl.Unregister(targetID, newRec.connID); !removed {
		t.Fatalf("expected current connID Unregister to return true")
	}
	if removed := ctrl.Unregister(targetID, newRec.connID); removed {
		t.Fatalf("expected second Unregister to return false")
	}
	if ctrl.OnlineCount() != 9 {
		t.Fatalf("expected online count 9, got %d", ctrl.OnlineCount())
	}

	// Verify ErrMaxNodesReached sentinel error still works.
	for i := 0; i < 2; i++ {
		id := fmt.Sprintf("extra-%d", i)
		rec := NewAgentRecord(id, &protocol.HandshakeReq{NodeID: id}, "relay-unit", "127.0.0.1:3000", "9.9.9.9", nil)
		_, err := ctrl.Register(rec)
		if i == 0 && err != nil {
			t.Fatalf("expected 10th slot to succeed, got %v", err)
		}
		if i == 1 && !errors.Is(err, ErrMaxNodesReached) {
			t.Fatalf("expected ErrMaxNodesReached on 11th node, got %v", err)
		}
	}
}
