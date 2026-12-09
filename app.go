package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/relaymesh/relaymesh/internal/appruntime"
	"github.com/relaymesh/relaymesh/internal/browser"
	"github.com/relaymesh/relaymesh/internal/extensions"
	"github.com/relaymesh/relaymesh/internal/localcore"
	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	"github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

// App is the native Wails v2 controller bridging LocalCore, Isolated Browser/AppRuntime,
// and the Local Control & Extension Platform (zero demo/simulator bloat).
type App struct {
	ctx        context.Context
	runCtx     context.Context
	runCancel  context.CancelFunc
	dataDir    string
	engine     *localcore.Engine
	runtimeMgr *appruntime.RuntimeManager
	apiSrv     *extensions.APIServer
	extAPIPort int

	unsubEngine func()
	unsubExtBus func()
}

// NewApp constructs the RelayMesh desktop application container.
func NewApp() *App {
	return &App{}
}

func resolveDataDir() string {
	if env := strings.TrimSpace(os.Getenv("RELAYMESH_DATA_DIR")); env != "" {
		return env
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		return filepath.Join(".", ".relaymesh")
	}
	return filepath.Join(cfgDir, "RelayMesh")
}

func (a *App) loadSavedRelayConfig() protocol.RelayConnectionConfig {
	cfg := protocol.RelayConnectionConfig{
		TunnelAddr:         strings.TrimSpace(os.Getenv("RELAYMESH_RELAY_TUNNEL")),
		ControlAddr:        strings.TrimSpace(os.Getenv("RELAYMESH_RELAY_CONTROL")),
		Token:              strings.TrimSpace(os.Getenv("RELAYMESH_TOKEN")),
		PinnedSHA256:       crypto.NormalizeFingerprint(os.Getenv("RELAYMESH_PIN_SHA256")),
		InsecureSkipVerify: strings.EqualFold(strings.TrimSpace(os.Getenv("RELAYMESH_INSECURE")), "true") || os.Getenv("RELAYMESH_INSECURE") == "1",
	}
	if cfg.TunnelAddr != "" {
		if cfg.ControlAddr == "" {
			cfg.ControlAddr = cfg.TunnelAddr
		}
		return cfg
	}

	raw, err := os.ReadFile(filepath.Join(a.dataDir, "relay.json"))
	if err != nil {
		return cfg
	}
	// Strip UTF-8 BOM if edited externally on Windows.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	_ = json.Unmarshal(raw, &cfg)
	cfg.TunnelAddr = strings.TrimSpace(cfg.TunnelAddr)
	cfg.ControlAddr = strings.TrimSpace(cfg.ControlAddr)
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.PinnedSHA256 = crypto.NormalizeFingerprint(cfg.PinnedSHA256)
	if cfg.TunnelAddr != "" && cfg.ControlAddr == "" {
		cfg.ControlAddr = cfg.TunnelAddr
	}
	return cfg
}

