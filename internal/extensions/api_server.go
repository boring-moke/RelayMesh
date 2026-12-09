package extensions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/relaymesh/relaymesh/internal/appruntime"
	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/protocol"
	"github.com/relaymesh/relaymesh/sdk"
)

const (
	// DefaultAPIPort is the default localhost bind port for the RelayMesh Local Control API.
	DefaultAPIPort = 19800
	apiVersionStr  = "v1"
)

// ProbeResult summarizes a node tunnel latency probe.
type ProbeResult struct {
	NodeID    string `json:"nodeId"`
	Reachable bool   `json:"reachable"`
	RTTMs     int64  `json:"rttMs"`
	Error     string `json:"error,omitempty"`
}

// ChannelTestResult summarizes an end-to-end HTTP connectivity check over a node's channel.
type ChannelTestResult struct {
	NodeID     string `json:"nodeId"`
	OK         bool   `json:"ok"`
	ExitIP     string `json:"exitIp,omitempty"`
	StatusCode int    `json:"statusCode,omitempty"`
	LatencyMs  int64  `json:"latencyMs"`
	TargetURL  string `json:"targetUrl,omitempty"`
	Error      string `json:"error,omitempty"`
}

// PortAllocRequest is the optional payload for POST /api/v1/nodes/{id}/port.
type PortAllocRequest struct {
	PreferredPort int `json:"preferredPort,omitempty"`
}

// PortAllocResult is returned when allocating a dedicated local proxy port for a node.
type PortAllocResult struct {
	NodeID          string `json:"nodeId"`
	LocalPort       int    `json:"localPort"`
	ProxyURL        string `json:"proxyUrl"`
	SocksProxyURL   string `json:"socksProxyUrl"`
	HTTPProxyURL    string `json:"httpProxyUrl"`
	UnifiedProxyURL string `json:"unifiedProxyUrl,omitempty"`
}

// LaunchInstanceRequest is the payload for POST /api/v1/instances/launch.
type LaunchInstanceRequest struct {
	AppID     string   `json:"appId"`
	NodeID    string   `json:"nodeId"`
	StartURL  string   `json:"startUrl,omitempty"`
	ExtraArgs []string `json:"extraArgs,omitempty"`
}

// InvokeActionRequest is the optional body for POST /api/v1/extensions/{id}/actions/{actionId}.
type InvokeActionRequest struct {
	NodeID string         `json:"nodeId,omitempty"`
	Params map[string]any `json:"params,omitempty"`
}

// BackendAdapter decouples the Extension REST/WebSocket API server from localcore and appruntime.
// app.go implements this thin interface so there are zero circular dependencies.
type BackendAdapter interface {
	GetStats() protocol.ClusterStats
	ListNodes() []protocol.NodeInfo
	GetNode(nodeID string) (protocol.NodeInfo, bool)
	UpdateNode(nodeID string, update protocol.ChannelConfigUpdate) (protocol.NodeInfo, error)
	AllocateNodePort(nodeID string, preferredPort int) (PortAllocResult, error)
	ReleaseNodePort(nodeID string) error
	ProbeNode(ctx context.Context, nodeID string) (ProbeResult, error)
	TestNodeChannel(ctx context.Context, nodeID string, targetURL string) (ChannelTestResult, error)
	GetNodeLogs(nodeID string, limit int) []protocol.StreamLogEntry
	GetLogs(limit int) []protocol.StreamLogEntry

	ListApps() []appruntime.AppTemplate
	SaveApp(app appruntime.AppTemplate) (appruntime.AppTemplate, error)
	DeleteApp(appID string) error

	ListInstances() []appruntime.AppInstance
	LaunchInstance(req LaunchInstanceRequest) (appruntime.AppInstance, error)
	StopInstance(instanceID string) error
}

// CatalogBackendAdapter is an optional interface implemented by BackendAdapter to allow
// external plugins and scripts to register/remove RelayMesh Server Application Services.
type CatalogBackendAdapter interface {
	ListCatalogApps() []appcatalog.AppService
	UpsertCatalogApp(app appcatalog.AppService) ([]appcatalog.AppService, error)
	DeleteCatalogApp(appID string) error
	SyncCatalogToRelay() error
}

