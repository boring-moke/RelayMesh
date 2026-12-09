package localcore

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	rmcrypto "github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

// AppTunnelInfo describes an active local loopback TCP port tunnel forwarded to an authorized Exit app.
type AppTunnelInfo struct {
	ID           string `json:"id"`
	NodeID       string `json:"nodeId"`
	NodeName     string `json:"nodeName"`
	AppID        string `json:"appId"`
	AppName      string `json:"appName"`
	LocalAddr    string `json:"localAddr"`
	LocalPort    int    `json:"localPort"`
	TargetPort   int    `json:"targetPort"`
	ProtocolHint string `json:"protocolHint"`
	ActiveConns  int32  `json:"activeConns"`
	TotalConns   int64  `json:"totalConns"`
	CreatedAt    int64  `json:"createdAt"`
}

// RemoteSessionInfo describes an interactive WebSocket-bridged built-in Remote Desktop or Remote Shell session.
type RemoteSessionInfo struct {
	ID         string `json:"id"`
	NodeID     string `json:"nodeId"`
	NodeName   string `json:"nodeName"`
	DeviceCode string `json:"deviceCode,omitempty"`
	AppID      string `json:"appId"`
	AppName    string `json:"appName"`
	Kind       string `json:"kind"` // "remote-desktop" | "remote-shell"
	WSURL      string `json:"wsUrl"`
	CreatedAt  int64  `json:"createdAt"`
}

type activeAppTunnel struct {
	info        AppTunnelInfo
	app         appcatalog.AppService
	ln          net.Listener
	cancel      context.CancelFunc
	activeConns atomic.Int32
	totalConns  atomic.Int64
}

type activeRemoteSession struct {
	info      RemoteSessionInfo
	token     string
	createdAt time.Time
	claimed   atomic.Bool
	yamuxConn net.Conn
	closeOnce sync.Once
	closed    atomic.Bool
}

func (s *activeRemoteSession) close() {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		if s.yamuxConn != nil {
			_ = s.yamuxConn.Close()
		}
	})
}

type appTunnelManager struct {
	engine *Engine

	mu      sync.RWMutex
	tunnels map[string]*activeAppTunnel

	wsMu       sync.Mutex
	wsStarted  bool
	wsAddr     string
	wsSrv      *http.Server
	wsLn       net.Listener
	sessions   map[string]*activeRemoteSession
	wsUpgrader websocket.Upgrader
}

func newAppTunnelManager(engine *Engine) *appTunnelManager {
	return &appTunnelManager{
		engine:   engine,
		tunnels:  make(map[string]*activeAppTunnel),
		sessions: make(map[string]*activeRemoteSession),
		wsUpgrader: websocket.Upgrader{
			ReadBufferSize:  64 * 1024,
			WriteBufferSize: 256 * 1024,
			CheckOrigin: func(r *http.Request) bool {
				origin := strings.ToLower(strings.TrimSpace(r.Header.Get("Origin")))
				if origin == "" || origin == "null" {
					return true
				}
				return strings.HasPrefix(origin, "http://127.0.0.1") ||
					strings.HasPrefix(origin, "http://localhost") ||
					strings.HasPrefix(origin, "http://wails.localhost") ||
					strings.HasPrefix(origin, "wails://")
			},
		},
	}
}

func (m *appTunnelManager) stopAll() {
	m.mu.Lock()
	for id, t := range m.tunnels {
		t.cancel()
		_ = t.ln.Close()
		delete(m.tunnels, id)
	}
	m.mu.Unlock()

	m.wsMu.Lock()
	for id, s := range m.sessions {
		s.close()
		delete(m.sessions, id)
	}
	srv := m.wsSrv
	ln := m.wsLn
	m.wsSrv = nil
	m.wsLn = nil
	m.wsStarted = false
	m.wsMu.Unlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
	if ln != nil {
		_ = ln.Close()
	}
}

