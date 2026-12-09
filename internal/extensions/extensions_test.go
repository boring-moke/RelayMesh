package extensions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/relaymesh/relaymesh/internal/appruntime"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

type mockBackend struct {
	mu        sync.Mutex
	stats     protocol.ClusterStats
	nodes     map[string]protocol.NodeInfo
	logs      []protocol.StreamLogEntry
	apps      map[string]appruntime.AppTemplate
	instances map[string]appruntime.AppInstance
}

func newMockBackend() *mockBackend {
	return &mockBackend{
		stats: protocol.ClusterStats{
			TotalNodes:       2,
			OnlineNodes:      1,
			OfflineNodes:     1,
			RelayConnected:   true,
			UnifiedProxyPort: 18080,
		},
		nodes: map[string]protocol.NodeInfo{
			"node-tokyo": {
				ID:        "node-tokyo",
				Name:      "Tokyo-01",
				Alias:     "JP Primary",
				Group:     "asia",
				Tags:      []string{"prod", "fast"},
				Status:    protocol.NodeStatusOnline,
				ExitIP:    "203.0.113.10",
				Country:   "JP",
				City:      "Tokyo",
				LocalPort: 21001,
				RTTMs:     32,
			},
			"node-ny": {
				ID:      "node-ny",
				Name:    "NewYork-01",
				Group:   "us",
				Tags:    []string{"staging"},
				Status:  protocol.NodeStatusOffline,
				ExitIP:  "198.51.100.77",
				Country: "US",
				City:    "New York",
			},
		},
		logs: []protocol.StreamLogEntry{
			{StreamID: 1, NodeID: "node-tokyo", TargetHost: "ipinfo.io", TargetPort: 443, Protocol: "SOCKS5h", Status: "closed"},
			{StreamID: 2, NodeID: "node-ny", TargetHost: "example.com", TargetPort: 443, Protocol: "HTTP-CONNECT", Status: "closed"},
		},
		apps: map[string]appruntime.AppTemplate{
			"builtin-browser": {ID: "builtin-browser", Name: "隔离浏览器组件", Category: appruntime.CategoryBrowser, Builtin: true, AdapterMode: appruntime.AdapterModeBrowser},
		},
		instances: make(map[string]appruntime.AppInstance),
	}
}

func (m *mockBackend) GetStats() protocol.ClusterStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stats
}

func (m *mockBackend) ListNodes() []protocol.NodeInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]protocol.NodeInfo, 0, len(m.nodes))
	for _, n := range m.nodes {
		out = append(out, n)
	}
	return out
}

func (m *mockBackend) GetNode(nodeID string) (protocol.NodeInfo, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.nodes[nodeID]
	return n, ok
}

func (m *mockBackend) UpdateNode(nodeID string, update protocol.ChannelConfigUpdate) (protocol.NodeInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.nodes[nodeID]
	if !ok {
		return protocol.NodeInfo{}, fmt.Errorf("node %s not found", nodeID)
	}
	if update.Alias != nil {
		n.Alias = *update.Alias
	}
	if update.Group != nil {
		n.Group = *update.Group
	}
	if update.Notes != nil {
		n.Notes = *update.Notes
	}
	if update.KillSwitch != nil {
		n.KillSwitch = *update.KillSwitch
	}
	m.nodes[nodeID] = n
	return n, nil
}

func (m *mockBackend) AllocateNodePort(nodeID string, preferredPort int) (PortAllocResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.nodes[nodeID]
	if !ok {
		return PortAllocResult{}, fmt.Errorf("node %s not found", nodeID)
	}
	port := preferredPort
	if port <= 0 {
		port = 21088
	}
	n.LocalPort = port
	m.nodes[nodeID] = n
	return PortAllocResult{
		NodeID:          nodeID,
		LocalPort:       port,
		ProxyURL:        fmt.Sprintf("socks5://127.0.0.1:%d", port),
		SocksProxyURL:   fmt.Sprintf("socks5h://127.0.0.1:%d", port),
		HTTPProxyURL:    fmt.Sprintf("http://127.0.0.1:%d", port),
		UnifiedProxyURL: fmt.Sprintf("http://%s:x@127.0.0.1:%d", nodeID, m.stats.UnifiedProxyPort),
	}, nil
}

