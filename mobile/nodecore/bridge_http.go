package nodecore

import (
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/relaymesh/relaymesh/internal/service"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
)

func isNodeLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func isAllowedNodeOrigin(origin string) bool {
	o := strings.ToLower(strings.TrimSpace(origin))
	if o == "" || o == "null" {
		return true
	}
	return strings.HasPrefix(o, "http://127.0.0.1") ||
		strings.HasPrefix(o, "http://localhost") ||
		strings.HasPrefix(o, "capacitor://localhost") ||
		strings.HasPrefix(o, "app://localhost") ||
		strings.HasPrefix(o, "wails://")
}

var nodeWSUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 16384,
	CheckOrigin: func(r *http.Request) bool {
		return isNodeLoopbackRemote(r.RemoteAddr) && isAllowedNodeOrigin(r.Header.Get("Origin"))
	},
}

type nodeFailTracker struct {
	mu       sync.Mutex
	failures int
	blocked  time.Time
}

func (f *nodeFailTracker) isBlocked() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.blocked.IsZero() {
		return false
	}
	if time.Now().After(f.blocked) {
		f.blocked = time.Time{}
		f.failures = 0
		return false
	}
	return true
}

func (f *nodeFailTracker) recordFailure() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures++
	if f.failures >= 10 {
		f.blocked = time.Now().Add(60 * time.Second)
	}
}

func (f *nodeFailTracker) reset() {
	f.mu.Lock()
	f.failures = 0
	f.mu.Unlock()
}

func (e *NodeCore) authorize(r *http.Request) bool {
	if !isNodeLoopbackRemote(r.RemoteAddr) {
		return false
	}
	e.mu.Lock()
	expected := e.sessionToken
	e.mu.Unlock()
	if expected == "" {
		return false
	}
	got := strings.TrimSpace(r.Header.Get("X-RelayMesh-Mobile-Token"))
	if got == "" {
		if auth := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(auth, "Bearer ") {
			got = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
	}
	if got == "" && strings.HasPrefix(r.URL.Path, "/ws/") {
		got = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	return len(got) == len(expected) && subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

func writeNodeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeNodeErr(w http.ResponseWriter, status int, msg string) {
	writeNodeJSON(w, status, map[string]string{"error": msg})
}

func (e *NodeCore) buildHandler() http.Handler {
	mux := http.NewServeMux()
	failGuard := &nodeFailTracker{}

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeNodeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("/ws/events", func(w http.ResponseWriter, r *http.Request) {
		if failGuard.isBlocked() {
			writeNodeErr(w, http.StatusTooManyRequests, "too many unauthorized attempts")
			return
		}
		if !e.authorize(r) {
			failGuard.recordFailure()
			writeNodeErr(w, http.StatusUnauthorized, "unauthorized mobile bridge token")
			return
		}
		failGuard.reset()
		e.handleWS(w, r)
	})
	mux.HandleFunc("/api/node/", func(w http.ResponseWriter, r *http.Request) {
		if failGuard.isBlocked() {
			writeNodeErr(w, http.StatusTooManyRequests, "too many unauthorized attempts")
			return
		}
		if !e.authorize(r) {
			failGuard.recordFailure()
			writeNodeErr(w, http.StatusUnauthorized, "unauthorized mobile bridge token")
			return
		}
		failGuard.reset()
		e.handleNodeAPI(w, r)
	})
	mux.HandleFunc("/", e.handleStaticSPA)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isNodeLoopbackRemote(r.RemoteAddr) {
			http.Error(w, "forbidden: loopback only", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		origin := r.Header.Get("Origin")
		if origin != "" && isAllowedNodeOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-RelayMesh-Mobile-Token")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (e *NodeCore) handleStaticSPA(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	dir := e.webAssetsDir
	e.mu.Unlock()
	if dir == "" {
		writeNodeJSON(w, http.StatusOK, map[string]any{
			"service": "relaymesh-node-mobile-bridge",
			"version": buildinfo.Version,
		})
		return
	}
	reqPath := filepath.Clean("/" + r.URL.Path)
	if reqPath == "/" {
		reqPath = "/index.html"
	}
	fullPath := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(reqPath, "/")))
	if !strings.HasPrefix(fullPath, filepath.Clean(dir)) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if st, err := os.Stat(fullPath); err != nil || st.IsDir() {
		fullPath = filepath.Join(dir, "index.html")
	}
	http.ServeFile(w, r, fullPath)
}

func (e *NodeCore) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := nodeWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	client := &nodeWSClient{
		conn: conn,
		send: make(chan []byte, 48),
	}
	e.wsMu.Lock()
	e.wsClients[client] = struct{}{}
	e.wsMu.Unlock()

	e.sendToClient(client, "agent:stats", e.getStats())
	e.sendToClient(client, "agent:logs", e.getLogs(120))
	e.sendToClient(client, "service:status", e.getMobileServiceStatus())

	go func() {
		defer func() {
			e.removeWSClient(client)
			_ = conn.Close()
		}()
		for msg := range client.send {
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		}
	}()

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			e.removeWSClient(client)
			_ = conn.Close()
			return
		}
	}
}

func (e *NodeCore) sendToClient(c *nodeWSClient, event string, data any) {
	raw, err := json.Marshal(map[string]any{"event": event, "data": data})
	if err != nil {
		return
	}
	select {
	case c.send <- raw:
	default:
	}
}