// APIServer hosts the versioned localhost REST API v1 and WebSocket Event Stream.
type APIServer struct {
	mu           sync.RWMutex
	dataDir      string
	keyFilePath  string
	apiKey       string
	port         int
	startedAt    time.Time
	running      bool
	adapter      BackendAdapter
	store        *ManifestStore
	bus          *EventBus
	dispatcher   *WebhookDispatcher
	unsubWebhook func()

	httpServer *http.Server
	listener   net.Listener
	handler    http.Handler
	stopCh     chan struct{}
	wsUpgrader websocket.Upgrader
}

// NewAPIServer creates a configured local Extension API server.
// If store, bus, or dispatcher are nil, sensible defaults are created automatically.
func NewAPIServer(
	dataDir string,
	adapter BackendAdapter,
	store *ManifestStore,
	bus *EventBus,
	dispatcher *WebhookDispatcher,
) (*APIServer, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, fmt.Errorf("extension API server dataDir must not be empty")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create extension api dataDir: %w", err)
	}

	var err error
	if store == nil {
		store, err = NewManifestStore(dataDir)
		if err != nil {
			return nil, err
		}
	}
	if bus == nil {
		bus = NewEventBus(DefaultEventHistorySize)
	}
	if dispatcher == nil {
		dispatcher = NewWebhookDispatcher(defaultWebhookTimeout)
	}

	keyPath := filepath.Join(dataDir, "api_key.txt")
	apiKey, err := loadOrGenerateAPIKey(keyPath)
	if err != nil {
		return nil, err
	}

	s := &APIServer{
		dataDir:     dataDir,
		keyFilePath: keyPath,
		apiKey:      apiKey,
		startedAt:   time.Now(),
		adapter:     adapter,
		store:       store,
		bus:         bus,
		dispatcher:  dispatcher,
		stopCh:      make(chan struct{}),
		wsUpgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 4096,
			CheckOrigin: func(r *http.Request) bool {
				return isAllowedLocalOrigin(r.Header.Get("Origin"))
			},
		},
	}

	s.unsubWebhook = s.dispatcher.AttachToBus(s.bus, s.store)
	s.handler = s.buildHandler()
	return s, nil
}

// Start binds localhost (preferredPort, defaulting to 19800, auto-falling back if busy) and serves HTTP/WS.
func (s *APIServer) Start(preferredPort int) (int, error) {
	s.mu.Lock()
	if s.running {
		p := s.port
		s.mu.Unlock()
		return p, nil
	}
	if preferredPort <= 0 {
		preferredPort = DefaultAPIPort
	}

	ln, boundPort, err := listenLocalWithFallback(preferredPort)
	if err != nil {
		s.mu.Unlock()
		return 0, err
	}

	srv := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	s.listener = ln
	s.httpServer = srv
	s.port = boundPort
	s.startedAt = time.Now()
	s.running = true
	s.stopCh = make(chan struct{})
	s.mu.Unlock()

	go func() {
		_ = srv.Serve(ln)
	}()

	return boundPort, nil
}

// Stop gracefully shuts down the HTTP server, active WebSocket connections, and webhook workers.
func (s *APIServer) Stop(ctx context.Context) error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		if s.unsubWebhook != nil {
			s.unsubWebhook()
		}
		s.dispatcher.Close()
		return nil
	}
	s.running = false
	srv := s.httpServer
	close(s.stopCh)
	s.mu.Unlock()

	if s.unsubWebhook != nil {
		s.unsubWebhook()
	}
	var shutdownErr error
	if srv != nil {
		shutdownErr = srv.Shutdown(ctx)
	}
	s.dispatcher.Close()
	return shutdownErr
}

// Handler returns the root HTTP handler (useful for httptest and custom embedding).
func (s *APIServer) Handler() http.Handler {
	return s.handler
}

// EventBus returns the server's EventBus.
func (s *APIServer) EventBus() *EventBus {
	return s.bus
}

// ManifestStore returns the server's ManifestStore.
func (s *APIServer) ManifestStore() *ManifestStore {
	return s.store
}

// Dispatcher returns the server's WebhookDispatcher.
func (s *APIServer) Dispatcher() *WebhookDispatcher {
	return s.dispatcher
}

// APIKey returns the current Bearer API key.
func (s *APIServer) APIKey() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.apiKey
}

