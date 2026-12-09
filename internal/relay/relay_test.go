package relay_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/internal/agent"
	"github.com/relaymesh/relaymesh/internal/relay"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	"github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

func buildV2Handshake(token, role, identity string) protocol.HandshakeReq {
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
		AgentVersion: buildinfo.Version,
	}
	if role == protocol.RoleAgent {
		req.NodeID = identity
	} else {
		req.ClientID = identity
	}
	return req
}

func dialRelayClientWithReq(t *testing.T, addr, pinnedFP string, req protocol.HandshakeReq) (*yamux.Session, *protocol.HandshakeResp, error) {
	t.Helper()
	host, _, _ := net.SplitHostPort(addr)
	tlsCfg := crypto.ClientTLSConfig(host, pinnedFP == "", pinnedFP)

	rawConn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, nil, err
	}
	tlsConn := tls.Client(rawConn, tlsCfg)
	if err := tlsConn.Handshake(); err != nil {
		_ = tlsConn.Close()
		return nil, nil, err
	}

	if err := protocol.WriteJSONFrame(tlsConn, &req); err != nil {
		_ = tlsConn.Close()
		return nil, nil, err
	}

	var resp protocol.HandshakeResp
	if err := protocol.ReadJSONFrame(tlsConn, &resp); err != nil {
		_ = tlsConn.Close()
		return nil, nil, err
	}
	if !resp.OK {
		_ = tlsConn.Close()
		return nil, &resp, fmt.Errorf("handshake rejected: %s", resp.Error)
	}

	ycfg := yamux.DefaultConfig()
	ycfg.LogOutput = io.Discard
	sess, err := yamux.Client(tlsConn, ycfg)
	if err != nil {
		_ = tlsConn.Close()
		return nil, &resp, err
	}
	return sess, &resp, nil
}

func dialRelayClient(t *testing.T, addr, token, pinnedFP string) (*yamux.Session, *protocol.HandshakeResp, error) {
	t.Helper()
	req := buildV2Handshake(token, protocol.RoleClient, "test-client")
	return dialRelayClientWithReq(t, addr, pinnedFP, req)
}

func pinnedHTTPSClient(host, pinnedFP string) *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: crypto.ClientTLSConfig(host, false, pinnedFP),
		},
	}
}

func httpGetViaTunnel(sess *yamux.Session, targetNodeID, targetHost string, targetPort uint16, path string) (*protocol.StreamOpenResp, int, string, error) {
	stream, err := sess.OpenStream()
	if err != nil {
		return nil, 0, "", err
	}
	defer stream.Close()

	req := &protocol.StreamOpenReq{
		Version:      protocol.WireVersion,
		Kind:         protocol.StreamKindTCP,
		TargetNodeID: targetNodeID,
		AddrType:     protocol.AddrTypeIPv4,
		Host:         targetHost,
		Port:         targetPort,
		StreamID:     1,
		TimeoutMs:    5000,
	}
	if err := protocol.WriteStreamOpenReq(stream, req); err != nil {
		return nil, 0, "", err
	}

	openResp, err := protocol.ReadStreamOpenResp(stream)
	if err != nil {
		return nil, 0, "", err
	}
	if openResp.Status != protocol.StatusOK {
		return openResp, 0, "", nil
	}

	httpReq := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s:%d\r\nConnection: close\r\n\r\n", path, targetHost, targetPort)
	if _, err := io.WriteString(stream, httpReq); err != nil {
		return openResp, 0, "", err
	}

	resp, err := http.ReadResponse(bufio.NewReader(stream), nil)
	if err != nil {
		return openResp, 0, "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return openResp, resp.StatusCode, "", err
	}
	return openResp, resp.StatusCode, string(body), nil
}

func waitForCondition(t *testing.T, timeout time.Duration, desc string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestRateCalculatorConcurrent(t *testing.T) {
	base := time.Now()
	rc := relay.NewRateCalculator(base)

	txRate, rxRate := rc.Sample(base.Add(time.Second), 2048, 4096)
	if txRate != 2048 || rxRate != 4096 {
		t.Fatalf("expected rates (2048, 4096), got (%d, %d)", txRate, rxRate)
	}

	txRate2, rxRate2 := rc.Sample(base.Add(2*time.Second), 3048, 4096)
	if txRate2 != 1000 || rxRate2 != 0 {
		t.Fatalf("expected rates (1000, 0), got (%d, %d)", txRate2, rxRate2)
	}

	// Verify race-free concurrent sampling.
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 1; j <= 20; j++ {
				rc.Sample(base.Add(time.Duration(2+j)*time.Second), int64(3048+j*100), int64(4096+j*200))
				_, _ = rc.Current()
			}
		}(i)
	}
	wg.Wait()
}