func (e *NodeCore) broadcastEvent(event string, data any) {
	raw, err := json.Marshal(map[string]any{"event": event, "data": data})
	if err != nil {
		return
	}
	e.wsMu.Lock()
	for c := range e.wsClients {
		select {
		case c.send <- raw:
		default:
		}
	}
	e.wsMu.Unlock()
}

func (e *NodeCore) removeWSClient(c *nodeWSClient) {
	e.wsMu.Lock()
	if _, ok := e.wsClients[c]; ok {
		delete(e.wsClients, c)
		close(c.send)
	}
	e.wsMu.Unlock()
}

func (e *NodeCore) closeAllWS() {
	e.wsMu.Lock()
	for c := range e.wsClients {
		delete(e.wsClients, c)
		close(c.send)
		_ = c.conn.Close()
	}
	e.wsMu.Unlock()
}

func (e *NodeCore) handleNodeAPI(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/node")
	switch {
	case path == "/build-info" && r.Method == http.MethodGet:
		info := buildinfo.Current()
		e.mu.Lock()
		if e.osOverride != "" {
			info.OS = e.osOverride
		}
		if e.archOverride != "" {
			info.Arch = e.archOverride
		}
		e.mu.Unlock()
		writeNodeJSON(w, http.StatusOK, info)

	case path == "/config" && r.Method == http.MethodGet:
		e.mu.Lock()
		cfg := e.cfg
		e.mu.Unlock()
		writeNodeJSON(w, http.StatusOK, cfg)

	case path == "/config" && r.Method == http.MethodPost:
		var next service.PersistentConfig
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&next); err != nil {
			writeNodeErr(w, http.StatusBadRequest, "无效的配置数据: "+err.Error())
			return
		}
		saved, err := e.saveConfig(next)
		if err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeNodeJSON(w, http.StatusOK, saved)

	case path == "/import" && r.Method == http.MethodPost:
		var req struct {
			Raw string `json:"raw"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		e.mu.Lock()
		base := e.cfg
		e.mu.Unlock()
		parsed, err := service.ParseQuickJoin(req.Raw, base)
		if err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		saved, err := e.saveConfig(parsed)
		if err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeNodeJSON(w, http.StatusOK, saved)

	case path == "/policy" && r.Method == http.MethodPost:
		var req struct {
			AppID   string `json:"appId"`
			Allowed bool   `json:"allowed"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		id := strings.ToLower(strings.TrimSpace(req.AppID))
		if id == "" {
			writeNodeErr(w, http.StatusBadRequest, "应用 ID 不能为空")
			return
		}
		e.mu.Lock()
		next := e.cfg
		policies := make(map[string]bool, len(next.AppPolicies)+1)
		for k, v := range next.AppPolicies {
			policies[k] = v
		}
		policies[id] = req.Allowed
		next.AppPolicies = policies
		e.mu.Unlock()
		saved, err := e.saveConfig(next)
		if err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeNodeJSON(w, http.StatusOK, saved)

	case path == "/policies" && r.Method == http.MethodPost:
		var req struct {
			Policies map[string]bool `json:"policies"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&req); err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		e.mu.Lock()
		next := e.cfg
		clean := make(map[string]bool, len(req.Policies))
		for k, v := range req.Policies {
			id := strings.ToLower(strings.TrimSpace(k))
			if id != "" {
				clean[id] = v
			}
		}
		next.AppPolicies = clean
		e.mu.Unlock()
		saved, err := e.saveConfig(next)
		if err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeNodeJSON(w, http.StatusOK, saved)

	case path == "/device-code/reset" && r.Method == http.MethodPost:
		raw, err := e.RegenerateDeviceCode()
		if err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(raw))

	case path == "/passcode/rotate" && r.Method == http.MethodPost:
		raw, err := e.RotateRemotePasscode()
		if err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(raw))

	case path == "/passcode/policy" && r.Method == http.MethodPost:
		var req struct {
			Policy string `json:"policy"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&req); err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		raw, err := e.SetRemotePasscodePolicy(req.Policy)
		if err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(raw))

	case path == "/sessions/disconnect" && r.Method == http.MethodPost:
		closed := e.DisconnectAllRemoteSessions()
		writeNodeJSON(w, http.StatusOK, map[string]any{"ok": true, "closed": closed})

	case path == "/start" && r.Method == http.MethodPost:
		if err := e.StartTunnel(); err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeNodeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case path == "/stop" && r.Method == http.MethodPost:
		_ = e.StopTunnel()
		writeNodeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case path == "/restart" && r.Method == http.MethodPost:
		if err := e.RestartTunnel(); err != nil {
			writeNodeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeNodeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case path == "/stats" && r.Method == http.MethodGet:
		writeNodeJSON(w, http.StatusOK, e.getStats())

	case path == "/logs" && r.Method == http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = 150
		}
		writeNodeJSON(w, http.StatusOK, e.getLogs(limit))

	case path == "/service" && r.Method == http.MethodGet:
		writeNodeJSON(w, http.StatusOK, e.getMobileServiceStatus())

	case path == "/screen-capture" && r.Method == http.MethodPost:
		var req struct {
			Enabled bool `json:"enabled"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		e.mu.Lock()
		hook := e.screenHook
		e.mu.Unlock()
		if hook != nil {
			hook.RequestScreenCapture(req.Enabled)
		}
		if !req.Enabled {
			e.SetScreenCaptureActive(false)
		}
		writeNodeJSON(w, http.StatusOK, map[string]bool{"active": e.screenCaptureActive.Load()})

	default:
		writeNodeErr(w, http.StatusNotFound, "unknown node mobile endpoint: "+path)
	}
}