// RotateAPIKey generates a new cryptographically random API key and persists it to <dataDir>/api_key.txt.
func (s *APIServer) RotateAPIKey() (string, error) {
	newKey := "rmk_" + crypto.GenerateRandomToken(24)
	if err := os.WriteFile(s.keyFilePath, []byte(newKey+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("persist rotated api key: %w", err)
	}
	s.mu.Lock()
	s.apiKey = newKey
	s.mu.Unlock()
	return newKey, nil
}

// APIInfo returns complete connection metadata for the UI and external tools.
func (s *APIServer) APIInfo() ExtensionAPIInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	baseURL := ""
	wsURL := ""
	openAPIURL := ""
	if s.port > 0 {
		baseURL = fmt.Sprintf("http://127.0.0.1:%d/api/v1", s.port)
		wsURL = fmt.Sprintf("ws://127.0.0.1:%d/api/v1/events/ws", s.port)
		openAPIURL = fmt.Sprintf("http://127.0.0.1:%d/api/v1/openapi.yaml", s.port)
	}

	return ExtensionAPIInfo{
		Enabled:         s.running,
		BaseURL:         baseURL,
		Port:            s.port,
		WSURL:           wsURL,
		OpenAPIURL:      openAPIURL,
		APIKey:          s.apiKey,
		APIVersion:      apiVersionStr,
		ProtocolVersion: protocol.ProtocolVersion,
	}
}

// InvokeExtensionAction programmatically invokes an extension's NodeAction with resolved node context
// and publishes an EventActionTriggered event on the EventBus.
func (s *APIServer) InvokeExtensionAction(
	ctx context.Context,
	extID string,
	actionID string,
	nodeID string,
	params map[string]any,
) (ActionResult, error) {
	manifest, ok := s.store.Get(extID)
	if !ok {
		return ActionResult{}, ErrExtensionNotFound
	}
	action, ok := manifest.FindAction(actionID)
	if !ok {
		return ActionResult{}, ErrActionNotFound
	}

	nodeCtx := s.buildNodeActionContext(nodeID, params)
	result, err := s.dispatcher.InvokeAction(ctx, manifest, action, nodeCtx)

	s.bus.Publish(EventActionTriggered, nodeCtx.NodeID, "extension:"+manifest.ID, map[string]any{
		"extensionId": manifest.ID,
		"actionId":    action.ID,
		"ok":          result.OK,
		"statusCode":  result.StatusCode,
		"durationMs":  result.DurationMs,
		"error":       result.Error,
	})
	return result, err
}

func (s *APIServer) buildNodeActionContext(nodeID string, params map[string]any) NodeActionContext {
	info := s.APIInfo()
	nodeCtx := NodeActionContext{
		NodeID:     strings.TrimSpace(nodeID),
		APIBaseURL: info.BaseURL,
		Params:     params,
	}
	if s.adapter == nil || nodeCtx.NodeID == "" {
		return nodeCtx
	}

	stats := s.adapter.GetStats()
	if node, ok := s.adapter.GetNode(nodeCtx.NodeID); ok {
		nodeCtx.NodeName = node.Alias
		if strings.TrimSpace(nodeCtx.NodeName) == "" {
			nodeCtx.NodeName = node.Name
		}
		if strings.TrimSpace(nodeCtx.NodeName) == "" {
			nodeCtx.NodeName = node.ID
		}
		nodeCtx.ExitIP = node.ExitIP
		nodeCtx.LocalPort = node.LocalPort
		if node.LocalPort > 0 {
			nodeCtx.SocksProxyURL = fmt.Sprintf("socks5://127.0.0.1:%d", node.LocalPort)
			nodeCtx.HTTPProxyURL = fmt.Sprintf("http://127.0.0.1:%d", node.LocalPort)
		}
		if stats.UnifiedProxyPort > 0 {
			nodeCtx.UnifiedProxyURL = fmt.Sprintf("http://%s:x@127.0.0.1:%d", node.ID, stats.UnifiedProxyPort)
		}
	}
	return nodeCtx
}