func TestEndToEndHTTPAndPrivateBlocking(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Local HTTP target to test end-to-end TCP forwarding and anti-SSRF blocking.
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RelayMesh-Test", "ok")
		_, _ = fmt.Fprintf(w, "hello-from-target:%s", r.URL.Path)
	}))
	defer targetSrv.Close()

	parsedURL, err := url.Parse(targetSrv.URL)
	if err != nil {
		t.Fatalf("parse target url: %v", err)
	}
	targetHost, targetPortStr, err := net.SplitHostPort(parsedURL.Host)
	if err != nil {
		t.Fatalf("split target host:port: %v", err)
	}
	targetPortNum, _ := strconv.Atoi(targetPortStr)
	targetPort := uint16(targetPortNum)

	const token = "super-secret-relay-token-v2"
	srv, err := relay.NewServer(relay.Config{
		RelayID:           "relay-e2e",
		TunnelListenAddr:  "127.0.0.1:0",
		ControlListenAddr: "same",
		AuthToken:         token,
		DataDir:           t.TempDir(),
		MetricsInterval:   200 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Stop() }()

	// Agent 1: AllowPrivate=true
	agAllow := agent.New(agent.Config{
		RelayAddr:      srv.TunnelAddr(),
		AuthToken:      token,
		NodeID:         "agent-allow",
		NodeName:       "Allow Node",
		Region:         "us-west",
		Tags:           []string{"lab", "private-ok"},
		AllowPrivate:   true,
		PinnedSHA256:   srv.CertFingerprint(),
		ExitIPOverride: "203.0.113.10",
		DisableIPProbe: true,
	})
	// Agent 2: AllowPrivate=false (anti-SSRF enforced)
	agBlock := agent.New(agent.Config{
		RelayAddr:      srv.TunnelAddr(),
		AuthToken:      token,
		NodeID:         "agent-block",
		NodeName:       "Guarded Node",
		Region:         "eu-central",
		AllowPrivate:   false,
		PinnedSHA256:   srv.CertFingerprint(),
		ExitIPOverride: "203.0.113.20",
		DisableIPProbe: true,
	})

	var agentWg sync.WaitGroup
	agentWg.Add(2)
	go func() {
		defer agentWg.Done()
		_ = agAllow.Run(ctx)
	}()
	go func() {
		defer agentWg.Done()
		_ = agBlock.Run(ctx)
	}()
	defer func() {
		agAllow.Stop()
		agBlock.Stop()
		agentWg.Wait()
	}()

	waitForCondition(t, 5*time.Second, "both agents online", func() bool {
		return agAllow.IsConnected() && agBlock.IsConnected() && len(srv.SnapshotNodes()) == 2
	})

	// Verify bad HMAC auth token is rejected.
	if _, resp, err := dialRelayClient(t, srv.TunnelAddr(), "wrong-token", srv.CertFingerprint()); err == nil || resp == nil || resp.OK {
		t.Fatalf("expected wrong token to be rejected, got resp=%+v err=%v", resp, err)
	}

	// Connect real TLS 1.3 + Yamux client with Protocol v2 HMAC and test replay rejection.
	signedReq := buildV2Handshake(token, protocol.RoleClient, "e2e-client")
	clientSess, hsResp, err := dialRelayClientWithReq(t, srv.TunnelAddr(), srv.CertFingerprint(), signedReq)
	if err != nil {
		t.Fatalf("dialRelayClient: %v", err)
	}
	defer clientSess.Close()
	if hsResp.RelayID != "relay-e2e" || hsResp.CertFingerprint != srv.CertFingerprint() {
		t.Fatalf("unexpected handshake resp: %+v", hsResp)
	}

	// Replaying the exact same valid HandshakeReq MUST be rejected by ReplayGuard.
	if _, repResp, repErr := dialRelayClientWithReq(t, srv.TunnelAddr(), srv.CertFingerprint(), signedReq); repErr == nil || (repResp != nil && repResp.OK) {
		t.Fatalf("expected replayed handshake to be rejected, got resp=%+v err=%v", repResp, repErr)
	}

	// 1. StreamKindPing through Relay -> Agent.
	pingStream, err := clientSess.OpenStream()
	if err != nil {
		t.Fatalf("open ping stream: %v", err)
	}
	if err := protocol.WriteStreamOpenReq(pingStream, &protocol.StreamOpenReq{
		Version:      protocol.WireVersion,
		Kind:         protocol.StreamKindPing,
		TargetNodeID: "agent-allow",
		TimeoutMs:    3000,
	}); err != nil {
		t.Fatalf("write ping req: %v", err)
	}
	pingResp, err := protocol.ReadStreamOpenResp(pingStream)
	_ = pingStream.Close()
	if err != nil {
		t.Fatalf("read ping resp: %v", err)
	}
	if pingResp.Status != protocol.StatusOK {
		t.Fatalf("expected ping StatusOK, got %d (%s)", pingResp.Status, pingResp.ErrMsg)
	}

	// 2. End-to-end HTTP GET through Relay -> Agent (AllowPrivate=true) -> httptest.Server.
	openResp, statusCode, body, err := httpGetViaTunnel(clientSess, "agent-allow", targetHost, targetPort, "/api/v1/echo")
	if err != nil {
		t.Fatalf("httpGetViaTunnel failed: %v", err)
	}
	if openResp.Status != protocol.StatusOK {
		t.Fatalf("expected StatusOK, got %d (%s)", openResp.Status, openResp.ErrMsg)
	}
	if statusCode != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d", statusCode)
	}
	if body != "hello-from-target:/api/v1/echo" {
		t.Fatalf("unexpected HTTP body: %q", body)
	}

	// Verify relay counters and AgentVersion updated and activeStreams drained back to 0.
	waitForCondition(t, 3*time.Second, "agent-allow metrics updated", func() bool {
		for _, n := range srv.SnapshotNodes() {
			if n.ID == "agent-allow" {
				return n.TotalStreams >= 1 && n.TxBytes > 0 && n.RxBytes > 0 && n.ActiveStreams == 0 && n.AgentVersion == buildinfo.Version
			}
		}
		return false
	})

	// 3. Verify private IP target is BLOCKED when AllowPrivate=false.
	blockedResp, _, _, err := httpGetViaTunnel(clientSess, "agent-block", targetHost, targetPort, "/secret")
	if err != nil {
		t.Fatalf("blocked stream protocol error: %v", err)
	}
	if blockedResp.Status != protocol.StatusErrPrivateBlocked {
		t.Fatalf("expected StatusErrPrivateBlocked (%d), got %d (%s)",
			protocol.StatusErrPrivateBlocked, blockedResp.Status, blockedResp.ErrMsg)
	}

	// 4. Verify offline/missing node returns StatusErrNodeOffline.
	offlineResp, _, _, err := httpGetViaTunnel(clientSess, "does-not-exist", targetHost, targetPort, "/")
	if err != nil {
		t.Fatalf("offline stream protocol error: %v", err)
	}
	if offlineResp.Status != protocol.StatusErrNodeOffline {
		t.Fatalf("expected StatusErrNodeOffline (%d), got %d", protocol.StatusErrNodeOffline, offlineResp.Status)
	}
}

