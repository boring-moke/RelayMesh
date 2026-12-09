package nodecore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/relaymesh/relaymesh/internal/agent"
	"github.com/relaymesh/relaymesh/internal/service"
	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	"github.com/relaymesh/relaymesh/pkg/crypto"
)

// NodeEventListener receives live JSON telemetry on Android (Kotlin) / iOS (Swift)
// for persistent foreground notification badges and mobile UI status.
type NodeEventListener interface {
	OnStatsUpdated(statsJSON string)
}

// ScreenCaptureHook allows native Android/iOS host apps to toggle platform screen capture
// (MediaProjection / ReplayKit) when requested from the mobile UI.
type ScreenCaptureHook interface {
	RequestScreenCapture(enable bool)
}

type mobileFrame struct {
	jpeg   []byte
	width  int
	height int
	at     time.Time
}

// NodeCore embeds the pure-Go Node Agent tunnel, rotating passcode guard, and zero-trust application ACL
// strictly for mobile Node clients (Android Foreground Service / iOS App & NetworkExtension).
// Completely separated from Master / Relay code.
type NodeCore struct {
	mu           sync.Mutex
	started      bool
	dataDir      string
	configPath   string
	webAssetsDir string
	bridgeAddr   string
	sessionToken string

	osOverride       string
	archOverride     string
	hostnameOverride string

	cfg         service.PersistentConfig
	activeAgent *agent.Agent
	agentCancel context.CancelFunc
	agentDone   chan struct{}

	runCtx    context.Context
	runCancel context.CancelFunc
	httpSrv   *http.Server

	listener   NodeEventListener
	screenHook ScreenCaptureHook

	screenCaptureActive atomic.Bool
	frameMu             sync.RWMutex
	latestFrame         *mobileFrame

	wsMu      sync.Mutex
	wsClients map[*nodeWSClient]struct{}
}

type nodeWSClient struct {
	conn *websocket.Conn
	send chan []byte
}

// NewNodeCore creates a new mobile NodeCore runtime instance.
func NewNodeCore() *NodeCore {
	return &NodeCore{
		wsClients: make(map[*nodeWSClient]struct{}),
	}
}

// Version returns the official RelayMesh build version string.
func (e *NodeCore) Version() string {
	return buildinfo.Version
}

// ConfigurePlatform sets native mobile OS, CPU architecture, and human-friendly device model name.
func (e *NodeCore) ConfigurePlatform(osName string, archName string, deviceModel string) {
	e.mu.Lock()
	e.osOverride = strings.ToLower(strings.TrimSpace(osName))
	e.archOverride = strings.ToLower(strings.TrimSpace(archName))
	e.hostnameOverride = strings.TrimSpace(deviceModel)
	e.mu.Unlock()
}

// SetEventListener attaches an optional native Android/iOS callback for live status notifications.
func (e *NodeCore) SetEventListener(l NodeEventListener) {
	e.mu.Lock()
	e.listener = l
	e.mu.Unlock()
}

// SetScreenCaptureHook registers a native callback to start/stop Android MediaProjection or iOS ReplayKit.
func (e *NodeCore) SetScreenCaptureHook(h ScreenCaptureHook) {
	e.mu.Lock()
	e.screenHook = h
	e.mu.Unlock()
}