func (s *APIServer) buildHandler() http.Handler {
	mux := http.NewServeMux()

	// Public / unauthenticated endpoints.
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/openapi.yaml", s.handleOpenAPI)

	// Stats & Logs.
	mux.HandleFunc("GET /api/v1/stats", s.handleStats)
	mux.HandleFunc("GET /api/v1/logs", s.handleGlobalLogs)

	// Nodes & Channels.
	mux.HandleFunc("GET /api/v1/nodes", s.handleListNodes)
	mux.HandleFunc("GET /api/v1/nodes/{id}", s.handleGetNode)
	mux.HandleFunc("PATCH /api/v1/nodes/{id}", s.handleUpdateNode)
	mux.HandleFunc("POST /api/v1/nodes/{id}/port", s.handleAllocNodePort)
	mux.HandleFunc("DELETE /api/v1/nodes/{id}/port", s.handleReleaseNodePort)
	mux.HandleFunc("POST /api/v1/nodes/{id}/probe", s.handleProbeNode)
	mux.HandleFunc("POST /api/v1/nodes/{id}/test", s.handleTestNode)
	mux.HandleFunc("GET /api/v1/nodes/{id}/logs", s.handleNodeLogs)

	// App Registry.
	mux.HandleFunc("GET /api/v1/apps", s.handleListApps)
	mux.HandleFunc("POST /api/v1/apps", s.handleSaveApp)
	mux.HandleFunc("DELETE /api/v1/apps/{id}", s.handleDeleteApp)

	// Server-Synced Application Service Catalog (Plugin Extensible).
	mux.HandleFunc("GET /api/v1/catalog/apps", s.handleListCatalogApps)
	mux.HandleFunc("POST /api/v1/catalog/apps", s.handleUpsertCatalogApp)
	mux.HandleFunc("DELETE /api/v1/catalog/apps/{id}", s.handleDeleteCatalogApp)
	mux.HandleFunc("POST /api/v1/catalog/sync", s.handleSyncCatalog)

	// Running Instances.
	mux.HandleFunc("GET /api/v1/instances", s.handleListInstances)
	mux.HandleFunc("POST /api/v1/instances/launch", s.handleLaunchInstance)
	mux.HandleFunc("DELETE /api/v1/instances/{id}", s.handleStopInstance)

	// Extensions & Actions.
	mux.HandleFunc("GET /api/v1/extensions", s.handleListExtensions)
	mux.HandleFunc("POST /api/v1/extensions", s.handleSaveExtension)
	mux.HandleFunc("PATCH /api/v1/extensions/{id}", s.handleUpdateExtension)
	mux.HandleFunc("DELETE /api/v1/extensions/{id}", s.handleDeleteExtension)
	mux.HandleFunc("POST /api/v1/extensions/{id}/actions/{actionId}", s.handleInvokeAction)

	// Event Bus REST + WebSocket.
	mux.HandleFunc("GET /api/v1/events/recent", s.handleRecentEvents)
	mux.HandleFunc("GET /api/v1/events/ws", s.handleEventsWS)

	return s.corsMiddleware(s.authMiddleware(mux))
}

func isAllowedLocalOrigin(origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" || strings.EqualFold(origin, "null") {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "wails" {
		return true
	}
	if scheme != "http" && scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "127.0.0.1", "localhost", "wails.localhost":
		return true
	default:
		return false
	}
}

func (s *APIServer) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if !isAllowedLocalOrigin(origin) {
				writeJSONError(w, http.StatusForbidden, "origin not allowed")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-API-Key")
			w.Header().Set("Access-Control-Max-Age", "3600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *APIServer) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && (r.URL.Path == "/api/v1/health" || r.URL.Path == "/api/v1/openapi.yaml") {
			next.ServeHTTP(w, r)
			return
		}

		token := extractAPIToken(r)
		expected := s.APIKey()
		if !crypto.ConstantTimeTokenMatch(token, expected) {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized: valid Bearer API key required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func extractAPIToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if key := strings.TrimSpace(r.Header.Get("X-API-Key")); key != "" {
		return key
	}
	return strings.TrimSpace(r.URL.Query().Get("api_key"))
}

// --- Handlers ---

func (s *APIServer) handleHealth(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	uptime := int64(time.Since(s.startedAt).Seconds())
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"apiVersion":      apiVersionStr,
		"protocolVersion": protocol.ProtocolVersion,
		"timestamp":       time.Now().UnixMilli(),
		"uptimeSec":       uptime,
	})
}

func (s *APIServer) handleOpenAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(sdk.OpenAPISpec)
}

func (s *APIServer) handleStats(w http.ResponseWriter, _ *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	writeJSON(w, http.StatusOK, s.adapter.GetStats())
}