func (m *appTunnelManager) ensureWSBridge() (string, error) {
	m.wsMu.Lock()
	defer m.wsMu.Unlock()
	if m.wsStarted && m.wsAddr != "" {
		return m.wsAddr, nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("start local remote-control ws bridge: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws/", m.handleRemoteSessionWS)
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	m.wsLn = ln
	m.wsSrv = srv
	m.wsAddr = ln.Addr().String()
	m.wsStarted = true
	go func() {
		_ = srv.Serve(ln)
	}()
	return m.wsAddr, nil
}

func (m *appTunnelManager) validateNodeAndApp(nodeIDOrCode, appID string) (protocol.NodeInfo, appcatalog.AppService, error) {
	target := strings.TrimSpace(nodeIDOrCode)
	nodePtr, err := m.engine.GetNode(target)
	if err != nil || nodePtr == nil {
		nodePtr, err = m.engine.store.FindNodeByDeviceCode(target)
	}
	if err != nil || nodePtr == nil {
		return protocol.NodeInfo{}, appcatalog.AppService{}, fmt.Errorf("未找到在线节点或设备码 %s", target)
	}
	node := *nodePtr
	if node.Status != protocol.NodeStatusOnline {
		return protocol.NodeInfo{}, appcatalog.AppService{}, fmt.Errorf("节点 %s 当前离线", node.Name)
	}
	app, ok := m.engine.catalog.GetApp(appID)
	if !ok {
		return protocol.NodeInfo{}, appcatalog.AppService{}, fmt.Errorf("未找到应用服务 %s", appID)
	}
	if !app.Enabled {
		return protocol.NodeInfo{}, appcatalog.AppService{}, fmt.Errorf("应用服务「%s」已在总控端禁用", app.Name)
	}
	// Check Node-reported consent early for clean UX (Node also enforces strictly on every stream!).
	if !appcatalog.IsAppAllowed(app, node.AppPolicies) {
		return protocol.NodeInfo{}, appcatalog.AppService{}, fmt.Errorf("远端节点「%s」尚未授权开启「%s」，请先在远端 RelayMesh Node「应用服务授权」中开启", node.Name, app.Name)
	}
	return node, app, nil
}

// OpenAppTunnel opens a dedicated local 127.0.0.1:<port> TCP listener forwarded to an authorized Exit app port.
func (m *appTunnelManager) OpenAppTunnel(nodeID, appID string, overridePort int) (AppTunnelInfo, error) {
	node, app, err := m.validateNodeAndApp(nodeID, appID)
	if err != nil {
		return AppTunnelInfo{}, err
	}
	targetPort := overridePort
	if targetPort <= 0 {
		targetPort = app.TargetPort
	}
	if targetPort <= 0 || targetPort > 65535 {
		return AppTunnelInfo{}, fmt.Errorf("应用「%s」未配置有效的目标端口", app.Name)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return AppTunnelInfo{}, fmt.Errorf("监听本地应用隧道端口失败: %w", err)
	}
	tcpAddr := ln.Addr().(*net.TCPAddr)

	baseCtx := m.engine.runCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	tCtx, cancel := context.WithCancel(baseCtx)

	id := "tun-" + uuid.NewString()[:8]
	nodeName := node.Alias
	if nodeName == "" {
		nodeName = node.Name
	}
	t := &activeAppTunnel{
		info: AppTunnelInfo{
			ID:           id,
			NodeID:       node.ID,
			NodeName:     nodeName,
			AppID:        app.ID,
			AppName:      app.Name,
			LocalAddr:    ln.Addr().String(),
			LocalPort:    tcpAddr.Port,
			TargetPort:   targetPort,
			ProtocolHint: app.ProtocolHint,
			CreatedAt:    time.Now().UnixMilli(),
		},
		app:    app,
		ln:     ln,
		cancel: cancel,
	}

	m.mu.Lock()
	m.tunnels[id] = t
	m.mu.Unlock()

	go m.serveAppTunnel(tCtx, t)
	m.engine.emitEvent("app_tunnels_changed", m.ListAppTunnels())
	return t.info, nil
}

func (m *appTunnelManager) serveAppTunnel(ctx context.Context, t *activeAppTunnel) {
	defer func() {
		_ = t.ln.Close()
		m.mu.Lock()
		delete(m.tunnels, t.info.ID)
		m.mu.Unlock()
		m.engine.emitEvent("app_tunnels_changed", m.ListAppTunnels())
	}()

	go func() {
		<-ctx.Done()
		_ = t.ln.Close()
	}()

	for {
		localConn, err := t.ln.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			remoteStream, _, dialErr := m.engine.tunnel.OpenAppStream(
				dialCtx,
				t.info.NodeID,
				t.info.AppID,
				t.app.TargetHost,
				uint16(t.info.TargetPort),
			)
			cancel()
			if dialErr != nil {
				return
			}
			defer remoteStream.Close()

			t.activeConns.Add(1)
			t.totalConns.Add(1)
			defer t.activeConns.Add(-1)

			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _ = io.Copy(remoteStream, c)
				_ = remoteStream.Close()
			}()
			_, _ = io.Copy(c, remoteStream)
			_ = c.Close()
			wg.Wait()
		}(localConn)
	}
}