func (a *App) saveRelayConfig(cfg protocol.RelayConnectionConfig) {
	if a.dataDir == "" {
		return
	}
	cfg.TunnelAddr = strings.TrimSpace(cfg.TunnelAddr)
	cfg.ControlAddr = strings.TrimSpace(cfg.ControlAddr)
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.PinnedSHA256 = crypto.NormalizeFingerprint(cfg.PinnedSHA256)
	if cfg.TunnelAddr != "" && cfg.ControlAddr == "" {
		cfg.ControlAddr = cfg.TunnelAddr
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(a.dataDir, "relay.json"), data, 0o600)
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.runCtx, a.runCancel = context.WithCancel(context.Background())
	a.dataDir = resolveDataDir()
	_ = os.MkdirAll(a.dataDir, 0o755)

	savedRelay := a.loadSavedRelayConfig()

	// 1. Initialize Local Core Engine (Dual-Mode Proxy Gateway + Encrypted TLS 1.3 Tunnel Client)
	engine, err := localcore.NewEngine(localcore.Config{
		DataDir:            a.dataDir,
		UnifiedProxyPort:   1080,
		DedicatedPortStart: 20001,
		DedicatedPortEnd:   29999,
		RelayTunnelAddr:    savedRelay.TunnelAddr,
		RelayControlAddr:   savedRelay.ControlAddr,
		AuthToken:          savedRelay.Token,
		PinnedCertSHA256:   savedRelay.PinnedSHA256,
		InsecureTLS:        savedRelay.InsecureSkipVerify,
	})
	if err != nil {
		log.Printf("RelayMesh: init localcore failed: %v", err)
		return
	}
	a.engine = engine

	// Subscribe BEFORE engine.Start so initial snapshots/upserts are never missed.
	a.unsubEngine = engine.SubscribeEvents(func(eventType string, payload any) {
		switch eventType {
		case "snapshot":
			a.emitWails("nodes:snapshot", payload)
		case "metrics_batch":
			a.emitWails("nodes:metrics_batch", payload)
		case "node_upsert":
			a.emitWails("nodes:upsert", payload)
			if node, ok := payload.(protocol.NodeInfo); ok && a.apiSrv != nil {
				evType := extensions.EventNodeOnline
				if node.Status != protocol.NodeStatusOnline {
					evType = extensions.EventNodeOffline
				}
				a.apiSrv.EventBus().Publish(evType, node.ID, "localcore", map[string]any{
					"name":   node.Name,
					"exitIp": node.ExitIP,
					"status": node.Status,
					"os":     node.OS,
					"arch":   node.Arch,
				})
			}
		case "node_remove":
			if m, ok := payload.(map[string]string); ok {
				a.emitWails("nodes:remove", map[string]string{"id": m["nodeId"]})
				if a.apiSrv != nil {
					a.apiSrv.EventBus().Publish(extensions.EventNodeOffline, m["nodeId"], "localcore", nil)
				}
			}
		case "stream_log":
			a.emitWails("streams:log", payload)
		case "catalog_updated":
			a.emitWails("catalog:updated", payload)
		case "app_tunnels_changed":
			a.emitWails("apptunnels:changed", payload)
		case "relay_status", "kill_switch":
			a.emitWails("cluster:stats", a.GetClusterStats())
		}
	})

	if err := engine.Start(a.runCtx); err != nil {
		log.Printf("RelayMesh: start localcore failed: %v", err)
		return
	}

	// 2. Initialize Multi-App & Isolated Browser Runtime Manager
	rm, err := appruntime.NewRuntimeManager(a.dataDir, nil)
	if err != nil {
		log.Printf("RelayMesh: init appruntime failed: %v", err)
		return
	}
	rm.OnInstancesChanged = func(instances []appruntime.AppInstance) {
		a.syncAllBoundCounts(instances)
		a.emitWails("instances:changed", instances)
	}
	rm.OnInstanceLaunched = func(inst appruntime.AppInstance) {
		if a.apiSrv != nil {
			a.apiSrv.EventBus().Publish(extensions.EventAppLaunched, inst.NodeID, "appruntime", map[string]any{
				"instanceId": inst.InstanceID,
				"appId":      inst.AppID,
				"appName":    inst.AppName,
				"localPort":  inst.LocalPort,
				"proxyUrl":   inst.ProxyURL,
				"pid":        inst.PID,
			})
		}
	}
	rm.OnInstanceStopped = func(inst appruntime.AppInstance) {
		if a.apiSrv != nil {
			a.apiSrv.EventBus().Publish(extensions.EventAppStopped, inst.NodeID, "appruntime", map[string]any{
				"instanceId": inst.InstanceID,
				"appId":      inst.AppID,
				"appName":    inst.AppName,
			})
		}
	}
	a.runtimeMgr = rm

	// 3. Initialize Hardened Local Extension & SDK API Server (127.0.0.1:19800)
	adapter := &extensionBackendAdapter{app: a}
	apiSrv, err := extensions.NewAPIServer(a.dataDir, adapter, nil, nil, nil)
	if err != nil {
		log.Printf("RelayMesh: init extension API server failed: %v", err)
	} else {
		port, startErr := apiSrv.Start(extensions.DefaultAPIPort)
		if startErr != nil {
			log.Printf("RelayMesh: start extension API server failed: %v", startErr)
		} else {
			a.apiSrv = apiSrv
			a.extAPIPort = port
			a.unsubExtBus = apiSrv.EventBus().OnEvent(func(ev extensions.ExtensionEvent) {
				a.emitWails("extensions:event", ev)
			})
		}
	}

	// 4. Periodic cluster stats emitter (1s cadence)
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-a.runCtx.Done():
				return
			case <-ticker.C:
				a.emitWails("cluster:stats", a.GetClusterStats())
			}
		}
	}()
}