func (s *APIServer) handleListNodes(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	nodes := s.adapter.ListNodes()
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	groupFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("group")))
	tagFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("tag")))
	queryFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))

	filtered := make([]protocol.NodeInfo, 0, len(nodes))
	for _, n := range nodes {
		if statusFilter != "" && strings.ToLower(n.Status) != statusFilter {
			continue
		}
		if groupFilter != "" && strings.ToLower(n.Group) != groupFilter {
			continue
		}
		if tagFilter != "" && !containsFold(n.Tags, tagFilter) {
			continue
		}
		if queryFilter != "" {
			haystack := strings.ToLower(strings.Join([]string{n.ID, n.Name, n.Alias, n.ExitIP, n.Country, n.City, n.ISP}, " "))
			if !strings.Contains(haystack, queryFilter) {
				continue
			}
		}
		filtered = append(filtered, n)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"nodes": filtered,
		"total": len(filtered),
	})
}

func (s *APIServer) handleGetNode(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	id := r.PathValue("id")
	node, ok := s.adapter.GetNode(id)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "node not found")
		return
	}
	writeJSON(w, http.StatusOK, node)
}

func (s *APIServer) handleUpdateNode(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	id := r.PathValue("id")
	var update protocol.ChannelConfigUpdate
	if err := decodeJSONBody(r, &update, false); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	update.NodeID = id
	updated, err := s.adapter.UpdateNode(id, update)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *APIServer) handleAllocNodePort(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	id := r.PathValue("id")
	var req PortAllocRequest
	if err := decodeJSONBody(r, &req, true); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.adapter.AllocateNodePort(id, req.PreferredPort)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	s.bus.Publish(EventChannelPortAllocated, id, "api", map[string]any{
		"localPort":       res.LocalPort,
		"proxyUrl":        res.ProxyURL,
		"socksProxyUrl":   res.SocksProxyURL,
		"httpProxyUrl":    res.HTTPProxyURL,
		"unifiedProxyUrl": res.UnifiedProxyURL,
	})
	writeJSON(w, http.StatusOK, res)
}

func (s *APIServer) handleReleaseNodePort(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	id := r.PathValue("id")
	if err := s.adapter.ReleaseNodePort(id); err != nil {
		writeMappedError(w, err)
		return
	}
	s.bus.Publish(EventChannelPortReleased, id, "api", map[string]any{
		"nodeId": id,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"nodeId": id,
	})
}

func (s *APIServer) handleProbeNode(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	id := r.PathValue("id")
	res, err := s.adapter.ProbeNode(r.Context(), id)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *APIServer) handleTestNode(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	id := r.PathValue("id")
	var body struct {
		TargetURL string `json:"targetUrl,omitempty"`
	}
	if err := decodeJSONBody(r, &body, true); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.adapter.TestNodeChannel(r.Context(), id, body.TargetURL)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *APIServer) handleNodeLogs(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	id := r.PathValue("id")
	limit := parseIntQuery(r, "limit", 100)
	logs := s.adapter.GetNodeLogs(id, limit)
	if logs == nil {
		logs = []protocol.StreamLogEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"logs":  logs,
		"total": len(logs),
	})
}

func (s *APIServer) handleGlobalLogs(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	limit := parseIntQuery(r, "limit", 100)
	logs := s.adapter.GetLogs(limit)
	if logs == nil {
		logs = []protocol.StreamLogEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"logs":  logs,
		"total": len(logs),
	})
}

func (s *APIServer) handleListApps(w http.ResponseWriter, _ *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	apps := s.adapter.ListApps()
	if apps == nil {
		apps = []appruntime.AppTemplate{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apps":  apps,
		"total": len(apps),
	})
}

func (s *APIServer) handleSaveApp(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	var app appruntime.AppTemplate
	if err := decodeJSONBody(r, &app, false); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := s.adapter.SaveApp(app)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *APIServer) handleDeleteApp(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	id := r.PathValue("id")
	if err := s.adapter.DeleteApp(id); err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		"id": id,
	})
}