func TestControlPlaneWebSocketAndHTTP(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const token = "ctrl-plane-token-v2"
	srv, err := relay.NewServer(relay.Config{
		RelayID:           "relay-ctrl",
		TunnelListenAddr:  "127.0.0.1:0",
		ControlListenAddr: "same",
		AuthToken:         token,
		MetricsInterval:   150 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Stop() }()

	if srv.TunnelAddr() != srv.ControlAddr() {
		t.Fatalf("expected single-port TunnelAddr == ControlAddr, got %s vs %s", srv.TunnelAddr(), srv.ControlAddr())
	}

	// 0. Plain unencrypted HTTP must be rejected by default (AllowPlainHTTP=false).
	plainClient := &http.Client{Timeout: 2 * time.Second}
	if resp, err := plainClient.Get("http://" + srv.ControlAddr() + "/healthz"); err == nil {
		_ = resp.Body.Close()
		t.Fatalf("expected plain HTTP to be rejected on TLS single-port mode")
	}

	host, _, _ := net.SplitHostPort(srv.ControlAddr())
	httpsClient := pinnedHTTPSClient(host, srv.CertFingerprint())
	baseHTTPS := "https://" + srv.ControlAddr()

	// 1. Anonymous HTTPS /healthz returns minimal liveness only (zero recon metadata);
	// authenticated /healthz returns full diagnostics.
	resp, err := httpsClient.Get(baseHTTPS + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	var health map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&health)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || health["status"] != "ok" || health["relayId"] != nil {
		t.Fatalf("unexpected anonymous /healthz response: status=%d body=%+v", resp.StatusCode, health)
	}

	hReq, _ := http.NewRequest(http.MethodGet, baseHTTPS+"/healthz", nil)
	crypto.SignControlHTTPHeaders(token, http.MethodGet, "/healthz", hReq.Header)
	hResp, err := httpsClient.Do(hReq)
	if err != nil {
		t.Fatalf("GET authenticated /healthz: %v", err)
	}
	var authHealth map[string]any
	_ = json.NewDecoder(hResp.Body).Decode(&authHealth)
	_ = hResp.Body.Close()
	if hResp.StatusCode != http.StatusOK || authHealth["relayId"] != "relay-ctrl" {
		t.Fatalf("unexpected authenticated /healthz response: status=%d body=%+v", hResp.StatusCode, authHealth)
	}

	// 2. HTTPS /api/nodes rejects missing token & query-string token, accepts HMAC/Bearer headers.
	unauthResp, err := httpsClient.Get(baseHTTPS + "/api/nodes")
	if err != nil {
		t.Fatalf("GET /api/nodes unauth: %v", err)
	}
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauth /api/nodes, got %d", unauthResp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, baseHTTPS+"/api/nodes", nil)
	crypto.SignControlHTTPHeaders(token, http.MethodGet, "/api/nodes", req.Header)
	authResp, err := httpsClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/nodes signed: %v", err)
	}
	var apiSnap protocol.ControlMessage
	_ = json.NewDecoder(authResp.Body).Decode(&apiSnap)
	_ = authResp.Body.Close()
	if authResp.StatusCode != http.StatusOK || apiSnap.Type != protocol.CtrlMsgSnapshot {
		t.Fatalf("unexpected /api/nodes response: status=%d msg=%+v", authResp.StatusCode, apiSnap)
	}

	// 3. Connect TLS 1.3 WSS control client using anti-replay HMAC headers on the SAME port!
	wsDialer := websocket.Dialer{
		HandshakeTimeout: 5 * time.Second,
		TLSClientConfig:  crypto.ClientTLSConfig(host, false, srv.CertFingerprint()),
	}
	wsURL := "wss://" + srv.ControlAddr() + "/ws/control"
	wsHeaders := http.Header{}
	crypto.SignControlHTTPHeaders(token, http.MethodGet, "/ws/control", wsHeaders)
	wsConn, _, err := wsDialer.Dial(wsURL, wsHeaders)
	if err != nil {
		t.Fatalf("dial wss control: %v", err)
	}
	defer wsConn.Close()

	readMsg := func(timeout time.Duration) protocol.ControlMessage {
		t.Helper()
		_ = wsConn.SetReadDeadline(time.Now().Add(timeout))
		var m protocol.ControlMessage
		if err := wsConn.ReadJSON(&m); err != nil {
			t.Fatalf("ws ReadJSON: %v", err)
		}
		return m
	}

	// Frame #1 MUST be CtrlMsgSnapshot.
	first := readMsg(3 * time.Second)
	if first.Type != protocol.CtrlMsgSnapshot {
		t.Fatalf("expected first WS frame %q, got %q", protocol.CtrlMsgSnapshot, first.Type)
	}

	// Start an agent on the EXACT SAME port and expect CtrlMsgNodeUpsert.
	ag := agent.New(agent.Config{
		RelayAddr:      srv.TunnelAddr(),
		AuthToken:      token,
		NodeID:         "ws-agent-1",
		NodeName:       "WS Agent",
		Region:         "jp-tokyo",
		PinnedSHA256:   srv.CertFingerprint(),
		ExitIPOverride: "198.51.100.42",
		DisableIPProbe: true,
	})
	agCtx, agCancel := context.WithCancel(ctx)
	var agWg sync.WaitGroup
	agWg.Add(1)
	go func() {
		defer agWg.Done()
		_ = ag.Run(agCtx)
	}()
	defer func() {
		agCancel()
		ag.Stop()
		agWg.Wait()
	}()

	gotUpsert := false
	gotMetrics := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && (!gotUpsert || !gotMetrics) {
		m := readMsg(3 * time.Second)
		switch m.Type {
		case protocol.CtrlMsgNodeUpsert:
			if m.Node != nil && m.Node.ID == "ws-agent-1" && m.Node.ExitIP == "198.51.100.42" && m.Node.AgentVersion == buildinfo.Version {
				gotUpsert = true
			}
		case protocol.CtrlMsgMetricsBatch:
			for _, d := range m.Metrics {
				if d.ID == "ws-agent-1" {
					gotMetrics = true
				}
			}
		}
	}
	if !gotUpsert || !gotMetrics {
		t.Fatalf("expected upsert=%v and metrics=%v", gotUpsert, gotMetrics)
	}

	// Test ping command -> CtrlMsgPong.
	if err := wsConn.WriteJSON(protocol.ControlMessage{Type: protocol.CtrlMsgPing}); err != nil {
		t.Fatalf("write ping: %v", err)
	}
	gotPong := false
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !gotPong {
		m := readMsg(2 * time.Second)
		if m.Type == protocol.CtrlMsgPong {
			gotPong = true
		}
	}
	if !gotPong {
		t.Fatalf("did not receive pong over WSS control")
	}

	// Test probe_node command -> CtrlMsgCommandAck with rttMs.
	if err := wsConn.WriteJSON(protocol.ControlMessage{
		Type:    protocol.CtrlMsgCommand,
		Command: "probe_node",
		NodeID:  "ws-agent-1",
	}); err != nil {
		t.Fatalf("write probe_node: %v", err)
	}
	gotProbeAck := false
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && !gotProbeAck {
		m := readMsg(3 * time.Second)
		if m.Type == protocol.CtrlMsgCommandAck && m.Command == "probe_node" && m.NodeID == "ws-agent-1" {
			if m.Error != "" {
				t.Fatalf("probe_node returned error: %s", m.Error)
			}
			if _, ok := m.Payload["rttMs"]; !ok {
				t.Fatalf("probe_node missing rttMs payload: %+v", m.Payload)
			}
			gotProbeAck = true
		}
	}
	if !gotProbeAck {
		t.Fatalf("did not receive probe_node ack")
	}

	// Send disconnect_node while agent is actively connected; verify clean ack and CtrlMsgNodeRemove.
	if err := wsConn.WriteJSON(protocol.ControlMessage{
		Type:    protocol.CtrlMsgCommand,
		Command: "disconnect_node",
		NodeID:  "ws-agent-1",
	}); err != nil {
		t.Fatalf("write disconnect_node: %v", err)
	}
	gotRemove := false
	gotDiscAck := false
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && (!gotRemove || !gotDiscAck) {
		m := readMsg(3 * time.Second)
		if m.Type == protocol.CtrlMsgNodeRemove && m.NodeID == "ws-agent-1" {
			gotRemove = true
		}
		if m.Type == protocol.CtrlMsgCommandAck && m.Command == "disconnect_node" && m.NodeID == "ws-agent-1" {
			if m.Error != "" {
				t.Fatalf("disconnect_node returned error: %s", m.Error)
			}
			gotDiscAck = true
		}
	}
	agCancel()
	if !gotRemove || !gotDiscAck {
		t.Fatalf("expected disconnect ack=%v and node_remove=%v", gotDiscAck, gotRemove)
	}
}

