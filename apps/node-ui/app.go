package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/relaymesh/relaymesh/internal/agent"
	"github.com/relaymesh/relaymesh/internal/service"
	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
)

// AgentApp is the pure Desktop UI controller for RelayMesh Node UI.
// It NEVER embeds or executes tunnel sessions in-process; instead it strictly manages
// the separate, independent relaymesh-node-service executable via shared config,
// OS service control (Windows SCM / macOS launchd / Linux systemd), or detached background daemon mode.
type AgentApp struct {
	ctx        context.Context
	runCtx     context.Context
	runCancel  context.CancelFunc
	dataDir    string
	configPath string
	svcMgr     *service.Manager

	mu  sync.Mutex
	cfg service.PersistentConfig
}

// NewAgentApp constructs the decoupled Node UI controller targeting the companion relaymesh-node-service binary.
func NewAgentApp(dataDir, configPath string) *AgentApp {
	svcMgr := service.NewManagerForUI("", dataDir)
	svcMgr.ConfigPath = configPath
	svcMgr.LogPath = service.DefaultLogPath(dataDir)
	svcMgr.PIDPath = service.DefaultPIDPath(dataDir)
	svcMgr.StatePath = service.DefaultStatePath(dataDir)

	cfg, err := service.LoadConfig(configPath)
	if err != nil {
		cfg = service.DefaultConfig()
	}

	return &AgentApp{
		dataDir:    dataDir,
		configPath: configPath,
		svcMgr:     svcMgr,
		cfg:        cfg,
	}
}

func (a *AgentApp) startup(ctx context.Context) {
	a.ctx = ctx
	a.runCtx, a.runCancel = context.WithCancel(context.Background())

	// Push live 1Hz telemetry & logs read from the independent relaymesh-node-service process.
	go func() {
		statsTicker := time.NewTicker(time.Second)
		svcTicker := time.NewTicker(2 * time.Second)
		defer statsTicker.Stop()
		defer svcTicker.Stop()
		for {
			select {
			case <-a.runCtx.Done():
				return
			case <-statsTicker.C:
				a.emitWails("agent:stats", a.GetStats())
				a.emitWails("agent:logs", a.GetLogs(150))
			case <-svcTicker.C:
				a.emitWails("service:status", a.GetServiceStatus())
			}
		}
	}()
}

func (a *AgentApp) shutdown(_ context.Context) {
	if a.runCancel != nil {
		a.runCancel()
	}
	// Intentionally DO NOT stop relaymesh-node-service on GUI close!
	// The background service runs completely independently of this UI window.
}

func (a *AgentApp) emitWails(event string, data any) {
	if a.ctx == nil {
		return
	}
	wailsruntime.EventsEmit(a.ctx, event, data)
}

func (a *AgentApp) emitAll() {
	a.emitWails("agent:stats", a.GetStats())
	a.emitWails("agent:logs", a.GetLogs(150))
	a.emitWails("service:status", a.GetServiceStatus())
}

// =========================================================================
// Wails Go<->JS RPC Bindings (window.go.main.AgentApp)
// =========================================================================

func (a *AgentApp) GetBuildInfo() buildinfo.Info {
	return buildinfo.Current()
}