func (a *App) shutdown(_ context.Context) {
	if a.runCancel != nil {
		a.runCancel()
	}
	if a.unsubEngine != nil {
		a.unsubEngine()
	}
	if a.unsubExtBus != nil {
		a.unsubExtBus()
	}
	if a.runtimeMgr != nil {
		a.runtimeMgr.StopAll()
	}
	if a.apiSrv != nil {
		stopCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = a.apiSrv.Stop(stopCtx)
		cancel()
	}
	if a.engine != nil {
		_ = a.engine.Stop()
	}
}

func (a *App) emitWails(event string, data any) {
	if a.ctx == nil {
		return
	}
	wailsruntime.EventsEmit(a.ctx, event, data)
}

func (a *App) syncAllBoundCounts(instances []appruntime.AppInstance) {
	if a.engine == nil {
		return
	}
	counts := make(map[string]int)
	for _, inst := range instances {
		if inst.Status == appruntime.StatusRunning {
			counts[inst.NodeID]++
		}
	}
	for _, n := range a.engine.ListNodes() {
		c := counts[n.ID]
		if n.BoundInstances != c {
			a.engine.SetBoundInstances(n.ID, c)
		}
	}
}

func (a *App) runningAppCount() int {
	if a.runtimeMgr == nil {
		return 0
	}
	count := 0
	for _, inst := range a.runtimeMgr.ListInstances() {
		if inst.Status == appruntime.StatusRunning {
			count++
		}
	}
	return count
}

// =========================================================================
// Build Info, Cluster & Relay Wails Bindings
// =========================================================================

func (a *App) GetBuildInfo() buildinfo.Info {
	return buildinfo.Current()
}

func (a *App) GetClusterStats() protocol.ClusterStats {
	if a.engine == nil {
		return protocol.ClusterStats{
			ConnectionState: protocol.ConnStateDisconnected,
			Version:         buildinfo.Version,
		}
	}
	return a.engine.GetClusterStats(a.runningAppCount(), a.extAPIPort)
}

func (a *App) GetRelayConfig() protocol.RelayConnectionConfig {
	if a.engine != nil {
		cfg := a.engine.GetRelayConfig()
		if cfg.TunnelAddr != "" {
			return cfg
		}
	}
	return a.loadSavedRelayConfig()
}

func (a *App) ConnectRelay(cfg protocol.RelayConnectionConfig) error {
	if a.engine == nil {
		return errors.New("local engine not initialized")
	}
	cfg.TunnelAddr = strings.TrimSpace(cfg.TunnelAddr)
	cfg.ControlAddr = strings.TrimSpace(cfg.ControlAddr)
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.PinnedSHA256 = crypto.NormalizeFingerprint(cfg.PinnedSHA256)
	if cfg.TunnelAddr == "" {
		return errors.New("relay tunnel address is required")
	}
	if cfg.ControlAddr == "" {
		cfg.ControlAddr = cfg.TunnelAddr
	}
	if err := a.engine.ConnectRelay(cfg); err != nil {
		return err
	}
	a.saveRelayConfig(cfg)
	a.emitWails("cluster:stats", a.GetClusterStats())
	return nil
}

func (a *App) DisconnectRelay() error {
	if a.engine == nil {
		return nil
	}
	return a.engine.DisconnectRelay()
}

func (a *App) SetGlobalKillSwitch(enabled bool) error {
	if a.engine == nil {
		return errors.New("local engine not initialized")
	}
	a.engine.SetGlobalKillSwitch(enabled)
	return nil
}

// =========================================================================
// Nodes & Per-Channel Management Wails Bindings
// =========================================================================

func (a *App) ListNodes() []protocol.NodeInfo {
	if a.engine == nil {
		return []protocol.NodeInfo{}
	}
	return a.engine.ListNodes()
}