func TestFiftyConcurrentAgentsRegisterAndStream(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const numAgents = 50
	const token = "scale-50-token-v2"

	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("node")
		_, _ = fmt.Fprintf(w, "echo:%s:%s", id, strings.Repeat("X", 2048))
	}))
	defer targetSrv.Close()

	parsedURL, _ := url.Parse(targetSrv.URL)
	targetHost, targetPortStr, _ := net.SplitHostPort(parsedURL.Host)
	targetPortNum, _ := strconv.Atoi(targetPortStr)
	targetPort := uint16(targetPortNum)

	srv, err := relay.NewServer(relay.Config{
		RelayID:           "relay-scale-50",
		TunnelListenAddr:  "127.0.0.1:0",
		ControlListenAddr: "same",
		AuthToken:         token,
		MetricsInterval:   200 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Stop() }()

	agents := make([]*agent.Agent, numAgents)
	var agentWg sync.WaitGroup
	for i := 0; i < numAgents; i++ {
		nodeID := fmt.Sprintf("agent-%03d", i)
		ag := agent.New(agent.Config{
			RelayAddr:      srv.TunnelAddr(),
			AuthToken:      token,
			NodeID:         nodeID,
			NodeName:       "Exit " + nodeID,
			Region:         fmt.Sprintf("region-%d", i%5),
			AllowPrivate:   true,
			PinnedSHA256:   srv.CertFingerprint(),
			ExitIPOverride: fmt.Sprintf("198.51.100.%d", (i%200)+1),
			DisableIPProbe: true,
		})
		agents[i] = ag
		agentWg.Add(1)
		go func(a *agent.Agent) {
			defer agentWg.Done()
			_ = a.Run(ctx)
		}(ag)
	}
	defer func() {
		for _, a := range agents {
			a.Stop()
		}
		agentWg.Wait()
	}()

	waitForCondition(t, 10*time.Second, "all 50 agents registered", func() bool {
		return len(srv.SnapshotNodes()) == numAgents
	})

	clientSess, _, err := dialRelayClient(t, srv.TunnelAddr(), token, srv.CertFingerprint())
	if err != nil {
		t.Fatalf("dialRelayClient: %v", err)
	}
	defer clientSess.Close()

	// Concurrently stream HTTP GET through all 50 agents (2 streams each = 100 concurrent streams).
	var streamWg sync.WaitGroup
	errCh := make(chan error, numAgents*2)

	for i := 0; i < numAgents; i++ {
		nodeID := fmt.Sprintf("agent-%03d", i)
		for sIdx := 0; sIdx < 2; sIdx++ {
			streamWg.Add(1)
			go func(nid string, streamNum int) {
				defer streamWg.Done()
				openResp, statusCode, body, err := httpGetViaTunnel(
					clientSess, nid, targetHost, targetPort, fmt.Sprintf("/test?node=%s-%d", nid, streamNum),
				)
				if err != nil {
					errCh <- fmt.Errorf("%s stream %d: %w", nid, streamNum, err)
					return
				}
				if openResp.Status != protocol.StatusOK {
					errCh <- fmt.Errorf("%s stream %d: open status=%d (%s)", nid, streamNum, openResp.Status, openResp.ErrMsg)
					return
				}
				if statusCode != http.StatusOK {
					errCh <- fmt.Errorf("%s stream %d: http status=%d", nid, streamNum, statusCode)
					return
				}
				expectedPrefix := fmt.Sprintf("echo:%s-%d:", nid, streamNum)
				if !strings.HasPrefix(body, expectedPrefix) || len(body) != len(expectedPrefix)+2048 {
					errCh <- fmt.Errorf("%s stream %d: unexpected body len=%d", nid, streamNum, len(body))
					return
				}
			}(nodeID, sIdx)
		}
	}

	streamWg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}

	waitForCondition(t, 5*time.Second, "all 50 agents counters updated & drained", func() bool {
		nodes := srv.SnapshotNodes()
		if len(nodes) != numAgents {
			return false
		}
		for _, n := range nodes {
			if n.TotalStreams < 2 || n.TxBytes == 0 || n.RxBytes == 0 || n.ActiveStreams != 0 {
				return false
			}
		}
		return true
	})
}