func (m *appTunnelManager) CloseAppTunnel(id string) error {
	m.mu.Lock()
	t, ok := m.tunnels[id]
	if ok {
		delete(m.tunnels, id)
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	t.cancel()
	_ = t.ln.Close()
	m.engine.emitEvent("app_tunnels_changed", m.ListAppTunnels())
	return nil
}

func (m *appTunnelManager) ListAppTunnels() []AppTunnelInfo {
	m.mu.RLock()
	out := make([]AppTunnelInfo, 0, len(m.tunnels))
	for _, t := range m.tunnels {
		info := t.info
		info.ActiveConns = t.activeConns.Load()
		info.TotalConns = t.totalConns.Load()
		out = append(out, info)
	}
	m.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

// LaunchAppTunnelClient opens the native OS client for a TCP app tunnel (e.g. Windows mstsc for RDP, browser for HTTP).
func (m *appTunnelManager) LaunchAppTunnelClient(id string) error {
	m.mu.RLock()
	t, ok := m.tunnels[id]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("应用隧道 %s 不存在或已关闭", id)
	}
	addr := t.info.LocalAddr
	hint := strings.ToLower(t.info.ProtocolHint)

	switch {
	case hint == "rdp" || t.info.TargetPort == 3389:
		if runtime.GOOS == "windows" {
			return exec.Command("mstsc.exe", "/v:"+addr).Start()
		}
		if runtime.GOOS == "darwin" {
			return exec.Command("open", "rdp://"+addr).Start()
		}
		return fmt.Errorf("请使用 RDP 客户端连接 %s", addr)

	case hint == "http" || hint == "https":
		scheme := hint
		targetURL := fmt.Sprintf("%s://%s", scheme, addr)
		switch runtime.GOOS {
		case "windows":
			return exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL).Start()
		case "darwin":
			return exec.Command("open", targetURL).Start()
		default:
			return exec.Command("xdg-open", targetURL).Start()
		}

	case t.app.ClientCommand != "" && t.app.ClientCommand != "builtin-remote-desktop" && t.app.ClientCommand != "builtin-remote-shell":
		args := make([]string, 0, len(t.app.ClientArgs))
		for _, a := range t.app.ClientArgs {
			a = strings.ReplaceAll(a, "{{local_addr}}", addr)
			a = strings.ReplaceAll(a, "{{local_host}}", "127.0.0.1")
			a = strings.ReplaceAll(a, "{{local_port}}", strconv.Itoa(t.info.LocalPort))
			args = append(args, a)
		}
		return exec.Command(t.app.ClientCommand, args...).Start()

	default:
		return fmt.Errorf("隧道已就绪，请将客户端指向 %s", addr)
	}
}