// Start boots the authenticated loopback HTTP/WebSocket bridge for the Node mobile UI
// and loads persisted node-config.json from dataDir.
func (e *NodeCore) Start(dataDir string, webAssetsDir string) (string, error) {
	e.mu.Lock()
	if e.started {
		url := "http://" + e.bridgeAddr
		e.mu.Unlock()
		return url, nil
	}
	osOver := e.osOverride
	hostOver := e.hostnameOverride
	e.mu.Unlock()

	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		return "", errors.New("nodecore: dataDir is required")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", fmt.Errorf("nodecore: create dataDir: %w", err)
	}

	cfgPath := filepath.Join(dataDir, "node-config.json")
	cfg, err := service.LoadConfig(cfgPath)
	if err != nil {
		cfg = service.DefaultConfig()
		if hostOver != "" {
			cfg.NodeName = hostOver
		}
		if osOver != "" {
			cfg.Tags = []string{osOver, "mobile"}
		}
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("nodecore: listen loopback bridge: %w", err)
	}

	runCtx, runCancel := context.WithCancel(context.Background())
	sessionToken := "rmn_" + crypto.GenerateRandomToken(24)

	e.mu.Lock()
	e.started = true
	e.dataDir = dataDir
	e.configPath = cfgPath
	e.webAssetsDir = strings.TrimSpace(webAssetsDir)
	e.bridgeAddr = ln.Addr().String()
	e.sessionToken = sessionToken
	e.cfg = cfg
	e.runCtx = runCtx
	e.runCancel = runCancel
	e.mu.Unlock()

	srv := &http.Server{
		Handler:           e.buildHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	e.mu.Lock()
	e.httpSrv = srv
	e.mu.Unlock()

	go func() {
		_ = srv.Serve(ln)
	}()

	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				e.emitAll()
			}
		}
	}()

	if cfg.AutoConnectOnLaunch && strings.TrimSpace(cfg.RelayAddr) != "" {
		_ = e.StartTunnel()
	}

	return "http://" + e.bridgeAddr, nil
}

// Stop stops the active Node tunnel, shuts down the loopback HTTP bridge, and releases all resources.
func (e *NodeCore) Stop() {
	_ = e.StopTunnel()

	e.mu.Lock()
	if !e.started {
		e.mu.Unlock()
		return
	}
	e.started = false
	cancel := e.runCancel
	srv := e.httpSrv
	e.runCancel = nil
	e.httpSrv = nil
	e.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	e.closeAllWS()
	if srv != nil {
		ctx, c := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		c()
	}
}

// BridgeURL returns the loopback HTTP base URL for WebView loading.
func (e *NodeCore) BridgeURL() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridgeAddr == "" {
		return ""
	}
	return "http://" + e.bridgeAddr
}

// SessionToken returns the per-launch loopback authentication token.
func (e *NodeCore) SessionToken() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sessionToken
}

// StartTunnel starts the reverse TLS 1.3 + Yamux Node tunnel using persisted config.
func (e *NodeCore) StartTunnel() error {
	e.mu.Lock()
	if e.activeAgent != nil {
		e.mu.Unlock()
		return nil
	}
	cfg := e.cfg.Normalize()
	if cfg.RelayAddr == "" {
		e.mu.Unlock()
		return errors.New("请先填写中继服务器地址或导入加入链接")
	}
	osOver := e.osOverride
	archOver := e.archOverride
	hostOver := e.hostnameOverride
	cfgPath := e.configPath
	e.mu.Unlock()

	if cfgPath != "" {
		_, _ = service.SaveConfig(cfgPath, cfg)
	}

	agentCfg := cfg.ToAgentConfig()
	agentCfg.OSOverride = osOver
	agentCfg.ArchOverride = archOver
	agentCfg.HostnameOverride = hostOver
	if agentCfg.NodeName == "" && hostOver != "" {
		agentCfg.NodeName = hostOver
	}

	ag := agent.New(agentCfg)
	ag.SetExternalScreenProvider(e.provideMobileScreenFrame)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	e.mu.Lock()
	e.activeAgent = ag
	e.agentCancel = cancel
	e.agentDone = done
	e.mu.Unlock()

	go func() {
		defer close(done)
		_ = ag.Run(ctx)
	}()

	e.emitAll()
	return nil
}

// StopTunnel gracefully closes the active Node tunnel.
func (e *NodeCore) StopTunnel() error {
	e.mu.Lock()
	ag := e.activeAgent
	cancel := e.agentCancel
	done := e.agentDone
	e.activeAgent = nil
	e.agentCancel = nil
	e.agentDone = nil
	e.mu.Unlock()

	if ag != nil {
		ag.Stop()
	}
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	e.emitAll()
	return nil
}