func (m *mockBackend) ReleaseNodePort(nodeID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.nodes[nodeID]
	if !ok {
		return fmt.Errorf("node %s not found", nodeID)
	}
	n.LocalPort = 0
	m.nodes[nodeID] = n
	return nil
}

func (m *mockBackend) ProbeNode(_ context.Context, nodeID string) (ProbeResult, error) {
	return ProbeResult{NodeID: nodeID, Reachable: true, RTTMs: 28}, nil
}

func (m *mockBackend) TestNodeChannel(_ context.Context, nodeID string, targetURL string) (ChannelTestResult, error) {
	if targetURL == "" {
		targetURL = "https://ipinfo.io/json"
	}
	return ChannelTestResult{NodeID: nodeID, OK: true, ExitIP: "203.0.113.10", StatusCode: 200, LatencyMs: 95, TargetURL: targetURL}, nil
}

func (m *mockBackend) GetNodeLogs(nodeID string, limit int) []protocol.StreamLogEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []protocol.StreamLogEntry
	for _, l := range m.logs {
		if l.NodeID == nodeID {
			out = append(out, l)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func (m *mockBackend) GetLogs(limit int) []protocol.StreamLogEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := append([]protocol.StreamLogEntry(nil), m.logs...)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func (m *mockBackend) ListApps() []appruntime.AppTemplate {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]appruntime.AppTemplate, 0, len(m.apps))
	for _, a := range m.apps {
		out = append(out, a)
	}
	return out
}

func (m *mockBackend) SaveApp(app appruntime.AppTemplate) (appruntime.AppTemplate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if app.ID == "" {
		app.ID = "custom-saved"
	}
	m.apps[app.ID] = app
	return app, nil
}

func (m *mockBackend) DeleteApp(appID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	app, ok := m.apps[appID]
	if !ok {
		return appruntime.ErrAppNotFound
	}
	if app.Builtin {
		return appruntime.ErrCannotDeleteBuiltin
	}
	delete(m.apps, appID)
	return nil
}

func (m *mockBackend) ListInstances() []appruntime.AppInstance {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]appruntime.AppInstance, 0, len(m.instances))
	for _, inst := range m.instances {
		out = append(out, inst)
	}
	return out
}

func (m *mockBackend) LaunchInstance(req LaunchInstanceRequest) (appruntime.AppInstance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inst := appruntime.AppInstance{
		InstanceID: "inst-test-1",
		AppID:      req.AppID,
		NodeID:     req.NodeID,
		Status:     appruntime.StatusRunning,
		PID:        4242,
		StartedAt:  time.Now().UnixMilli(),
	}
	m.instances[inst.InstanceID] = inst
	return inst, nil
}

func (m *mockBackend) StopInstance(instanceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[instanceID]
	if !ok {
		return appruntime.ErrInstanceNotFound
	}
	inst.Status = appruntime.StatusStopped
	m.instances[instanceID] = inst
	return nil
}