func (a *AgentApp) GetConfig() service.PersistentConfig {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

func (a *AgentApp) SaveConfig(cfg service.PersistentConfig) (service.PersistentConfig, error) {
	// Preserve existing AppPolicies, DeviceCode, RemotePasscodePolicy, and control sequences if omitted.
	a.mu.Lock()
	if cfg.AppPolicies == nil && len(a.cfg.AppPolicies) > 0 {
		cp := make(map[string]bool, len(a.cfg.AppPolicies))
		for k, v := range a.cfg.AppPolicies {
			cp[k] = v
		}
		cfg.AppPolicies = cp
	}
	if strings.TrimSpace(cfg.DeviceCode) == "" && a.cfg.DeviceCode != "" {
		cfg.DeviceCode = a.cfg.DeviceCode
	}
	if strings.TrimSpace(cfg.RemotePasscodePolicy) == "" && a.cfg.RemotePasscodePolicy != "" {
		cfg.RemotePasscodePolicy = a.cfg.RemotePasscodePolicy
	}
	if cfg.PasscodeRotateSeq < a.cfg.PasscodeRotateSeq {
		cfg.PasscodeRotateSeq = a.cfg.PasscodeRotateSeq
	}
	if cfg.RevokeSessionsSeq < a.cfg.RevokeSessionsSeq {
		cfg.RevokeSessionsSeq = a.cfg.RevokeSessionsSeq
	}
	a.mu.Unlock()

	saved, err := service.SaveConfig(a.configPath, cfg)
	if err != nil {
		return service.PersistentConfig{}, err
	}
	a.mu.Lock()
	a.cfg = saved
	a.mu.Unlock()
	a.emitAll()
	return saved, nil
}

// RegenerateDeviceCode generates a brand-new 9-digit permanent exclusive Device Code and hot-reloads the Node service.
func (a *AgentApp) RegenerateDeviceCode() (service.PersistentConfig, error) {
	a.mu.Lock()
	next := a.cfg
	next.DeviceCode = appcatalog.GenerateDeviceCode()
	a.mu.Unlock()
	return a.SaveConfig(next)
}

// RotateRemotePasscode triggers an immediate cryptographically random passcode rotation in relaymesh-node-service.
func (a *AgentApp) RotateRemotePasscode() (service.PersistentConfig, error) {
	a.mu.Lock()
	next := a.cfg
	next.PasscodeRotateSeq++
	a.mu.Unlock()
	saved, err := a.SaveConfig(next)
	if err == nil {
		// Give background service 450ms to hot-rotate and flush runtime-state.json.
		time.Sleep(450 * time.Millisecond)
		a.emitAll()
	}
	return saved, err
}

// SetRemotePasscodePolicy updates the mandatory automatic passcode refresh policy (no "never" allowed).
func (a *AgentApp) SetRemotePasscodePolicy(policy string) (service.PersistentConfig, error) {
	a.mu.Lock()
	next := a.cfg
	next.RemotePasscodePolicy = appcatalog.NormalizePasscodePolicy(policy)
	a.mu.Unlock()
	saved, err := a.SaveConfig(next)
	if err == nil {
		time.Sleep(450 * time.Millisecond)
		a.emitAll()
	}
	return saved, err
}

// DisconnectAllRemoteSessions immediately severs every active remote desktop/shell session safely.
func (a *AgentApp) DisconnectAllRemoteSessions() (service.PersistentConfig, error) {
	a.mu.Lock()
	next := a.cfg
	next.RevokeSessionsSeq++
	a.mu.Unlock()
	saved, err := a.SaveConfig(next)
	if err == nil {
		time.Sleep(450 * time.Millisecond)
		a.emitAll()
	}
	return saved, err
}

// SetAppPolicy toggles whether this Node allows Master Console to connect a specific application service.
// Writes atomically to shared node-config.json; the independent relaymesh-node-service process hot-reloads
// the policy within <=1 second without dropping the active tunnel!
func (a *AgentApp) SetAppPolicy(appID string, allowed bool) (service.PersistentConfig, error) {
	id := strings.ToLower(strings.TrimSpace(appID))
	if id == "" {
		return a.GetConfig(), errors.New("应用 ID 不能为空")
	}
	a.mu.Lock()
	next := a.cfg
	policies := make(map[string]bool, len(next.AppPolicies)+1)
	for k, v := range next.AppPolicies {
		policies[k] = v
	}
	policies[id] = allowed
	next.AppPolicies = policies
	a.mu.Unlock()

	return a.SaveConfig(next)
}

// SetAllAppPolicies replaces the Node's explicit per-app policy overrides atomically.
func (a *AgentApp) SetAllAppPolicies(policies map[string]bool) (service.PersistentConfig, error) {
	a.mu.Lock()
	next := a.cfg
	clean := make(map[string]bool, len(policies))
	for k, v := range policies {
		id := strings.ToLower(strings.TrimSpace(k))
		if id != "" {
			clean[id] = v
		}
	}
	next.AppPolicies = clean
	a.mu.Unlock()
	return a.SaveConfig(next)
}

func (a *AgentApp) ImportQuickJoin(raw string) (service.PersistentConfig, error) {
	a.mu.Lock()
	base := a.cfg
	a.mu.Unlock()

	parsed, err := service.ParseQuickJoin(raw, base)
	if err != nil {
		return service.PersistentConfig{}, err
	}
	return a.SaveConfig(parsed)
}

// StartAgent starts the independent relaymesh-node-service process (uses OS Service if installed,
// otherwise launches detached non-admin standalone background service process).
func (a *AgentApp) StartAgent() error {
	a.mu.Lock()
	cfg := a.cfg.Normalize()
	a.mu.Unlock()
	if cfg.RelayAddr == "" {
		return errors.New("请先在「连接配置」中填写中继服务器地址（例如 relay.example.com:33000）")
	}
	if _, err := service.SaveConfig(a.configPath, cfg); err != nil {
		return fmt.Errorf("保存配置失败: %w", err)
	}

	st := a.svcMgr.Status()
	if st.Running || st.StandaloneRunning {
		return nil
	}
	if st.Installed {
		_, err := a.svcMgr.Start()
		a.emitAll()
		return err
	}
	_, err := a.svcMgr.StartStandalone()
	a.emitAll()
	return err
}

// StopAgent stops whichever independent relaymesh-node-service instance is active.
func (a *AgentApp) StopAgent() error {
	st := a.svcMgr.Status()
	var err error
	if st.Running {
		_, err = a.svcMgr.Stop()
	}
	if st.StandaloneRunning || err == nil {
		_, sErr := a.svcMgr.StopStandalone()
		if err == nil {
			err = sErr
		}
	}
	a.emitAll()
	return err
}

// RestartAgent restarts the active independent relaymesh-node-service instance cleanly.
func (a *AgentApp) RestartAgent() error {
	a.mu.Lock()
	cfg := a.cfg.Normalize()
	a.mu.Unlock()
	if cfg.RelayAddr == "" {
		return errors.New("请先在「连接配置」中填写中继服务器地址")
	}
	_, _ = service.SaveConfig(a.configPath, cfg)

	st := a.svcMgr.Status()
	if st.Running {
		if _, err := a.svcMgr.Stop(); err != nil {
			return err
		}
		_, err := a.svcMgr.Start()
		a.emitAll()
		return err
	}
	if st.StandaloneRunning {
		_, _ = a.svcMgr.StopStandalone()
		time.Sleep(250 * time.Millisecond)
		_, err := a.svcMgr.StartStandalone()
		a.emitAll()
		return err
	}
	return a.StartAgent()
}

// GetStats returns real-time telemetry streamed from the independent relaymesh-node-service process.
func (a *AgentApp) GetStats() agent.AgentStats {
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()

	if snap, ok := service.LoadRuntimeState(a.svcMgr.StatePath, 10*time.Second); ok {
		stats := snap.Stats
		// Reflect latest saved local policy overrides immediately in UI even within the 1s hot-reload window.
		if len(cfg.AppPolicies) > 0 {
			merged := make(map[string]bool, len(cfg.AppPolicies))
			for k, v := range cfg.AppPolicies {
				merged[k] = v
			}
			stats.AppPolicies = merged
			if len(stats.AppCatalog) > 0 {
				stats.AllowedApps = appcatalog.AllowedAppIDs(stats.AppCatalog, merged)
			}
		}
		return stats
	}

	sys := agent.CollectSystemInfo()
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

func (a *AgentApp) GetLogs(limit int) []agent.LogEntry {
	if snap, ok := service.LoadRuntimeState(a.svcMgr.StatePath, 10*time.Second); ok && len(snap.Logs) > 0 {
		if limit > 0 && len(snap.Logs) > limit {
			return snap.Logs[:limit]
		}
		return snap.Logs
	}
	return []agent.LogEntry{}
}

func (a *AgentApp) GetServiceStatus() service.ServiceStatus {
	return a.svcMgr.Status()
}

func (a *AgentApp) InstallService() (service.ServiceStatus, error) {
	a.mu.Lock()
	cfg := a.cfg.Normalize()
	a.mu.Unlock()
	if cfg.RelayAddr == "" {
		return a.svcMgr.Status(), errors.New("注册后台服务前请先保存有效的中继服务器地址")
	}
	if _, err := service.SaveConfig(a.configPath, cfg); err != nil {
		return a.svcMgr.Status(), fmt.Errorf("保存配置文件失败: %w", err)
	}
	st, err := a.svcMgr.Install()
	a.emitAll()
	return st, err
}

func (a *AgentApp) UninstallService() (service.ServiceStatus, error) {
	st, err := a.svcMgr.Uninstall()
	a.emitAll()
	return st, err
}

func (a *AgentApp) StartService() (service.ServiceStatus, error) {
	a.mu.Lock()
	cfg := a.cfg.Normalize()
	a.mu.Unlock()
	if cfg.RelayAddr == "" {
		return a.svcMgr.Status(), errors.New("启动后台服务前请先保存有效的中继服务器地址")
	}
	_, _ = service.SaveConfig(a.configPath, cfg)
	st, err := a.svcMgr.Start()
	a.emitAll()
	return st, err
}

func (a *AgentApp) StopService() (service.ServiceStatus, error) {
	st, err := a.svcMgr.Stop()
	a.emitAll()
	return st, err
}

func (a *AgentApp) StartStandaloneService() (service.ServiceStatus, error) {
	a.mu.Lock()
	cfg := a.cfg.Normalize()
	a.mu.Unlock()
	if cfg.RelayAddr == "" {
		return a.svcMgr.Status(), errors.New("启动独立后台进程前请先保存有效的中继服务器地址")
	}
	_, _ = service.SaveConfig(a.configPath, cfg)
	st, err := a.svcMgr.StartStandalone()
	a.emitAll()
	return st, err
}

func (a *AgentApp) StopStandaloneService() (service.ServiceStatus, error) {
	st, err := a.svcMgr.StopStandalone()
	a.emitAll()
	return st, err
}

func (a *AgentApp) SetUserAutoStart(enabled bool) (service.ServiceStatus, error) {
	a.mu.Lock()
	cfg := a.cfg.Normalize()
	a.mu.Unlock()
	if enabled && cfg.RelayAddr == "" {
		return a.svcMgr.Status(), errors.New("开启登录自启前请先保存有效的中继服务器地址")
	}
	if enabled {
		_, _ = service.SaveConfig(a.configPath, cfg)
	}
	st, err := a.svcMgr.SetUserAutoStart(enabled)
	a.emitAll()
	return st, err
}

func (a *AgentApp) ReadServiceLogs(lines int) string {
	return service.ReadTailLines(a.svcMgr.LogPath, lines)
}
