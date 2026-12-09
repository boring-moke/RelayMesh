package mastercore

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/relaymesh/relaymesh/internal/localcore"
	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

func isLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func isAllowedLoopbackOrigin(origin string) bool {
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

var mobileWSUpgrader = websocket.Upgrader{
	ReadBufferSize:  64 * 1024,
	WriteBufferSize: 256 * 1024,
	CheckOrigin: func(r *http.Request) bool {
		return isLoopbackRemote(r.RemoteAddr) && isAllowedLoopbackOrigin(r.Header.Get("Origin"))
	},
}

type bridgeFailureTracker struct {
	mu       sync.Mutex
	failures int
	blocked  time.Time
}

func (f *bridgeFailureTracker) isBlocked() bool {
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

func (f *bridgeFailureTracker) recordFailure() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures++
	if f.failures >= 10 {
		f.blocked = time.Now().Add(60 * time.Second)
	}
}

func (f *bridgeFailureTracker) reset() {
	f.mu.Lock()
	f.failures = 0
	f.mu.Unlock()
}

func (m *MasterCore) authorize(r *http.Request) bool {
	if !isLoopbackRemote(r.RemoteAddr) {
		return false
	}
	m.mu.Lock()
	expected := m.sessionToken
	m.mu.Unlock()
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
		// Browser WebSocket API cannot set custom headers; strictly loopback-only WS ticket.
		got = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	return len(got) == len(expected) && subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (m *MasterCore) buildHandler() http.Handler {
	mux := http.NewServeMux()
	failGuard := &bridgeFailureTracker{}

	var remoteProxyMu sync.Mutex
	remoteTargets := make(map[string]string) // sessionId -> upstream loopback ws://127.0.0.1:<port>/ws/<id>?token=...

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/ws/events", func(w http.ResponseWriter, r *http.Request) {
		if failGuard.isBlocked() {
			writeErr(w, http.StatusTooManyRequests, "too many unauthorized attempts")
			return
		}
		if !m.authorize(r) {
			failGuard.recordFailure()
			writeErr(w, http.StatusUnauthorized, "unauthorized mobile bridge token")
			return
		}
		failGuard.reset()
		m.handleEventsWS(w, r)
	})

	// Same-origin WebSocket proxy for interactive Remote Desktop & Remote Shell sessions on iOS/Android.
	mux.HandleFunc("/ws/remote/", func(w http.ResponseWriter, r *http.Request) {
		if failGuard.isBlocked() {
			writeErr(w, http.StatusTooManyRequests, "too many unauthorized attempts")
			return
		}
		if !m.authorize(r) {
			failGuard.recordFailure()
			writeErr(w, http.StatusUnauthorized, "unauthorized mobile bridge token")
			return
		}
		failGuard.reset()

		sessID := strings.TrimPrefix(r.URL.Path, "/ws/remote/")
		remoteProxyMu.Lock()
		upstreamURL, ok := remoteTargets[sessID]
		delete(remoteTargets, sessID) // single-use claim
		remoteProxyMu.Unlock()
		if !ok || upstreamURL == "" {
			writeErr(w, http.StatusNotFound, "remote session not found or already claimed")
			return
		}

		upConn, _, err := websocket.DefaultDialer.DialContext(r.Context(), upstreamURL, nil)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "upstream remote session unavailable: "+err.Error())
			return
		}
		defer upConn.Close()

		downConn, err := mobileWSUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer downConn.Close()

		downConn.SetReadLimit(appcatalog.MaxRemoteFrameBytes)
		upConn.SetReadLimit(appcatalog.MaxRemoteFrameBytes)

		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer downConn.Close()
			for {
				mt, data, err := upConn.ReadMessage()
				if err != nil {
					return
				}
				_ = downConn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := downConn.WriteMessage(mt, data); err != nil {
					return
				}
			}
		}()

		for {
			mt, data, err := downConn.ReadMessage()
			if err != nil {
				break
			}
			_ = upConn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := upConn.WriteMessage(mt, data); err != nil {
				break
			}
		}
		_ = upConn.Close()
		wg.Wait()
	})

	mux.HandleFunc("/api/mobile/", func(w http.ResponseWriter, r *http.Request) {
		if failGuard.isBlocked() {
			writeErr(w, http.StatusTooManyRequests, "too many unauthorized attempts")
			return
		}
		if !m.authorize(r) {
			failGuard.recordFailure()
			writeErr(w, http.StatusUnauthorized, "unauthorized mobile bridge token")
			return
		}
		failGuard.reset()
		m.handleMobileAPI(w, r, func(sessID, upstreamWS string) string {
			remoteProxyMu.Lock()
			remoteTargets[sessID] = upstreamWS
			remoteProxyMu.Unlock()
			m.mu.Lock()
			addr := m.bridgeAddr
			tok := m.sessionToken
			m.mu.Unlock()
			return "ws://" + addr + "/ws/remote/" + sessID + "?token=" + tok
		})
	})

	mux.HandleFunc("/", m.handleStaticSPA)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackRemote(r.RemoteAddr) {
			http.Error(w, "forbidden: loopback only", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		origin := r.Header.Get("Origin")
		if origin != "" && isAllowedLoopbackOrigin(origin) {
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

func (m *MasterCore) handleStaticSPA(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	dir := m.webAssetsDir
	m.mu.Unlock()
	if dir == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"service": "relaymesh-master-mobile-bridge",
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

func (m *MasterCore) handleEventsWS(w http.ResponseWriter, r *http.Request) {
	conn, err := mobileWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	client := &wsClient{
		conn: conn,
		send: make(chan []byte, 64),
	}
	m.wsMu.Lock()
	m.wsClients[client] = struct{}{}
	m.wsMu.Unlock()

	m.mu.Lock()
	eng := m.engine
	m.mu.Unlock()
	if eng != nil {
		m.sendToClient(client, "nodes:snapshot", eng.ListNodes())
		m.sendToClient(client, "cluster:stats", m.clusterStats())
		m.sendToClient(client, "catalog:updated", eng.GetCatalogState())
		m.sendToClient(client, "apptunnels:changed", eng.ListAppTunnels())
	}

	go func() {
		defer func() {
			m.removeWSClient(client)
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
			m.removeWSClient(client)
			_ = conn.Close()
			return
		}
	}
}

func (m *MasterCore) sendToClient(c *wsClient, event string, data any) {
	raw, err := json.Marshal(map[string]any{"event": event, "data": data})
	if err != nil {
		return
	}
	select {
	case c.send <- raw:
	default:
	}
}

func (m *MasterCore) broadcastEvent(event string, data any) {
	raw, err := json.Marshal(map[string]any{"event": event, "data": data})
	if err != nil {
		return
	}
	m.wsMu.Lock()
	for c := range m.wsClients {
		select {
		case c.send <- raw:
		default:
		}
	}
	m.wsMu.Unlock()
}

func (m *MasterCore) removeWSClient(c *wsClient) {
	m.wsMu.Lock()
	if _, ok := m.wsClients[c]; ok {
		delete(m.wsClients, c)
		close(c.send)
	}
	m.wsMu.Unlock()
}

func (m *MasterCore) closeAllWS() {
	m.wsMu.Lock()
	for c := range m.wsClients {
		delete(m.wsClients, c)
		close(c.send)
		_ = c.conn.Close()
	}
	m.wsMu.Unlock()
}

func (m *MasterCore) handleMobileAPI(w http.ResponseWriter, r *http.Request, registerRemoteProxy func(sessID, upstreamWS string) string) {
	m.mu.Lock()
	eng := m.engine
	m.mu.Unlock()
	if eng == nil {
		writeErr(w, http.StatusServiceUnavailable, "mastercore engine not started")
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api/mobile")
	switch {
	case path == "/build-info" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, buildinfo.Current())

	case path == "/stats" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, m.clusterStats())

	case path == "/relay" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, eng.GetRelayConfig())

	case path == "/relay/connect" && r.Method == http.MethodPost:
		var cfg protocol.RelayConnectionConfig
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&cfg); err != nil {
			writeErr(w, http.StatusBadRequest, "无效的中继配置: "+err.Error())
			return
		}
		if err := m.connectRelay(cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case path == "/relay/disconnect" && r.Method == http.MethodPost:
		if err := eng.DisconnectRelay(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case path == "/kill-switch" && r.Method == http.MethodPost:
		var req struct {
			Enabled bool `json:"enabled"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		eng.SetGlobalKillSwitch(req.Enabled)
		writeJSON(w, http.StatusOK, map[string]bool{"enabled": req.Enabled})

	case path == "/nodes" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, eng.ListNodes())

	case path == "/nodes/probe-all" && r.Method == http.MethodPost:
		nodes := eng.ListNodes()
		probed := 0
		for _, n := range nodes {
			if n.Status == protocol.NodeStatusOffline {
				continue
			}
			ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
			if _, err := eng.ProbeNodeLatency(ctx, n.ID); err == nil {
				probed++
			}
			cancel()
		}
		writeJSON(w, http.StatusOK, map[string]int{"probed": probed})

	case strings.HasPrefix(path, "/nodes/"):
		m.handleNodeRoutes(w, r, eng, strings.TrimPrefix(path, "/nodes/"))

	case path == "/logs" && r.Method == http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = 100
		}
		writeJSON(w, http.StatusOK, eng.GetAllStreamLogs(limit))

	case path == "/catalog" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, eng.GetCatalogState())

	case path == "/catalog/apps" && r.Method == http.MethodPost:
		var app appcatalog.AppService
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&app); err != nil {
			writeErr(w, http.StatusBadRequest, "无效的应用配置: "+err.Error())
			return
		}
		state, err := eng.UpsertCatalogApp(app)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, state)

	case path == "/catalog/import" && r.Method == http.MethodPost:
		var req struct {
			RawJSON string `json:"rawJson"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512*1024)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		state, err := eng.ImportCatalogPluginJSON(req.RawJSON)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, state)

	case strings.HasPrefix(path, "/catalog/apps/"):
		rest := strings.TrimPrefix(path, "/catalog/apps/")
		if strings.HasSuffix(rest, "/enabled") && r.Method == http.MethodPost {
			id := strings.TrimSuffix(rest, "/enabled")
			var req struct {
				Enabled bool `json:"enabled"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			state, err := eng.SetCatalogAppEnabled(id, req.Enabled)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, state)
			return
		}
		if r.Method == http.MethodDelete {
			state, err := eng.DeleteCatalogApp(rest)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, state)
			return
		}
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")

	case path == "/catalog/reload" && r.Method == http.MethodPost:
		writeJSON(w, http.StatusOK, eng.ReloadCatalogPlugins())

	case path == "/catalog/sync" && r.Method == http.MethodPost:
		state, err := eng.SyncCatalogToRelay()
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, state)

	case path == "/app-tunnels" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, eng.ListAppTunnels())

	case path == "/app-tunnels" && r.Method == http.MethodPost:
		var req struct {
			NodeID       string `json:"nodeId"`
			AppID        string `json:"appId"`
			OverridePort int    `json:"overridePort"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		info, err := eng.OpenAppTunnel(req.NodeID, req.AppID, req.OverridePort)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, info)

	case strings.HasPrefix(path, "/app-tunnels/") && r.Method == http.MethodDelete:
		id := strings.TrimPrefix(path, "/app-tunnels/")
		if err := eng.CloseAppTunnel(id); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case path == "/remote/sessions" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, eng.ListRemoteSessions())

	case path == "/nodes/resolve-code" && r.Method == http.MethodGet:
		code := strings.TrimSpace(r.URL.Query().Get("code"))
		node, err := eng.FindNodeByDeviceCode(code)
		if err != nil {
			writeErr(w, http.StatusNotFound, "未找到匹配该设备码的节点")
			return
		}
		writeJSON(w, http.StatusOK, node)

	case path == "/remote/desktop" && r.Method == http.MethodPost:
		var req struct {
			NodeID     string `json:"nodeId"`
			DeviceCode string `json:"deviceCode"`
			Passcode   string `json:"passcode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		sess, err := eng.OpenRemoteDesktopSession(req.NodeID, req.DeviceCode, req.Passcode)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if registerRemoteProxy != nil && sess.WSURL != "" {
			sess.WSURL = registerRemoteProxy(sess.ID, sess.WSURL)
		}
		writeJSON(w, http.StatusOK, sess)

	case path == "/remote/shell" && r.Method == http.MethodPost:
		var req struct {
			NodeID     string `json:"nodeId"`
			DeviceCode string `json:"deviceCode"`
			Passcode   string `json:"passcode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		sess, err := eng.OpenRemoteShellSession(req.NodeID, req.DeviceCode, req.Passcode)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if registerRemoteProxy != nil && sess.WSURL != "" {
			sess.WSURL = registerRemoteProxy(sess.ID, sess.WSURL)
		}
		writeJSON(w, http.StatusOK, sess)

	case strings.HasPrefix(path, "/remote/sessions/") && r.Method == http.MethodDelete:
		id := strings.TrimPrefix(path, "/remote/sessions/")
		eng.CloseRemoteSession(id)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	default:
		writeErr(w, http.StatusNotFound, "unknown mobile api endpoint: "+path)
	}
}

func (m *MasterCore) handleNodeRoutes(w http.ResponseWriter, r *http.Request, eng *localcore.Engine, rest string) {
	parts := strings.SplitN(rest, "/", 2)
	nodeID := strings.TrimSpace(parts[0])
	if nodeID == "" {
		writeErr(w, http.StatusBadRequest, "nodeId is required")
		return
	}
	sub := ""
	if len(parts) == 2 {
		sub = parts[1]
	}

	switch {
	case sub == "" && r.Method == http.MethodGet:
		node, err := eng.GetNode(nodeID)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, node)

	case sub == "config" && r.Method == http.MethodPost:
		var upd protocol.ChannelConfigUpdate
		if err := json.NewDecoder(r.Body).Decode(&upd); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		upd.NodeID = nodeID
		node, err := eng.UpdateChannelConfig(upd)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, node)

	case sub == "port" && r.Method == http.MethodPost:
		var req struct {
			PreferredPort int `json:"preferredPort"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		port, err := eng.AllocateNodePort(nodeID, req.PreferredPort)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"port": port})

	case sub == "port" && r.Method == http.MethodDelete:
		if err := eng.ReleaseNodePort(nodeID); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case sub == "probe" && r.Method == http.MethodPost:
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		rtt, err := eng.ProbeNodeLatency(ctx, nodeID)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]int64{"rttMs": rtt})

	case sub == "test" && r.Method == http.MethodPost:
		var req struct {
			TargetURL string `json:"targetUrl"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		res, err := eng.TestChannelHTTP(ctx, nodeID, req.TargetURL)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)

	case sub == "disconnect" && r.Method == http.MethodPost:
		if err := eng.DisconnectNode(nodeID); err != nil && !errors.Is(err, localcore.ErrControlNotConnected) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case sub == "logs" && r.Method == http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = 100
		}
		writeJSON(w, http.StatusOK, eng.GetNodeStreamLogs(nodeID, limit))

	default:
		writeErr(w, http.StatusNotFound, "unknown node endpoint")
	}
}