func doAPIReq(t *testing.T, handler http.Handler, method, path, apiKey string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		bodyReader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAPIServerAuthCORSAndKeyRotation(t *testing.T) {
	dir := t.TempDir()
	srv, err := NewAPIServer(dir, newMockBackend(), nil, nil, nil)
	if err != nil {
		t.Fatalf("NewAPIServer failed: %v", err)
	}
	defer srv.Stop(context.Background())

	// Health requires no auth.
	rec := doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/health", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on health, got %d: %s", rec.Code, rec.Body.String())
	}

	// OpenAPI YAML served without auth and matches embedded spec.
	rec = doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/openapi.yaml", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "openapi: 3.1.0") {
		t.Fatalf("expected OpenAPI 3.1 spec, got %d", rec.Code)
	}

	// Hardened CORS: allowed local/Wails origins succeed and reflect exact origin (never "*").
	allowedOrigins := []string{
		"http://127.0.0.1:5173",
		"http://localhost:34115",
		"http://wails.localhost",
		"wails://wails.localhost",
		"null",
	}
	for _, orig := range allowedOrigins {
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/nodes", nil)
		req.Header.Set("Origin", orig)
		r := httptest.NewRecorder()
		srv.Handler().ServeHTTP(r, req)
		if r.Code != http.StatusNoContent || r.Header().Get("Access-Control-Allow-Origin") != orig {
			t.Fatalf("allowed origin %q: got status=%d acao=%q", orig, r.Code, r.Header().Get("Access-Control-Allow-Origin"))
		}
	}

	// Empty origin (native/SDK client) preflight succeeds without wildcard CORS header.
	rec = doAPIReq(t, srv.Handler(), http.MethodOptions, "/api/v1/nodes", "", nil)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("expected 204 without wildcard ACAO for empty origin, got %d acao=%q", rec.Code, rec.Header().Get("Access-Control-Allow-Origin"))
	}

	// Malicious third-party origins MUST be blocked with 403 on both preflight and API requests!
	blockedOrigins := []string{
		"https://evil.com",
		"http://localhost.evil.com",
		"http://127.0.0.1.attacker.io",
		"http://127.0.0.1@evil.com",
		"javascript:alert(1)",
	}
	for _, orig := range blockedOrigins {
		for _, method := range []string{http.MethodOptions, http.MethodGet} {
			req := httptest.NewRequest(method, "/api/v1/nodes", nil)
			req.Header.Set("Origin", orig)
			req.Header.Set("Authorization", "Bearer "+srv.APIKey())
			r := httptest.NewRecorder()
			srv.Handler().ServeHTTP(r, req)
			if r.Code != http.StatusForbidden {
				t.Fatalf("blocked origin %q (%s): expected 403, got %d", orig, method, r.Code)
			}
			if acao := r.Header().Get("Access-Control-Allow-Origin"); acao != "" {
				t.Fatalf("blocked origin %q leaked ACAO header %q", orig, acao)
			}
		}
	}

	// Protected endpoint rejects missing/wrong API key.
	rec = doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/nodes", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without key, got %d", rec.Code)
	}
	rec = doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/nodes", "wrong-key", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong key, got %d", rec.Code)
	}

	// Valid key succeeds.
	oldKey := srv.APIKey()
	rec = doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/nodes", oldKey, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid key, got %d", rec.Code)
	}

	// RotateAPIKey invalidates old key, accepts new key, and persists to api_key.txt.
	newKey, err := srv.RotateAPIKey()
	if err != nil {
		t.Fatalf("RotateAPIKey failed: %v", err)
	}
	if newKey == oldKey {
		t.Fatalf("expected rotated API key to differ from old key")
	}

	persisted, err := os.ReadFile(filepath.Join(dir, "api_key.txt"))
	if err != nil || strings.TrimSpace(string(persisted)) != newKey {
		t.Fatalf("expected rotated key persisted to api_key.txt, got %q (err=%v)", string(persisted), err)
	}

	if rec := doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/stats", oldKey, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old key rejected after rotation, got %d", rec.Code)
	}
	if rec := doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/stats", newKey, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected new key accepted after rotation, got %d", rec.Code)
	}
}