func (a *App) GetNode(nodeID string) (protocol.NodeInfo, error) {
	if a.engine == nil {
		return protocol.NodeInfo{}, errors.New("local engine not initialized")
	}
	n, err := a.engine.GetNode(nodeID)
	if err != nil {
		return protocol.NodeInfo{}, err
	}
	return *n, nil
}

func (a *App) UpdateChannelConfig(update protocol.ChannelConfigUpdate) (protocol.NodeInfo, error) {
	if a.engine == nil {
		return protocol.NodeInfo{}, errors.New("local engine not initialized")
	}
	n, err := a.engine.UpdateChannelConfig(update)
	if err != nil {
		return protocol.NodeInfo{}, err
	}
	return *n, nil
}

func (a *App) AllocateNodePort(nodeID string, preferredPort int) (int, error) {
	if a.engine == nil {
		return 0, errors.New("local engine not initialized")
	}
	port, err := a.engine.AllocateNodePort(nodeID, preferredPort)
	if err != nil {
		return 0, err
	}
	if a.apiSrv != nil {
		a.apiSrv.EventBus().Publish(extensions.EventChannelPortAllocated, nodeID, "localcore", map[string]any{
			"localPort": port,
			"proxyUrl":  fmt.Sprintf("socks5://127.0.0.1:%d", port),
		})
	}
	return port, nil
}

func (a *App) ReleaseNodePort(nodeID string) error {
	if a.engine == nil {
		return errors.New("local engine not initialized")
	}
	if err := a.engine.ReleaseNodePort(nodeID); err != nil {
		return err
	}
	if a.apiSrv != nil {
		a.apiSrv.EventBus().Publish(extensions.EventChannelPortReleased, nodeID, "localcore", nil)
	}
	return nil
}

func (a *App) ProbeNodeLatency(nodeID string) (int64, error) {
	if a.engine == nil {
		return 0, errors.New("local engine not initialized")
	}
	ctx, cancel := context.WithTimeout(a.runCtx, 8*time.Second)
	defer cancel()
	return a.engine.ProbeNodeLatency(ctx, nodeID)
}

func (a *App) ProbeAllNodes() (int, error) {
	if a.engine == nil {
		return 0, errors.New("local engine not initialized")
	}
	ctx, cancel := context.WithTimeout(a.runCtx, 15*time.Second)
	defer cancel()
	probed := a.engine.ProbeAllNodes(ctx)
	a.emitWails("nodes:snapshot", a.engine.ListNodes())
	return probed, nil
}

func (a *App) TestChannelHTTP(nodeID string, targetURL string) (localcore.ChannelTestResult, error) {
	if a.engine == nil {
		return localcore.ChannelTestResult{}, errors.New("local engine not initialized")
	}
	ctx, cancel := context.WithTimeout(a.runCtx, 15*time.Second)
	defer cancel()
	res, err := a.engine.TestChannelHTTP(ctx, nodeID, targetURL)
	if res == nil {
		return localcore.ChannelTestResult{OK: false, TargetURL: targetURL, Error: fmt.Sprint(err)}, err
	}
	return *res, err
}

func (a *App) GetNodeStreamLogs(nodeID string, limit int) []protocol.StreamLogEntry {
	if a.engine == nil {
		return []protocol.StreamLogEntry{}
	}
	return a.engine.GetNodeStreamLogs(nodeID, limit)
}

func (a *App) GetAllStreamLogs(limit int) []protocol.StreamLogEntry {
	if a.engine == nil {
		return []protocol.StreamLogEntry{}
	}
	return a.engine.GetAllStreamLogs(limit)
}

func (a *App) DisconnectNode(nodeID string) error {
	if a.engine == nil {
		return errors.New("local engine not initialized")
	}
	return a.engine.DisconnectNode(nodeID)
}

// =========================================================================
// Multi-App Registry & Isolated Browser Window Wails Bindings
// =========================================================================

func (a *App) ListApps() []appruntime.AppTemplate {
	if a.runtimeMgr == nil {
		return []appruntime.AppTemplate{}
	}
	return a.runtimeMgr.Registry().ListApps()
}

func (a *App) SaveApp(appTmpl appruntime.AppTemplate) (appruntime.AppTemplate, error) {
	if a.runtimeMgr == nil {
		return appruntime.AppTemplate{}, errors.New("app runtime not initialized")
	}
	return a.runtimeMgr.Registry().SaveApp(appTmpl)
}