func TestMaxNodesEnforcement(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const token = "max-nodes-token-v2"
	srv, err := relay.NewServer(relay.Config{
		RelayID:           "relay-cap",
		TunnelListenAddr:  "127.0.0.1:0",
		ControlListenAddr: "same",
		AuthToken:         token,
		MaxNodes:          2,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Stop() }()

	ag1 := agent.New(agent.Config{
		RelayAddr:      srv.TunnelAddr(),
		AuthToken:      token,
		NodeID:         "cap-1",
		PinnedSHA256:   srv.CertFingerprint(),
		DisableIPProbe: true,
	})
	ag2 := agent.New(agent.Config{
		RelayAddr:      srv.TunnelAddr(),
		AuthToken:      token,
		NodeID:         "cap-2",
		PinnedSHA256:   srv.CertFingerprint(),
		DisableIPProbe: true,
	})

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _ = ag1.Run(ctx) }()
	go func() { defer wg.Done(); _ = ag2.Run(ctx) }()
	defer func() {
		ag1.Stop()
		ag2.Stop()
		wg.Wait()
	}()

	waitForCondition(t, 5*time.Second, "2 agents connected", func() bool {
		return len(srv.SnapshotNodes()) == 2
	})

	// Attempting to connect a 3rd distinct agent with valid HMAC proof should be rejected by MaxNodes=2.
	host, _, _ := net.SplitHostPort(srv.TunnelAddr())
	rawConn, err := net.DialTimeout("tcp", srv.TunnelAddr(), 3*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	tlsConn := tls.Client(rawConn, crypto.ClientTLSConfig(host, false, srv.CertFingerprint()))
	defer tlsConn.Close()
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("tls handshake: %v", err)
	}
	req3 := buildV2Handshake(token, protocol.RoleAgent, "cap-3")
	_ = protocol.WriteJSONFrame(tlsConn, &req3)
	var resp protocol.HandshakeResp
	if err := protocol.ReadJSONFrame(tlsConn, &resp); err != nil {
		t.Fatalf("read resp: %v", err)
	}
	if resp.OK {
		t.Fatalf("expected 3rd agent to be rejected by MaxNodes=2")
	}

	if err := srv.DisconnectNode("cap-1"); err != nil {
		t.Fatalf("DisconnectNode(cap-1): %v", err)
	}
	if err := srv.DisconnectNode("non-existent"); err == nil {
		t.Fatalf("expected error disconnecting unknown node")
	}
}