func (s *APIServer) handleListInstances(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	instances := s.adapter.ListInstances()
	nodeFilter := strings.TrimSpace(r.URL.Query().Get("nodeId"))
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))

	filtered := make([]appruntime.AppInstance, 0, len(instances))
	for _, inst := range instances {
		if nodeFilter != "" && inst.NodeID != nodeFilter {
			continue
		}
		if statusFilter != "" && strings.ToLower(inst.Status) != statusFilter {
			continue
		}
		filtered = append(filtered, inst)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"instances": filtered,
		"total":     len(filtered),
	})
}

func (s *APIServer) handleLaunchInstance(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	var req LaunchInstanceRequest
	if err := decodeJSONBody(r, &req, false); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.AppID) == "" || strings.TrimSpace(req.NodeID) == "" {
		writeJSONError(w, http.StatusBadRequest, "appId and nodeId are required")
		return
	}
	inst, err := s.adapter.LaunchInstance(req)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, inst)
}

func (s *APIServer) handleStopInstance(w http.ResponseWriter, r *http.Request) {
	if s.adapter == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "backend adapter unavailable")
		return
	}
	id := r.PathValue("id")
	if err := s.adapter.StopInstance(id); err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"instanceId": id,
	})
}

func (s *APIServer) handleListExtensions(w http.ResponseWriter, _ *http.Request) {
	list := s.store.List()
	writeJSON(w, http.StatusOK, map[string]any{
		"extensions": list,
		"total":      len(list),
	})
}

func (s *APIServer) handleSaveExtension(w http.ResponseWriter, r *http.Request) {
	var manifest ExtensionManifest
	if err := decodeJSONBody(r, &manifest, false); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := s.store.Save(manifest)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	s.bus.Publish(EventExtensionInstalled, "", "api", map[string]any{
		"extensionId": saved.ID,
		"name":        saved.Name,
		"enabled":     saved.Enabled,
	})
	writeJSON(w, http.StatusCreated, saved)
}

func (s *APIServer) handleUpdateExtension(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var patch ManifestPatch
	if err := decodeJSONBody(r, &patch, false); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.store.Update(id, patch)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	s.bus.Publish(EventExtensionUpdated, "", "api", map[string]any{
		"extensionId": updated.ID,
		"enabled":     updated.Enabled,
	})
	writeJSON(w, http.StatusOK, updated)
}

func (s *APIServer) handleDeleteExtension(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.Delete(id); err != nil {
		writeMappedError(w, err)
		return
	}
	s.bus.Publish(EventExtensionRemoved, "", "api", map[string]any{
		"extensionId": id,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		"id": id,
	})
}