func (a *App) DeleteApp(appID string) error {
	if a.runtimeMgr == nil {
		return errors.New("app runtime not initialized")
	}
	return a.runtimeMgr.Registry().DeleteApp(appID)
}

func (a *App) LaunchAppOnNode(appID string, nodeID string, extraArgs []string, startURL string) (appruntime.AppInstance, error) {
	if a.engine == nil || a.runtimeMgr == nil {
		return appruntime.AppInstance{}, errors.New("engine or app runtime not initialized")
	}
	node, err := a.engine.GetNode(nodeID)
	if err != nil {
		return appruntime.AppInstance{}, err
	}

	port := node.LocalPort
	if port <= 0 {
		port, err = a.AllocateNodePort(nodeID, 0)
		if err != nil {
			return appruntime.AppInstance{}, fmt.Errorf("allocate dedicated port for %s: %w", nodeID, err)
		}
	}

	nodeDisplay := node.Alias
	if strings.TrimSpace(nodeDisplay) == "" {
		nodeDisplay = node.Name
	}
	if strings.TrimSpace(nodeDisplay) == "" {
		nodeDisplay = node.ID
	}

	uPort := a.engine.UnifiedProxyPort()
	unifiedURL := ""
	if uPort > 0 {
		authTok := a.engine.Gateway().AuthToken()
		if authTok == "" {
			authTok = "relay"
		}
		unifiedURL = fmt.Sprintf("socks5://%s:%s@127.0.0.1:%d", node.ID, authTok, uPort)
	}

	bind := appruntime.ChannelBindInfo{
		NodeID:          node.ID,
		NodeName:        nodeDisplay,
		ExitIP:          node.ExitIP,
		LocalPort:       port,
		ProxyURL:        fmt.Sprintf("socks5://127.0.0.1:%d", port),
		SocksURL:        fmt.Sprintf("socks5://127.0.0.1:%d", port),
		HTTPProxyURL:    fmt.Sprintf("http://127.0.0.1:%d", port),
		UnifiedProxyURL: unifiedURL,
	}

	inst, err := a.runtimeMgr.Launch(appID, bind, extraArgs, startURL)
	if err != nil {
		return appruntime.AppInstance{}, err
	}
	a.engine.SetBoundInstances(nodeID, a.runtimeMgr.CountByNode(nodeID))
	return inst, nil
}

func (a *App) ListInstances() []appruntime.AppInstance {
	if a.runtimeMgr == nil {
		return []appruntime.AppInstance{}
	}
	return a.runtimeMgr.ListInstances()
}

func (a *App) StopInstance(instanceID string) error {
	if a.runtimeMgr == nil {
		return errors.New("app runtime not initialized")
	}
	return a.runtimeMgr.StopInstance(instanceID)
}

func (a *App) StopAllInstancesOnNode(nodeID string) error {
	if a.runtimeMgr == nil {
		return errors.New("app runtime not initialized")
	}
	_ = a.runtimeMgr.StopByNode(nodeID)
	if a.engine != nil {
		a.engine.SetBoundInstances(nodeID, a.runtimeMgr.CountByNode(nodeID))
	}
	return nil
}

func (a *App) FocusInstanceWindow(instanceID string) error {
	if a.runtimeMgr == nil {
		return errors.New("app runtime not initialized")
	}
	return a.runtimeMgr.FocusInstance(instanceID)
}

func (a *App) TileInstanceWindows() error {
	if a.runtimeMgr == nil {
		return errors.New("app runtime not initialized")
	}
	return a.runtimeMgr.TileAllWindows()
}

func (a *App) DetectBrowsers() []browser.DetectedBrowser {
	if a.runtimeMgr == nil {
		return browser.DetectBrowsers()
	}
	return a.runtimeMgr.DetectBrowsers()
}

// =========================================================================
// Stable Extension & Future Feature Integration Wails Bindings
// =========================================================================

func (a *App) GetExtensionAPIInfo() extensions.ExtensionAPIInfo {
	if a.apiSrv == nil {
		return extensions.ExtensionAPIInfo{}
	}
	return a.apiSrv.APIInfo()
}