func TestAPIServerEndpointsAndManifestCRUD(t *testing.T) {
	dir := t.TempDir()
	backend := newMockBackend()
	srv, err := NewAPIServer(dir, backend, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewAPIServer failed: %v", err)
	}
	defer srv.Stop(context.Background())

	key := srv.APIKey()

	// Filter nodes by status=online.
	rec := doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/nodes?status=online&tag=prod", key, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /nodes failed: %d %s", rec.Code, rec.Body.String())
	}
	var nodeList struct {
		Nodes []protocol.NodeInfo `json:"nodes"`
		Total int                 `json:"total"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &nodeList)
	if nodeList.Total != 1 || nodeList.Nodes[0].ID != "node-tokyo" {
		t.Fatalf("unexpected filtered nodes: %+v", nodeList)
	}

	// PATCH node config.
	rec = doAPIReq(t, srv.Handler(), http.MethodPatch, "/api/v1/nodes/node-tokyo", key, map[string]any{
		"alias":      "Tokyo Updated",
		"killSwitch": true,
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Tokyo Updated") {
		t.Fatalf("PATCH /nodes/node-tokyo failed: %d %s", rec.Code, rec.Body.String())
	}

	// Allocate & release port + verify channel.port_allocated event published.
	rec = doAPIReq(t, srv.Handler(), http.MethodPost, "/api/v1/nodes/node-tokyo/port", key, map[string]any{
		"preferredPort": 21234,
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "21234") {
		t.Fatalf("POST /port failed: %d %s", rec.Code, rec.Body.String())
	}
	recent := srv.EventBus().Recent(10, EventChannelPortAllocated)
	if len(recent) != 1 || recent[0].NodeID != "node-tokyo" {
		t.Fatalf("expected channel.port_allocated event, got %+v", recent)
	}

	rec = doAPIReq(t, srv.Handler(), http.MethodDelete, "/api/v1/nodes/node-tokyo/port", key, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /port failed: %d", rec.Code)
	}

	// Probe & Test & Logs.
	if rec := doAPIReq(t, srv.Handler(), http.MethodPost, "/api/v1/nodes/node-tokyo/probe", key, nil); rec.Code != http.StatusOK {
		t.Fatalf("POST /probe failed: %d", rec.Code)
	}
	if rec := doAPIReq(t, srv.Handler(), http.MethodPost, "/api/v1/nodes/node-tokyo/test", key, map[string]any{"targetUrl": "https://example.com"}); rec.Code != http.StatusOK {
		t.Fatalf("POST /test failed: %d", rec.Code)
	}
	if rec := doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/nodes/node-tokyo/logs?limit=5", key, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /nodes/node-tokyo/logs failed: %d", rec.Code)
	}
	if rec := doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/logs?limit=5", key, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /logs failed: %d", rec.Code)
	}

	// Apps CRUD + built-in protection (403).
	if rec := doAPIReq(t, srv.Handler(), http.MethodDelete, "/api/v1/apps/builtin-browser", key, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 deleting builtin app, got %d", rec.Code)
	}
	if rec := doAPIReq(t, srv.Handler(), http.MethodPost, "/api/v1/apps", key, map[string]any{
		"id":         "custom-tool",
		"name":       "Custom Tool",
		"executable": "curl",
	}); rec.Code != http.StatusOK {
		t.Fatalf("POST /apps failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doAPIReq(t, srv.Handler(), http.MethodDelete, "/api/v1/apps/custom-tool", key, nil); rec.Code != http.StatusOK {
		t.Fatalf("DELETE /apps/custom-tool failed: %d", rec.Code)
	}

	// Instances launch, list, stop.
	rec = doAPIReq(t, srv.Handler(), http.MethodPost, "/api/v1/instances/launch", key, map[string]any{
		"appId":  "builtin-browser",
		"nodeId": "node-tokyo",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /instances/launch expected 201, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/instances?nodeId=node-tokyo", key, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "inst-test-1") {
		t.Fatalf("GET /instances failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doAPIReq(t, srv.Handler(), http.MethodDelete, "/api/v1/instances/inst-test-1", key, nil); rec.Code != http.StatusOK {
		t.Fatalf("DELETE /instances/inst-test-1 failed: %d", rec.Code)
	}

	// Extensions CRUD + verify clean empty default (zero fake starter manifests).
	rec = doAPIReq(t, srv.Handler(), http.MethodGet, "/api/v1/extensions", key, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /extensions failed: %d %s", rec.Code, rec.Body.String())
	}
	var emptyExtList struct {
		Extensions []ExtensionManifest `json:"extensions"`
		Total      int                 `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &emptyExtList); err != nil {
		t.Fatalf("unmarshal GET /extensions: %v", err)
	}
	if emptyExtList.Total != 0 || len(emptyExtList.Extensions) != 0 {
		t.Fatalf("expected 0 default extensions (no fake starter manifests), got %d: %+v", emptyExtList.Total, emptyExtList.Extensions)
	}

	rec = doAPIReq(t, srv.Handler(), http.MethodPost, "/api/v1/extensions", key, ExtensionManifest{
		ID:      "my-ext",
		Name:    "My Custom Module",
		Version: "1.2.0",
		Enabled: false,
		Events:  []string{EventNodeOnline},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /extensions failed: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "extensions", "my-ext.json")); err != nil {
		t.Fatalf("expected persisted manifest file: %v", err)
	}

	rec = doAPIReq(t, srv.Handler(), http.MethodPatch, "/api/v1/extensions/my-ext", key, map[string]any{
		"enabled": true,
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":true`) {
		t.Fatalf("PATCH /extensions/my-ext failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = doAPIReq(t, srv.Handler(), http.MethodDelete, "/api/v1/extensions/my-ext", key, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /extensions/my-ext failed: %d", rec.Code)
	}
}