func (s *APIServer) handleInvokeAction(w http.ResponseWriter, r *http.Request) {
	extID := r.PathValue("id")
	actionID := r.PathValue("actionId")
	var req InvokeActionRequest
	if err := decodeJSONBody(r, &req, true); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	res, err := s.InvokeExtensionAction(r.Context(), extID, actionID, req.NodeID, req.Params)
	if err != nil {
		if errors.Is(err, ErrExtensionNotFound) || errors.Is(err, ErrActionNotFound) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		// Return structured ActionResult even on execution failure so callers inspect statusCode/output/error.
		writeJSON(w, http.StatusBadGateway, res)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *APIServer) handleRecentEvents(w http.ResponseWriter, r *http.Request) {
	limit := parseIntQuery(r, "limit", 50)
	eventType := strings.TrimSpace(r.URL.Query().Get("type"))
	events := s.bus.Recent(limit, eventType)
	writeJSON(w, http.StatusOK, map[string]any{
		"events": events,
		"total":  len(events),
	})
}

func (s *APIServer) handleEventsWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	replay := parseIntQuery(r, "replay", 0)
	typeFilters := parseTypeFilter(r.URL.Query().Get("types"))

	_, subCh, unsub := s.bus.Subscribe(128)
	defer unsub()

	s.mu.RLock()
	stopCh := s.stopCh
	s.mu.RUnlock()

	// Replay recent events if requested before streaming live updates.
	if replay > 0 {
		for _, evt := range s.bus.Recent(replay, "") {
			if !matchesEventType(evt.Type, typeFilters) {
				continue
			}
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := conn.WriteJSON(evt); err != nil {
				return
			}
		}
	}

	clientClosed := make(chan struct{})
	go func() {
		defer close(clientClosed)
		conn.SetReadLimit(8192)
		_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		conn.SetPongHandler(func(string) error {
			_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
			return nil
		})
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	pingTicker := time.NewTicker(25 * time.Second)
	defer pingTicker.Stop()

	for {
		select {
		case <-clientClosed:
			return
		case <-stopCh:
			_ = conn.WriteControl(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseGoingAway, "server shutting down"),
				time.Now().Add(time.Second))
			return
		case evt, ok := <-subCh:
			if !ok {
				return
			}
			if !matchesEventType(evt.Type, typeFilters) {
				continue
			}
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := conn.WriteJSON(evt); err != nil {
				return
			}
		case <-pingTicker.C:
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// --- Helpers ---

func loadOrGenerateAPIKey(keyFilePath string) (string, error) {
	if raw, err := os.ReadFile(keyFilePath); err == nil {
		if trimmed := strings.TrimSpace(string(raw)); trimmed != "" {
			return trimmed, nil
		}
	}
	key := "rmk_" + crypto.GenerateRandomToken(24)
	if err := os.WriteFile(keyFilePath, []byte(key+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("write api_key.txt: %w", err)
	}
	return key, nil
}

func listenLocalWithFallback(preferredPort int) (net.Listener, int, error) {
	if preferredPort > 0 {
		for offset := 0; offset <= 50; offset++ {
			candidate := preferredPort + offset
			if candidate > 65535 {
				break
			}
			ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", candidate))
			if err == nil {
				return ln, candidate, nil
			}
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, 0, fmt.Errorf("listen localhost for extension api: %w", err)
	}
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close()
		return nil, 0, fmt.Errorf("unexpected listener address type %T", ln.Addr())
	}
	return ln, addr.Port, nil
}

func decodeJSONBody(r *http.Request, dst any, allowEmpty bool) error {
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("read request body: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		if allowEmpty {
			return nil
		}
		return fmt.Errorf("request body must not be empty")
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeMappedError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrExtensionNotFound),
		errors.Is(err, ErrActionNotFound),
		errors.Is(err, appruntime.ErrAppNotFound),
		errors.Is(err, appruntime.ErrInstanceNotFound):
		writeJSONError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, appruntime.ErrCannotDeleteBuiltin):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrInvalidManifest),
		errors.Is(err, appruntime.ErrInvalidAppTemplate):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	default:
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "not found") {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
	}
}

func parseIntQuery(r *http.Request, key string, fallback int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

func parseTypeFilter(raw string) map[string]struct{} {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	set := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p != "" {
			set[p] = struct{}{}
		}
	}
	return set
}

func matchesEventType(eventType string, filters map[string]struct{}) bool {
	if len(filters) == 0 {
		return true
	}
	if _, ok := filters["*"]; ok {
		return true
	}
	_, ok := filters[eventType]
	return ok
}

func containsFold(slice []string, needle string) bool {
	for _, s := range slice {
		if strings.EqualFold(s, needle) {
			return true
		}
	}
	return false
}

func (s *APIServer) handleListCatalogApps(w http.ResponseWriter, _ *http.Request) {
	cat, ok := s.adapter.(CatalogBackendAdapter)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"apps": appcatalog.BuiltinApps()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": cat.ListCatalogApps()})
}

func (s *APIServer) handleUpsertCatalogApp(w http.ResponseWriter, r *http.Request) {
	cat, ok := s.adapter.(CatalogBackendAdapter)
	if !ok {
		writeJSONError(w, http.StatusNotImplemented, "catalog plugin backend unavailable")
		return
	}
	var app appcatalog.AppService
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&app); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	apps, err := cat.UpsertCatalogApp(app)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": apps})
}

func (s *APIServer) handleDeleteCatalogApp(w http.ResponseWriter, r *http.Request) {
	cat, ok := s.adapter.(CatalogBackendAdapter)
	if !ok {
		writeJSONError(w, http.StatusNotImplemented, "catalog plugin backend unavailable")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "app id is required")
		return
	}
	if err := cat.DeleteCatalogApp(id); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *APIServer) handleSyncCatalog(w http.ResponseWriter, _ *http.Request) {
	cat, ok := s.adapter.(CatalogBackendAdapter)
	if !ok {
		writeJSONError(w, http.StatusNotImplemented, "catalog plugin backend unavailable")
		return
	}
	if err := cat.SyncCatalogToRelay(); err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "apps": cat.ListCatalogApps()})
}