func (a *App) RotateExtensionAPIKey() (string, error) {
	if a.apiSrv == nil {
		return "", errors.New("extension API server not initialized")
	}
	return a.apiSrv.RotateAPIKey()
}

func (a *App) ListExtensions() []extensions.ExtensionManifest {
	if a.apiSrv == nil {
		return []extensions.ExtensionManifest{}
	}
	return a.apiSrv.ManifestStore().List()
}

func (a *App) RegisterExtension(manifest extensions.ExtensionManifest) (extensions.ExtensionManifest, error) {
	if a.apiSrv == nil {
		return extensions.ExtensionManifest{}, errors.New("extension API server not initialized")
	}
	saved, err := a.apiSrv.ManifestStore().Save(manifest)
	if err != nil {
		return extensions.ExtensionManifest{}, err
	}
	a.apiSrv.EventBus().Publish(extensions.EventExtensionInstalled, "", "desktop-ui", map[string]any{
		"extensionId": saved.ID,
		"name":        saved.Name,
		"version":     saved.Version,
	})
	return saved, nil
}

func (a *App) ToggleExtension(extID string, enabled bool) error {
	if a.apiSrv == nil {
		return errors.New("extension API server not initialized")
	}
	_, err := a.apiSrv.ManifestStore().SetEnabled(extID, enabled)
	if err == nil {
		a.apiSrv.EventBus().Publish(extensions.EventExtensionUpdated, "", "desktop-ui", map[string]any{
			"extensionId": extID,
			"enabled":     enabled,
		})
	}
	return err
}

func (a *App) DeleteExtension(extID string) error {
	if a.apiSrv == nil {
		return errors.New("extension API server not initialized")
	}
	if err := a.apiSrv.ManifestStore().Delete(extID); err != nil {
		return err
	}
	a.apiSrv.EventBus().Publish(extensions.EventExtensionRemoved, "", "desktop-ui", map[string]any{
		"extensionId": extID,
	})
	return nil
}

func (a *App) TriggerNodeExtensionAction(extID string, actionID string, nodeID string) (map[string]any, error) {
	if a.apiSrv == nil {
		return nil, errors.New("extension API server not initialized")
	}
	ctx, cancel := context.WithTimeout(a.runCtx, 15*time.Second)
	defer cancel()
	res, err := a.apiSrv.InvokeExtensionAction(ctx, extID, actionID, nodeID, nil)
	out := map[string]any{
		"ok":          res.OK,
		"extensionId": res.ExtensionID,
		"actionId":    res.ActionID,
		"statusCode":  res.StatusCode,
		"output":      res.Output,
		"data":        res.Data,
		"durationMs":  res.DurationMs,
		"error":       res.Error,
	}
	return out, err
}

func (a *App) ListRecentEvents(limit int) []extensions.ExtensionEvent {
	if a.apiSrv == nil {
		return []extensions.ExtensionEvent{}
	}
	return a.apiSrv.EventBus().Recent(limit, "")
}

// =========================================================================
// Thin extensions.BackendAdapter bridge (zero circular dependencies!)
// =========================================================================

type extensionBackendAdapter struct {
	app *App
}

func (b *extensionBackendAdapter) GetStats() protocol.ClusterStats {
	return b.app.GetClusterStats()
}

func (b *extensionBackendAdapter) ListNodes() []protocol.NodeInfo {
	return b.app.ListNodes()
}

func (b *extensionBackendAdapter) GetNode(nodeID string) (protocol.NodeInfo, bool) {
	n, err := b.app.GetNode(nodeID)
	if err != nil {
		return protocol.NodeInfo{}, false
	}
	return n, true
}

func (b *extensionBackendAdapter) UpdateNode(nodeID string, update protocol.ChannelConfigUpdate) (protocol.NodeInfo, error) {
	update.NodeID = nodeID
	return b.app.UpdateChannelConfig(update)
}