// RestartTunnel restarts the Node tunnel cleanly.
func (e *NodeCore) RestartTunnel() error {
	_ = e.StopTunnel()
	return e.StartTunnel()
}

// SaveConfigJSON persists a JSON PersistentConfig and hot-reloads AppPolicies if running.
func (e *NodeCore) SaveConfigJSON(cfgJSON string) (string, error) {
	var next service.PersistentConfig
	if err := json.Unmarshal([]byte(cfgJSON), &next); err != nil {
		return "", fmt.Errorf("invalid config json: %w", err)
	}
	saved, err := e.saveConfig(next)
	if err != nil {
		return "", err
	}
	raw, _ := json.Marshal(saved)
	return string(raw), nil
}

// ImportQuickJoin parses a relaymesh:// URI, CLI command, or JSON snippet and persists it.
func (e *NodeCore) ImportQuickJoin(raw string) (string, error) {
	e.mu.Lock()
	base := e.cfg
	e.mu.Unlock()
	parsed, err := service.ParseQuickJoin(raw, base)
	if err != nil {
		return "", err
	}
	saved, err := e.saveConfig(parsed)
	if err != nil {
		return "", err
	}
	out, _ := json.Marshal(saved)
	return string(out), nil
}

// SetAppPolicy toggles allow/deny for a specific application service ID with instant live hot-reload & teardown.
func (e *NodeCore) SetAppPolicy(appID string, allowed bool) (string, error) {
	id := strings.ToLower(strings.TrimSpace(appID))
	if id == "" {
		return "", errors.New("应用 ID 不能为空")
	}
	e.mu.Lock()
	next := e.cfg
	policies := make(map[string]bool, len(next.AppPolicies)+1)
	for k, v := range next.AppPolicies {
		policies[k] = v
	}
	policies[id] = allowed
	next.AppPolicies = policies
	e.mu.Unlock()

	saved, err := e.saveConfig(next)
	if err != nil {
		return "", err
	}
	raw, _ := json.Marshal(saved)
	return string(raw), nil
}

// RegenerateDeviceCode rotates the permanent exclusive Device Code manually.
func (e *NodeCore) RegenerateDeviceCode() (string, error) {
	e.mu.Lock()
	next := e.cfg
	next.DeviceCode = appcatalog.GenerateDeviceCode()
	ag := e.activeAgent
	e.mu.Unlock()

	saved, err := e.saveConfig(next)
	if err != nil {
		return "", err
	}
	if ag != nil {
		ag.UpdateDeviceCode(saved.DeviceCode)
	}
	e.emitAll()
	raw, _ := json.Marshal(saved)
	return string(raw), nil
}

// RotateRemotePasscode rotates the ephemeral remote control passcode immediately.
func (e *NodeCore) RotateRemotePasscode() (string, error) {
	e.mu.Lock()
	ag := e.activeAgent
	cfg := e.cfg
	e.mu.Unlock()
	if ag != nil {
		ag.RotateRemotePasscode("移动端手动刷新动态连接密钥")
	}
	e.emitAll()
	raw, _ := json.Marshal(cfg)
	return string(raw), nil
}

// SetRemotePasscodePolicy updates the mandatory automatic passcode refresh policy.
func (e *NodeCore) SetRemotePasscodePolicy(policy string) (string, error) {
	e.mu.Lock()
	next := e.cfg
	next.RemotePasscodePolicy = appcatalog.NormalizePasscodePolicy(policy)
	ag := e.activeAgent
	e.mu.Unlock()

	saved, err := e.saveConfig(next)
	if err != nil {
		return "", err
	}
	if ag != nil {
		ag.UpdatePasscodePolicy(saved.RemotePasscodePolicy)
	}
	e.emitAll()
	raw, _ := json.Marshal(saved)
	return string(raw), nil
}