type pipeAddr string

func (p pipeAddr) Network() string { return "pipe" }
func (p pipeAddr) String() string  { return string(p) }

// pipeListener is an in-memory net.Listener backed by net.Pipe so full HTTP & WebSocket
// wire protocol tests run reliably even in sandboxes without loopback connect permissions.
type pipeListener struct {
	ch     chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newPipeListener() *pipeListener {
	return &pipeListener{
		ch:     make(chan net.Conn, 16),
		closed: make(chan struct{}),
	}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr("in-memory-pipe") }

func (l *pipeListener) DialContext(_ context.Context, _, _ string) (net.Conn, error) {
	c1, c2 := net.Pipe()
	select {
	case l.ch <- c2:
		return c1, nil
	case <-l.closed:
		_ = c1.Close()
		_ = c2.Close()
		return nil, net.ErrClosed
	}
}

func TestWebSocketEventStreamAndRingBuffer(t *testing.T) {
	dir := t.TempDir()
	srv, err := NewAPIServer(dir, newMockBackend(), nil, nil, nil)
	if err != nil {
		t.Fatalf("NewAPIServer failed: %v", err)
	}
	defer srv.Stop(context.Background())

	ln := newPipeListener()
	httpSrv := &http.Server{Handler: srv.Handler()}
	go func() { _ = httpSrv.Serve(ln) }()
	defer httpSrv.Shutdown(context.Background())

	// Fill ring buffer past capacity (200) to test wrap-around.
	for i := 0; i < 215; i++ {
		srv.EventBus().Publish(EventNodeOnline, fmt.Sprintf("node-%d", i), "test", map[string]any{"idx": i})
	}
	allRecent := srv.EventBus().Recent(500, "")
	if len(allRecent) != DefaultEventHistorySize {
		t.Fatalf("expected ring buffer capped at %d, got %d", DefaultEventHistorySize, len(allRecent))
	}
	if allRecent[0].NodeID != "node-15" || allRecent[len(allRecent)-1].NodeID != "node-214" {
		t.Fatalf("unexpected ring wrap order: first=%s last=%s", allRecent[0].NodeID, allRecent[len(allRecent)-1].NodeID)
	}

	dialer := websocket.Dialer{
		NetDialContext: ln.DialContext,
	}

	// Verify WS rejects unauthorized connection.
	badURL := "ws://127.0.0.1:19800/api/v1/events/ws?api_key=bad"
	_, resp, err := dialer.Dial(badURL, nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthorized WS dial, got err=%v resp=%v", err, resp)
	}

	// Verify WS rejects malicious cross-origin browser connections even with a valid API key!
	goodURL := fmt.Sprintf("ws://127.0.0.1:19800/api/v1/events/ws?api_key=%s&replay=2&types=node.online,app.launched", srv.APIKey())
	evilHdr := http.Header{"Origin": []string{"https://evil.example"}}
	_, respEvil, errEvil := dialer.Dial(goodURL, evilHdr)
	if errEvil == nil || respEvil == nil || respEvil.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on malicious Origin WS dial, got err=%v resp=%v", errEvil, respEvil)
	}

	// Connect with valid key + allowed Wails Origin + replay=2 + types filter.
	allowedHdr := http.Header{"Origin": []string{"http://wails.localhost"}}
	conn, _, err := dialer.Dial(goodURL, allowedHdr)
	if err != nil {
		t.Fatalf("WS dial failed: %v", err)
	}
	defer conn.Close()

	// Expect 2 replayed node.online events first.
	for i := 0; i < 2; i++ {
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		var evt ExtensionEvent
		if err := conn.ReadJSON(&evt); err != nil {
			t.Fatalf("read replayed event %d failed: %v", i, err)
		}
		if evt.Type != EventNodeOnline {
			t.Fatalf("unexpected replayed event type: %s", evt.Type)
		}
	}

	// Publish a filtered-out event followed by a matching live event.
	srv.EventBus().Publish(EventNodeOffline, "node-ignored", "test", nil)
	srv.EventBus().Publish(EventAppLaunched, "node-tokyo", "runtime", map[string]any{"appId": "builtin-browser"})

	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var live ExtensionEvent
	if err := conn.ReadJSON(&live); err != nil {
		t.Fatalf("read live WS event failed: %v", err)
	}
	if live.Type != EventAppLaunched || live.NodeID != "node-tokyo" {
		t.Fatalf("unexpected live WS event: %+v", live)
	}
}