// performRemoteStreamAuth completes the end-to-end HMAC-SHA256 challenge-response handshake
// over the opened Yamux remote-control stream so the Node's dynamic passcode NEVER leaves Master in plaintext.
func performRemoteStreamAuth(conn net.Conn, deviceCode, passcode, kind string) error {
	_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
	defer func() { _ = conn.SetDeadline(time.Time{}) }()

	if kind == "remote-shell" {
		var ch appcatalog.RemoteShellMsg
		if err := appcatalog.ReadLargeJSONFrame(conn, &ch); err != nil {
			return fmt.Errorf("读取远端安全挑战失败: %w", err)
		}
		if ch.Type != "auth_challenge" || ch.Nonce == "" {
			if ch.Message != "" {
				return fmt.Errorf("%s", ch.Message)
			}
			return fmt.Errorf("远端节点版本不兼容（未下发动态密钥安全挑战）")
		}
		code := appcatalog.NormalizeDeviceCode(deviceCode)
		if code == "" {
			code = appcatalog.NormalizeDeviceCode(ch.DeviceCode)
		}
		proof := appcatalog.ComputeRemoteAuthProof(code, passcode, ch.Nonce)
		if err := appcatalog.WriteLargeJSONFrame(conn, &appcatalog.RemoteShellMsg{
			Type:       "auth_response",
			DeviceCode: code,
			AuthProof:  proof,
		}); err != nil {
			return fmt.Errorf("发送密钥校验凭证失败: %w", err)
		}
		var res appcatalog.RemoteShellMsg
		if err := appcatalog.ReadLargeJSONFrame(conn, &res); err != nil {
			return fmt.Errorf("读取远端鉴权结果失败: %w", err)
		}
		if res.Type != "auth_ok" {
			msg := strings.TrimSpace(res.Message)
			if msg == "" {
				msg = strings.TrimSpace(res.Reason)
			}
			if msg == "" {
				msg = "设备码或动态连接密钥校验未通过"
			}
			return fmt.Errorf("%s", msg)
		}
		return nil
	}

	var ch appcatalog.RemoteDesktopMsg
	if err := appcatalog.ReadLargeJSONFrame(conn, &ch); err != nil {
		return fmt.Errorf("读取远端安全挑战失败: %w", err)
	}
	if ch.Type != "auth_challenge" || ch.Nonce == "" {
		if ch.Message != "" {
			return fmt.Errorf("%s", ch.Message)
		}
		return fmt.Errorf("远端节点版本不兼容（未下发动态密钥安全挑战）")
	}
	code := appcatalog.NormalizeDeviceCode(deviceCode)
	if code == "" {
		code = appcatalog.NormalizeDeviceCode(ch.DeviceCode)
	}
	proof := appcatalog.ComputeRemoteAuthProof(code, passcode, ch.Nonce)
	if err := appcatalog.WriteLargeJSONFrame(conn, &appcatalog.RemoteDesktopMsg{
		Type:       "auth_response",
		DeviceCode: code,
		AuthProof:  proof,
	}); err != nil {
		return fmt.Errorf("发送密钥校验凭证失败: %w", err)
	}
	var res appcatalog.RemoteDesktopMsg
	if err := appcatalog.ReadLargeJSONFrame(conn, &res); err != nil {
		return fmt.Errorf("读取远端鉴权结果失败: %w", err)
	}
	if res.Type != "auth_ok" {
		msg := strings.TrimSpace(res.Message)
		if msg == "" {
			msg = strings.TrimSpace(res.Reason)
		}
		if msg == "" {
			msg = "设备码或动态连接密钥校验未通过"
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

// OpenInteractiveRemoteSession opens a built-in Remote Desktop Control or Remote Shell session over Yamux,
// enforces end-to-end Device Code + Rotating Passcode HMAC-SHA256 verification,
// and exposes a loopback authenticated single-use WebSocket URL for the Master Console UI.
func (m *appTunnelManager) OpenInteractiveRemoteSession(target, deviceCode, passcode, appID, kind string) (RemoteSessionInfo, error) {
	normPass := appcatalog.NormalizeRemotePasscode(passcode)
	if len(normPass) < 6 {
		return RemoteSessionInfo{}, fmt.Errorf("请输入远端节点的动态连接密钥（至少 6 位）")
	}

	lookup := strings.TrimSpace(target)
	if lookup == "" {
		lookup = strings.TrimSpace(deviceCode)
	}
	node, app, err := m.validateNodeAndApp(lookup, appID)
	if err != nil {
		return RemoteSessionInfo{}, err
	}

	effectiveCode := appcatalog.NormalizeDeviceCode(deviceCode)
	if effectiveCode == "" {
		effectiveCode = appcatalog.NormalizeDeviceCode(node.DeviceCode)
	}
	if len(effectiveCode) < 6 {
		return RemoteSessionInfo{}, fmt.Errorf("请输入远端节点的 9 位专属设备码")
	}

	wsAddr, err := m.ensureWSBridge()
	if err != nil {
		return RemoteSessionInfo{}, err
	}

	dialCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Port 0 selects the built-in zero-config screen/input or command shell protocol on the Node service.
	streamConn, _, err := m.engine.tunnel.OpenAppStream(dialCtx, node.ID, app.ID, "", 0)
	if err != nil {
		return RemoteSessionInfo{}, err
	}

	// Mandatory end-to-end HMAC-SHA256 verification against Node's Device Code + Rotating Passcode.
	if authErr := performRemoteStreamAuth(streamConn, effectiveCode, normPass, kind); authErr != nil {
		_ = streamConn.Close()
		return RemoteSessionInfo{}, authErr
	}

	id := "rs-" + uuid.NewString()[:8]
	tok := rmcrypto.GenerateRandomToken(24)
	nodeName := node.Alias
	if nodeName == "" {
		nodeName = node.Name
	}

	sess := &activeRemoteSession{
		info: RemoteSessionInfo{
			ID:         id,
			NodeID:     node.ID,
			NodeName:   nodeName,
			DeviceCode: node.DeviceCode,
			AppID:      app.ID,
			AppName:    app.Name,
			Kind:       kind,
			WSURL:      fmt.Sprintf("ws://%s/ws/%s?token=%s", wsAddr, id, tok),
			CreatedAt:  time.Now().UnixMilli(),
		},
		token:     tok,
		createdAt: time.Now(),
		yamuxConn: streamConn,
	}

	m.wsMu.Lock()
	if len(m.sessions) >= 16 {
		m.wsMu.Unlock()
		sess.close()
		return RemoteSessionInfo{}, fmt.Errorf("已达到同时远程控制会话上限 (16)，请先关闭闲置会话")
	}
	m.sessions[id] = sess
	m.wsMu.Unlock()

	return sess.info, nil
}

func (m *appTunnelManager) CloseRemoteSession(id string) {
	m.wsMu.Lock()
	sess, ok := m.sessions[id]
	if ok {
		delete(m.sessions, id)
	}
	m.wsMu.Unlock()
	if ok && sess != nil {
		sess.close()
	}
}

func (m *appTunnelManager) ListRemoteSessions() []RemoteSessionInfo {
	m.wsMu.Lock()
	defer m.wsMu.Unlock()
	out := make([]RemoteSessionInfo, 0, len(m.sessions))
	for _, s := range m.sessions {
		if !s.closed.Load() {
			out = append(out, s.info)
		}
	}
	return out
}

func (m *appTunnelManager) handleRemoteSessionWS(w http.ResponseWriter, r *http.Request) {
	// Strict loopback enforcement beyond 127.0.0.1 bind (defeats lateral LAN access).
	remoteHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteHost = r.RemoteAddr
	}
	if ip := net.ParseIP(remoteHost); ip == nil || !ip.IsLoopback() {
		http.Error(w, "loopback access only", http.StatusForbidden)
		return
	}

	id := strings.TrimPrefix(r.URL.Path, "/ws/")
	tok := strings.TrimSpace(r.URL.Query().Get("token"))
	if tok == "" {
		tok = strings.TrimSpace(r.Header.Get("X-RelayMesh-Session-Token"))
	}

	m.wsMu.Lock()
	sess, ok := m.sessions[id]
	m.wsMu.Unlock()
	if !ok || sess == nil || !rmcrypto.ConstantTimeTokenMatch(tok, sess.token) {
		http.Error(w, "unauthorized or session not found", http.StatusUnauthorized)
		return
	}
	// Single-use 45s ticket claim prevents URL sniffing or session replay.
	if time.Since(sess.createdAt) > 45*time.Second || !sess.claimed.CompareAndSwap(false, true) {
		http.Error(w, "session ticket expired or already claimed", http.StatusUnauthorized)
		return
	}

	ws, err := m.wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		m.CloseRemoteSession(id)
		return
	}
	defer func() {
		_ = ws.Close()
		m.CloseRemoteSession(id)
	}()

	var wg sync.WaitGroup
	wg.Add(1)

	// Yamux Exit stream -> Master UI WebSocket
	go func() {
		defer wg.Done()
		defer ws.Close()
		for {
			var raw json.RawMessage
			if err := appcatalog.ReadLargeJSONFrame(sess.yamuxConn, &raw); err != nil {
				return
			}
			_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := ws.WriteMessage(websocket.TextMessage, raw); err != nil {
				return
			}
		}
	}()

	// Master UI WebSocket -> Yamux Exit stream (30-min idle protection)
	ws.SetReadLimit(appcatalog.MaxRemoteFrameBytes)
	for {
		_ = ws.SetReadDeadline(time.Now().Add(30 * time.Minute))
		_, data, err := ws.ReadMessage()
		if err != nil {
			break
		}
		var raw json.RawMessage = data
		if err := appcatalog.WriteLargeJSONFrame(sess.yamuxConn, &raw); err != nil {
			break
		}
	}

	sess.close()
	wg.Wait()
}

// =========================================================================
// Engine App Tunnel & Remote Control Methods
// =========================================================================

func (e *Engine) OpenAppTunnel(nodeID, appID string, overridePort int) (AppTunnelInfo, error) {
	return e.appTunnels.OpenAppTunnel(nodeID, appID, overridePort)
}

func (e *Engine) CloseAppTunnel(id string) error {
	return e.appTunnels.CloseAppTunnel(id)
}

func (e *Engine) ListAppTunnels() []AppTunnelInfo {
	return e.appTunnels.ListAppTunnels()
}

func (e *Engine) LaunchAppTunnelClient(id string) error {
	return e.appTunnels.LaunchAppTunnelClient(id)
}

func (e *Engine) FindNodeByDeviceCode(code string) (*protocol.NodeInfo, error) {
	return e.store.FindNodeByDeviceCode(code)
}

func (e *Engine) OpenRemoteDesktopSession(target, deviceCode, passcode string) (RemoteSessionInfo, error) {
	return e.appTunnels.OpenInteractiveRemoteSession(target, deviceCode, passcode, appcatalog.AppBuiltinRemoteDesk, "remote-desktop")
}

func (e *Engine) OpenRemoteShellSession(target, deviceCode, passcode string) (RemoteSessionInfo, error) {
	return e.appTunnels.OpenInteractiveRemoteSession(target, deviceCode, passcode, appcatalog.AppBuiltinRemoteCmd, "remote-shell")
}

func (e *Engine) CloseRemoteSession(id string) {
	e.appTunnels.CloseRemoteSession(id)
}

func (e *Engine) ListRemoteSessions() []RemoteSessionInfo {
	return e.appTunnels.ListRemoteSessions()
}