// DisconnectAllRemoteSessions immediately severs all active remote desktop/shell connections safely.
func (e *NodeCore) DisconnectAllRemoteSessions() int {
	e.mu.Lock()
	ag := e.activeAgent
	e.mu.Unlock()
	if ag == nil {
		return 0
	}
	closed := ag.DisconnectAllRemoteSessions("移动端节点执行了紧急切断，所有远程控制连接已安全终止")
	e.emitAll()
	return closed
}

// PushScreenFrame feeds a JPEG frame captured by Android MediaProjection or iOS ReplayKit
// into the live builtin-remote-desktop stream when authorized by the Node user.
func (e *NodeCore) PushScreenFrame(jpegBytes []byte, width int, height int) {
	if len(jpegBytes) == 0 {
		return
	}
	cp := make([]byte, len(jpegBytes))
	copy(cp, jpegBytes)
	e.frameMu.Lock()
	e.latestFrame = &mobileFrame{
		jpeg:   cp,
		width:  width,
		height: height,
		at:     time.Now(),
	}
	e.frameMu.Unlock()
	e.screenCaptureActive.Store(true)
}

// SetScreenCaptureActive updates whether platform native screen capture is currently running.
func (e *NodeCore) SetScreenCaptureActive(active bool) {
	e.screenCaptureActive.Store(active)
	if !active {
		e.frameMu.Lock()
		e.latestFrame = nil
		e.frameMu.Unlock()
	}
	e.emitAll()
}

// IsScreenCaptureActive reports whether native mobile screen capture is active.
func (e *NodeCore) IsScreenCaptureActive() bool {
	return e.screenCaptureActive.Load()
}

// StatusJSON returns the current AgentStats serialized as JSON for native notifications/UI.
func (e *NodeCore) StatusJSON() string {
	raw, _ := json.Marshal(e.getStats())
	return string(raw)
}

func (e *NodeCore) provideMobileScreenFrame() ([]byte, int, int, error) {
	e.frameMu.RLock()
	f := e.latestFrame
	e.frameMu.RUnlock()
	if f == nil || time.Since(f.at) > 15*time.Second {
		e.mu.Lock()
		osName := e.osOverride
		e.mu.Unlock()
		if osName == "" {
			osName = runtime.GOOS
		}
		if osName == "ios" {
			return nil, 0, 0, errors.New("等待 iPhone/iPad 开启「屏幕广播 (ReplayKit)」推送实时画面")
		}
		return nil, 0, 0, errors.New("等待手机端授权开启「屏幕共享 (MediaProjection)」以推送实时画面")
	}
	return f.jpeg, f.width, f.height, nil
}

func (e *NodeCore) saveConfig(next service.PersistentConfig) (service.PersistentConfig, error) {
	e.mu.Lock()
	if next.AppPolicies == nil && len(e.cfg.AppPolicies) > 0 {
		cp := make(map[string]bool, len(e.cfg.AppPolicies))
		for k, v := range e.cfg.AppPolicies {
			cp[k] = v
		}
		next.AppPolicies = cp
	}
	if strings.TrimSpace(next.DeviceCode) == "" && e.cfg.DeviceCode != "" {
		next.DeviceCode = e.cfg.DeviceCode
	}
	if strings.TrimSpace(next.RemotePasscodePolicy) == "" && e.cfg.RemotePasscodePolicy != "" {
		next.RemotePasscodePolicy = e.cfg.RemotePasscodePolicy
	}
	cfgPath := e.configPath
	ag := e.activeAgent
	e.mu.Unlock()

	saved := next.Normalize()
	if cfgPath != "" {
		var err error
		saved, err = service.SaveConfig(cfgPath, saved)
		if err != nil {
			return service.PersistentConfig{}, err
		}
	}

	e.mu.Lock()
	e.cfg = saved
	e.mu.Unlock()

	if ag != nil {
		ag.UpdateAppPolicies(saved.AppPolicies)
		ag.UpdateDeviceCode(saved.DeviceCode)
		ag.UpdatePasscodePolicy(saved.RemotePasscodePolicy)
	}
	e.emitAll()
	return saved, nil
}