func TestSinglePortAllowPlainHTTPAndPersistentCert(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dataDir := t.TempDir()
	srv1, err := relay.NewServer(relay.Config{
		RelayID:           "relay-plain-1",
		TunnelListenAddr:  "127.0.0.1:0",
		ControlListenAddr: "same",
		AuthToken:         "tok",
		DataDir:           dataDir,
		CertCN:            "127.0.0.1",
		AllowPlainHTTP:    true,
	})
	if err != nil {
		t.Fatalf("NewServer #1: %v", err)
	}
	if err := srv1.Start(ctx); err != nil {
		t.Fatalf("Start #1: %v", err)
	}

	// Both plain HTTP and pinned HTTPS work on the same port when AllowPlainHTTP=true.
	plainResp, err := http.Get("http://" + srv1.ControlAddr() + "/healthz")
	if err != nil {
		t.Fatalf("plain HTTP /healthz: %v", err)
	}
	_ = plainResp.Body.Close()
	if plainResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on plain HTTP, got %d", plainResp.StatusCode)
	}

	httpsClient := pinnedHTTPSClient("127.0.0.1", srv1.CertFingerprint())
	tlsResp, err := httpsClient.Get("https://" + srv1.ControlAddr() + "/healthz")
	if err != nil {
		t.Fatalf("HTTPS /healthz: %v", err)
	}
	_ = tlsResp.Body.Close()
	if tlsResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on HTTPS, got %d", tlsResp.StatusCode)
	}

	fp1 := srv1.CertFingerprint()
	_ = srv1.Stop()

	// Restarting with the same DataDir preserves the exact SHA-256 fingerprint.
	srv2, err := relay.NewServer(relay.Config{
		RelayID:           "relay-plain-2",
		TunnelListenAddr:  "127.0.0.1:0",
		ControlListenAddr: "same",
		AuthToken:         "tok",
		DataDir:           dataDir,
		CertCN:            "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("NewServer #2: %v", err)
	}
	if srv2.CertFingerprint() != fp1 {
		t.Fatalf("expected persistent fingerprint %s across restart, got %s", fp1, srv2.CertFingerprint())
	}
}