// TestActionCommandHelper is used by TestOutboundWebhookAndActionInvocation to verify command actions cross-platform.
func TestActionCommandHelper(t *testing.T) {
	if os.Getenv("RELAYMESH_TEST_ACTION_CMD") != "1" {
		return
	}
	fmt.Printf("node=%s port=%s proxy=%s", os.Getenv("RELAYMESH_NODE_ID"), os.Getenv("RELAYMESH_PORT"), os.Getenv("ALL_PROXY"))
	os.Exit(0)
}

func TestOutboundWebhookAndActionInvocation(t *testing.T) {
	var (
		mu             sync.Mutex
		webhookEvent   ExtensionEvent
		webhookSig     string
		actionPayload  map[string]any
		webhookArrived = make(chan struct{}, 1)
	)

	secret := "top-secret-hmac"
	extHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/hooks/events":
			mu.Lock()
			_ = json.Unmarshal(body, &webhookEvent)
			webhookSig = r.Header.Get("X-RelayMesh-Signature")
			mu.Unlock()
			select {
			case webhookArrived <- struct{}{}:
			default:
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"received":true}`))

		case "/actions/run":
			mu.Lock()
			_ = json.Unmarshal(body, &actionPayload)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"jobId":"job-99","accepted":true}`))

		default:
			http.NotFound(w, r)
		}
	})

	extLn := newPipeListener()
	extSrv := &http.Server{Handler: extHandler}
	go func() { _ = extSrv.Serve(extLn) }()
	defer extSrv.Shutdown(context.Background())

	pipeHTTPClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext: extLn.DialContext,
		},
	}

	dir := t.TempDir()
	srv, err := NewAPIServer(dir, newMockBackend(), nil, nil, nil)
	if err != nil {
		t.Fatalf("NewAPIServer failed: %v", err)
	}
	srv.Dispatcher().SetHTTPClients(pipeHTTPClient, pipeHTTPClient)
	defer srv.Stop(context.Background())

	// Register an enabled extension pointing to our in-memory receiver.
	_, err = srv.ManifestStore().Save(ExtensionManifest{
		ID:            "test-ext",
		Name:          "Test Integration",
		Enabled:       true,
		BaseURL:       "http://extension.local",
		WebhookURL:    "/hooks/events",
		WebhookSecret: secret,
		Events:        []string{EventNodeOnline},
		NodeActions: []NodeAction{
			{
				ID:       "run-job",
				Label:    "Run Job",
				Kind:     ActionKindWebhook,
				Endpoint: "/actions/run",
				Method:   "POST",
			},
			{
				ID:       "open-link",
				Label:    "Open Link",
				Kind:     ActionKindURL,
				Endpoint: "/ui/node/{{NODE_ID}}?port={{PORT}}&ip={{EXIT_IP}}",
			},
			{
				ID:      "run-cmd",
				Label:   "Run Command",
				Kind:    ActionKindCommand,
				Command: os.Args[0],
				Args:    []string{"-test.run=^TestActionCommandHelper$"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Save manifest failed: %v", err)
	}

	// 1. Publish node.online and verify async webhook delivery + HMAC signature.
	published := srv.EventBus().Publish(EventNodeOnline, "node-tokyo", "relay", map[string]any{"rttMs": 25})
	select {
	case <-webhookArrived:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for outbound webhook delivery")
	}

	mu.Lock()
	gotEvt := webhookEvent
	gotSig := webhookSig
	mu.Unlock()

	if gotEvt.ID != published.ID || gotEvt.NodeID != "node-tokyo" {
		t.Fatalf("unexpected webhook event: %+v", gotEvt)
	}
	if !strings.HasPrefix(gotSig, "sha256=") || len(gotSig) < 20 {
		t.Fatalf("expected valid HMAC signature header, got %q", gotSig)
	}

	// 2. Invoke webhook NodeAction via REST API and verify full channel context payload.
	rec := doAPIReq(t, srv.Handler(), http.MethodPost, "/api/v1/extensions/test-ext/actions/run-job", srv.APIKey(), map[string]any{
		"nodeId": "node-tokyo",
		"params": map[string]any{"priority": "high"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("invoke webhook action failed: %d %s", rec.Code, rec.Body.String())
	}

	var actionRes ActionResult
	if err := json.Unmarshal(rec.Body.Bytes(), &actionRes); err != nil {
		t.Fatalf("unmarshal ActionResult: %v", err)
	}
	if !actionRes.OK || actionRes.StatusCode != 200 || actionRes.Data["jobId"] != "job-99" {
		t.Fatalf("unexpected ActionResult: %+v", actionRes)
	}

	mu.Lock()
	payload := actionPayload
	mu.Unlock()
	for _, field := range []string{"nodeId", "nodeName", "exitIp", "socksProxyUrl", "httpProxyUrl", "unifiedProxyUrl", "localPort", "apiBaseUrl"} {
		if _, exists := payload[field]; !exists {
			t.Errorf("expected field %q in action webhook payload; got %+v", field, payload)
		}
	}
	if payload["socksProxyUrl"] != "socks5://127.0.0.1:21001" || payload["httpProxyUrl"] != "http://127.0.0.1:21001" {
		t.Errorf("unexpected proxy URLs in action payload: %+v", payload)
	}

	// 3. Invoke URL NodeAction and verify placeholder expansion.
	rec = doAPIReq(t, srv.Handler(), http.MethodPost, "/api/v1/extensions/test-ext/actions/open-link", srv.APIKey(), map[string]any{
		"nodeId": "node-tokyo",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("invoke url action failed: %d %s", rec.Code, rec.Body.String())
	}
	var urlRes ActionResult
	_ = json.Unmarshal(rec.Body.Bytes(), &urlRes)
	if !urlRes.OK || urlRes.Data["url"] != "http://extension.local/ui/node/node-tokyo?port=21001&ip=203.0.113.10" {
		t.Fatalf("unexpected resolved URL action output: %+v", urlRes)
	}

	// 4. Invoke Command NodeAction and verify channel env injection.
	t.Setenv("RELAYMESH_TEST_ACTION_CMD", "1")
	rec = doAPIReq(t, srv.Handler(), http.MethodPost, "/api/v1/extensions/test-ext/actions/run-cmd", srv.APIKey(), map[string]any{
		"nodeId": "node-tokyo",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("invoke command action failed: %d %s", rec.Code, rec.Body.String())
	}
	var cmdRes ActionResult
	_ = json.Unmarshal(rec.Body.Bytes(), &cmdRes)
	if !cmdRes.OK || !strings.Contains(cmdRes.Output, "node=node-tokyo port=21001 proxy=socks5://127.0.0.1:21001") {
		t.Fatalf("unexpected command action output: %+v", cmdRes)
	}

	// 5. Verify action.triggered events were emitted to EventBus.
	triggered := srv.EventBus().Recent(10, EventActionTriggered)
	if len(triggered) != 3 {
		t.Fatalf("expected 3 action.triggered events, got %d", len(triggered))
	}
}

func TestAPIServerPortAutoFallback(t *testing.T) {
	// Occupy a localhost port first.
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen blocker: %v", err)
	}
	defer blocker.Close()
	busyPort := blocker.Addr().(*net.TCPAddr).Port

	srv, err := NewAPIServer(t.TempDir(), newMockBackend(), nil, nil, nil)
	if err != nil {
		t.Fatalf("NewAPIServer failed: %v", err)
	}
	port, err := srv.Start(busyPort)
	if err != nil {
		t.Fatalf("Start with busy preferred port failed: %v", err)
	}
	defer srv.Stop(context.Background())

	if port == busyPort || port <= 0 {
		t.Fatalf("expected fallback port different from busy port %d, got %d", busyPort, port)
	}
	if info := srv.APIInfo(); !info.Enabled || info.Port != port {
		t.Fatalf("unexpected APIInfo: %+v", info)
	}
}