func (e *NodeCore) getStats() agent.AgentStats {
	e.mu.Lock()
	ag := e.activeAgent
	cfg := e.cfg
	osOver := e.osOverride
	archOver := e.archOverride
	hostOver := e.hostnameOverride
	e.mu.Unlock()

	if ag != nil {
		return ag.Stats()
	}

	sys := agent.CollectSystemInfo()
	if osOver != "" {
		sys.OS = osOver
	}
	if archOver != "" {
		sys.Arch = archOver
	}
	if hostOver != "" {
		sys.Hostname = hostOver
	}
	builtin := appcatalog.BuiltinApps()
	policies := make(map[string]bool, len(cfg.AppPolicies))
	for k, v := range cfg.AppPolicies {
		policies[k] = v
	}
	return agent.AgentStats{
		State:                agent.StateStopped,
		Connected:            false,
		NodeID:               cfg.NodeID,
		NodeName:             cfg.NodeName,
		DeviceCode:           cfg.DeviceCode,
		RemotePasscodePolicy: appcatalog.NormalizePasscodePolicy(cfg.RemotePasscodePolicy),
		Region:               cfg.Region,
		RelayAddr:            cfg.RelayAddr,
		TLSMode:              cfg.ToAgentConfig().TLSMode(),
		OS:                   sys.OS,
		Arch:                 sys.Arch,
		Hostname:             sys.Hostname,
		Version:              buildinfo.Version,
		AppCatalog:           builtin,
		AppPolicies:          policies,
		AllowedApps:          appcatalog.AllowedAppIDs(builtin, policies),
	}
}

func (e *NodeCore) getLogs(limit int) []agent.LogEntry {
	e.mu.Lock()
	ag := e.activeAgent
	e.mu.Unlock()
	if ag == nil {
		return []agent.LogEntry{}
	}
	return ag.RecentLogs(limit)
}

func (e *NodeCore) getMobileServiceStatus() map[string]any {
	e.mu.Lock()
	running := e.activeAgent != nil
	osName := e.osOverride
	cfgPath := e.configPath
	e.mu.Unlock()
	if osName == "" {
		osName = runtime.GOOS
	}
	mode := "stopped"
	if running {
		mode = "mobile-service"
	}
	detail := "移动端后台保活服务已就绪"
	if osName == "android" {
		detail = "Android 前台常驻服务 (Foreground Service) 独立托管隧道，切换应用或划掉界面不中断连接"
	} else if osName == "ios" {
		detail = "iPhone / iPad 独立节点引擎，支持后台保活与 NetworkExtension 扩展"
	}
	return map[string]any{
		"supported":           true,
		"platform":            osName,
		"serviceName":         "RelayMeshNodeMobile",
		"installed":           true,
		"running":             running,
		"standaloneRunning":   running,
		"standalonePid":       os.Getpid(),
		"mode":                mode,
		"autoStart":           e.cfg.AutoConnectOnLaunch,
		"userAutoStart":       e.cfg.AutoConnectOnLaunch,
		"elevated":            false,
		"configPath":          cfgPath,
		"logPath":             "",
		"executablePath":      "mobile-core",
		"serviceBinaryFound":  true,
		"uiBinaryPath":        "mobile-ui",
		"screenCaptureActive": e.screenCaptureActive.Load(),
		"detail":              detail,
	}
}

func (e *NodeCore) emitAll() {
	stats := e.getStats()
	e.broadcastEvent("agent:stats", stats)
	e.broadcastEvent("agent:logs", e.getLogs(120))
	e.broadcastEvent("service:status", e.getMobileServiceStatus())

	e.mu.Lock()
	l := e.listener
	e.mu.Unlock()
	if l != nil {
		if raw, err := json.Marshal(stats); err == nil {
			l.OnStatsUpdated(string(raw))
		}
	}
}