func (b *extensionBackendAdapter) AllocateNodePort(nodeID string, preferredPort int) (extensions.PortAllocResult, error) {
	port, err := b.app.AllocateNodePort(nodeID, preferredPort)
	if err != nil {
		return extensions.PortAllocResult{}, err
	}
	uPort := b.app.engine.UnifiedProxyPort()
	unified := ""
	if uPort > 0 {
		unified = fmt.Sprintf("socks5://%s:%s@127.0.0.1:%d", nodeID, b.app.engine.Gateway().AuthToken(), uPort)
	}
	return extensions.PortAllocResult{
		NodeID:          nodeID,
		LocalPort:       port,
		ProxyURL:        fmt.Sprintf("socks5://127.0.0.1:%d", port),
		SocksProxyURL:   fmt.Sprintf("socks5://127.0.0.1:%d", port),
		HTTPProxyURL:    fmt.Sprintf("http://127.0.0.1:%d", port),
		UnifiedProxyURL: unified,
	}, nil
}

func (b *extensionBackendAdapter) ReleaseNodePort(nodeID string) error {
	return b.app.ReleaseNodePort(nodeID)
}

func (b *extensionBackendAdapter) ProbeNode(ctx context.Context, nodeID string) (extensions.ProbeResult, error) {
	rtt, err := b.app.engine.ProbeNodeLatency(ctx, nodeID)
	if err != nil {
		return extensions.ProbeResult{NodeID: nodeID, Reachable: false, Error: err.Error()}, err
	}
	return extensions.ProbeResult{NodeID: nodeID, Reachable: true, RTTMs: rtt}, nil
}

func (b *extensionBackendAdapter) TestNodeChannel(ctx context.Context, nodeID string, targetURL string) (extensions.ChannelTestResult, error) {
	res, err := b.app.engine.TestChannelHTTP(ctx, nodeID, targetURL)
	out := extensions.ChannelTestResult{
		NodeID:    nodeID,
		TargetURL: targetURL,
	}
	if n, ok := b.GetNode(nodeID); ok {
		out.ExitIP = n.ExitIP
	}
	if res != nil {
		out.OK = res.OK
		out.StatusCode = res.StatusCode
		out.LatencyMs = res.LatencyMs
		out.Error = res.Error
	} else if err != nil {
		out.Error = err.Error()
	}
	return out, err
}

func (b *extensionBackendAdapter) GetNodeLogs(nodeID string, limit int) []protocol.StreamLogEntry {
	return b.app.GetNodeStreamLogs(nodeID, limit)
}

func (b *extensionBackendAdapter) GetLogs(limit int) []protocol.StreamLogEntry {
	return b.app.GetAllStreamLogs(limit)
}

func (b *extensionBackendAdapter) ListApps() []appruntime.AppTemplate {
	return b.app.ListApps()
}

func (b *extensionBackendAdapter) SaveApp(appTmpl appruntime.AppTemplate) (appruntime.AppTemplate, error) {
	return b.app.SaveApp(appTmpl)
}

func (b *extensionBackendAdapter) DeleteApp(appID string) error {
	return b.app.DeleteApp(appID)
}

func (b *extensionBackendAdapter) ListInstances() []appruntime.AppInstance {
	return b.app.ListInstances()
}

func (b *extensionBackendAdapter) LaunchInstance(req extensions.LaunchInstanceRequest) (appruntime.AppInstance, error) {
	return b.app.LaunchAppOnNode(req.AppID, req.NodeID, req.ExtraArgs, req.StartURL)
}

func (b *extensionBackendAdapter) StopInstance(instanceID string) error {
	return b.app.StopInstance(instanceID)
}

// =========================================================================
// Server Application Service Catalog, Plugin Extensions & Remote Control
// =========================================================================

func (a *App) GetCatalogState() localcore.CatalogState {
	if a.engine == nil {
		return localcore.CatalogState{Apps: appcatalog.BuiltinApps()}
	}
	return a.engine.GetCatalogState()
}

func (a *App) UpsertCatalogApp(app appcatalog.AppService) (localcore.CatalogState, error) {
	if a.engine == nil {
		return localcore.CatalogState{}, errors.New("local engine not initialized")
	}
	return a.engine.UpsertCatalogApp(app)
}

func (a *App) ImportCatalogPluginJSON(rawJSON string) (localcore.CatalogState, error) {
	if a.engine == nil {
		return localcore.CatalogState{}, errors.New("local engine not initialized")
	}
	return a.engine.ImportCatalogPluginJSON(rawJSON)
}

func (a *App) SetCatalogAppEnabled(id string, enabled bool) (localcore.CatalogState, error) {
	if a.engine == nil {
		return localcore.CatalogState{}, errors.New("local engine not initialized")
	}
	return a.engine.SetCatalogAppEnabled(id, enabled)
}

func (a *App) DeleteCatalogApp(id string) (localcore.CatalogState, error) {
	if a.engine == nil {
		return localcore.CatalogState{}, errors.New("local engine not initialized")
	}
	return a.engine.DeleteCatalogApp(id)
}

func (a *App) ReloadCatalogPlugins() localcore.CatalogState {
	if a.engine == nil {
		return localcore.CatalogState{Apps: appcatalog.BuiltinApps()}
	}
	return a.engine.ReloadCatalogPlugins()
}

func (a *App) SyncCatalogToRelay() (localcore.CatalogState, error) {
	if a.engine == nil {
		return localcore.CatalogState{}, errors.New("local engine not initialized")
	}
	return a.engine.SyncCatalogToRelay()
}

func (a *App) OpenAppTunnel(nodeID, appID string, overridePort int) (localcore.AppTunnelInfo, error) {
	if a.engine == nil {
		return localcore.AppTunnelInfo{}, errors.New("local engine not initialized")
	}
	return a.engine.OpenAppTunnel(nodeID, appID, overridePort)
}

func (a *App) CloseAppTunnel(tunnelID string) error {
	if a.engine == nil {
		return nil
	}
	return a.engine.CloseAppTunnel(tunnelID)
}

func (a *App) ListAppTunnels() []localcore.AppTunnelInfo {
	if a.engine == nil {
		return []localcore.AppTunnelInfo{}
	}
	return a.engine.ListAppTunnels()
}

func (a *App) LaunchAppTunnelClient(tunnelID string) error {
	if a.engine == nil {
		return errors.New("local engine not initialized")
	}
	return a.engine.LaunchAppTunnelClient(tunnelID)
}

func (a *App) FindNodeByDeviceCode(code string) (protocol.NodeInfo, error) {
	if a.engine == nil {
		return protocol.NodeInfo{}, errors.New("local engine not initialized")
	}
	n, err := a.engine.FindNodeByDeviceCode(code)
	if err != nil {
		return protocol.NodeInfo{}, err
	}
	return *n, nil
}

func (a *App) OpenRemoteDesktopSession(target, deviceCode, passcode string) (localcore.RemoteSessionInfo, error) {
	if a.engine == nil {
		return localcore.RemoteSessionInfo{}, errors.New("local engine not initialized")
	}
	return a.engine.OpenRemoteDesktopSession(target, deviceCode, passcode)
}

func (a *App) OpenRemoteShellSession(target, deviceCode, passcode string) (localcore.RemoteSessionInfo, error) {
	if a.engine == nil {
		return localcore.RemoteSessionInfo{}, errors.New("local engine not initialized")
	}
	return a.engine.OpenRemoteShellSession(target, deviceCode, passcode)
}

func (a *App) CloseRemoteSession(sessionID string) {
	if a.engine != nil {
		a.engine.CloseRemoteSession(sessionID)
	}
}

func (a *App) ListRemoteSessions() []localcore.RemoteSessionInfo {
	if a.engine == nil {
		return []localcore.RemoteSessionInfo{}
	}
	return a.engine.ListRemoteSessions()
}

// Optional CatalogAdapter methods for Extension REST API (/api/v1/catalog/apps)
func (b *extensionBackendAdapter) ListCatalogApps() []appcatalog.AppService {
	return b.app.GetCatalogState().Apps
}

func (b *extensionBackendAdapter) UpsertCatalogApp(app appcatalog.AppService) ([]appcatalog.AppService, error) {
	st, err := b.app.UpsertCatalogApp(app)
	return st.Apps, err
}

func (b *extensionBackendAdapter) DeleteCatalogApp(appID string) error {
	_, err := b.app.DeleteCatalogApp(appID)
	return err
}

func (b *extensionBackendAdapter) SyncCatalogToRelay() error {
	_, err := b.app.SyncCatalogToRelay()
	return err
}
