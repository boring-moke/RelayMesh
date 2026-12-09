//go:build windows

package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/relaymesh/relaymesh/internal/agent"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
)

const runRegistryKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const runRegistryVal = "RelayMeshNodeService"

// IsWindowsService reports whether the current process was launched by Windows SCM.
func IsWindowsService() bool {
	ok, err := svc.IsWindowsService()
	return err == nil && ok
}

// IsElevated reports whether the current Windows token has Administrator privileges.
func IsElevated() bool {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(
		&windows.SECURITY_NT_AUTHORITY,
		2,
		windows.SECURITY_BUILTIN_DOMAIN_RID,
		windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0,
		&sid,
	)
	if err != nil {
		return false
	}
	defer windows.FreeSid(sid)

	token := windows.Token(0)
	member, err := token.IsMember(sid)
	return err == nil && member
}

// Status queries Windows SCM service status + HKCU login autostart status.
func (m *Manager) Status() ServiceStatus {
	st := ServiceStatus{
		Supported:      true,
		Platform:       "windows-scm",
		ServiceName:    ServiceName,
		Elevated:       IsElevated(),
		ConfigPath:     m.ConfigPath,
		LogPath:        m.LogPath,
		ExecutablePath: m.ExePath,
		UserAutoStart:  m.isUserAutoStartEnabled(),
	}

	// Open SCM with read-only permissions so non-admin users can always query service status!
	hSCM, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		st.Detail = "无法查询 Windows 服务管理器: " + err.Error()
		return m.enrichStatus(st)
	}
	defer windows.CloseServiceHandle(hSCM)

	namePtr, _ := windows.UTF16PtrFromString(ServiceName)
	hSvc, err := windows.OpenService(hSCM, namePtr, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		st.Installed = false
		st.Detail = "尚未注册为 Windows 系统后台服务"
		return m.enrichStatus(st)
	}
	defer windows.CloseServiceHandle(hSvc)

	st.Installed = true
	var svcStatus windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(hSvc, &svcStatus); err == nil {
		st.Running = svcStatus.CurrentState == windows.SERVICE_RUNNING || svcStatus.CurrentState == windows.SERVICE_START_PENDING
		switch svcStatus.CurrentState {
		case windows.SERVICE_RUNNING:
			st.Detail = "Windows 系统后台服务运行中"
		case windows.SERVICE_START_PENDING:
			st.Detail = "Windows 系统服务正在启动"
		case windows.SERVICE_STOPPED:
			st.Detail = "Windows 系统服务已注册（当前已停止）"
		default:
			st.Detail = fmt.Sprintf("Windows 服务状态码: %d", svcStatus.CurrentState)
		}
	}

	// Check StartType == Automatic
	var needed uint32
	_ = windows.QueryServiceConfig(hSvc, nil, 0, &needed)
	if needed > 0 {
		buf := make([]byte, needed)
		qsc := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buf[0]))
		if err := windows.QueryServiceConfig(hSvc, qsc, needed, &needed); err == nil {
			st.AutoStart = qsc.StartType == windows.SERVICE_AUTO_START
		}
	}
	return m.enrichStatus(st)
}

// Install registers RelayMeshNodeService as an Automatic Windows Service targeting m.ExePath (relaymesh-node-service.exe) and starts it.
// If not currently elevated, triggers Windows UAC (`runas`) transparently on m.ExePath.
func (m *Manager) Install() (ServiceStatus, error) {
	if err := m.requireServiceBinary(); err != nil {
		return m.Status(), err
	}
	_, _ = m.StopStandalone()
	if !IsElevated() {
		args := fmt.Sprintf(`--install-service --config "%s"`, m.ConfigPath)
		if err := runElevated(m.ExePath, args); err != nil {
			return m.Status(), fmt.Errorf("需要管理员权限注册 Windows 服务（UAC 未通过）: %w", err)
		}
		// Give SCM up to 4 seconds to finish starting the service.
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			st := m.Status()
			if st.Installed && st.Running {
				return st, nil
			}
			time.Sleep(250 * time.Millisecond)
		}
		return m.Status(), nil
	}

	if err := m.installDirect(); err != nil {
		return m.Status(), err
	}
	return m.Status(), nil
}

func (m *Manager) installDirect() error {
	scm, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect Windows SCM: %w", err)
	}
	defer scm.Disconnect()

	// Replace existing service definition cleanly if already installed.
	if existing, err := scm.OpenService(ServiceName); err == nil {
		_, _ = existing.Control(svc.Stop)
		waitServiceStopped(existing, 5*time.Second)
		_ = existing.Delete()
		_ = existing.Close()
		time.Sleep(300 * time.Millisecond)
	}

	s, err := scm.CreateService(
		ServiceName,
		m.ExePath,
		mgr.Config{
			DisplayName:      ServiceDisplayName,
			Description:      ServiceDescription,
			StartType:        mgr.StartAutomatic,
			DelayedAutoStart: false,
		},
		"--service",
		"--config",
		m.ConfigPath,
	)
	if err != nil {
		return fmt.Errorf("create Windows service: %w", err)
	}
	defer s.Close()

	// Configure automatic crash recovery (restart after 5s on failure).
	_ = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 10 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, 86400)

	if err := s.Start(); err != nil {
		return fmt.Errorf("start Windows service: %w", err)
	}
	return nil
}

// Uninstall stops and deletes the Windows Service (auto-elevates via UAC if needed).
func (m *Manager) Uninstall() (ServiceStatus, error) {
	if !IsElevated() {
		args := fmt.Sprintf(`--uninstall-service --config "%s"`, m.ConfigPath)
		if err := runElevated(m.ExePath, args); err != nil {
			return m.Status(), fmt.Errorf("需要管理员权限卸载 Windows 服务: %w", err)
		}
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			st := m.Status()
			if !st.Installed {
				return st, nil
			}
			time.Sleep(250 * time.Millisecond)
		}
		return m.Status(), nil
	}

	scm, err := mgr.Connect()
	if err != nil {
		return m.Status(), fmt.Errorf("connect Windows SCM: %w", err)
	}
	defer scm.Disconnect()

	s, err := scm.OpenService(ServiceName)
	if err != nil {
		return m.Status(), nil
	}
	defer s.Close()

	_, _ = s.Control(svc.Stop)
	waitServiceStopped(s, 5*time.Second)
	if err := s.Delete(); err != nil {
		return m.Status(), fmt.Errorf("delete Windows service: %w", err)
	}
	return m.Status(), nil
}

// Start starts an installed Windows Service (auto-elevates via UAC if needed).
func (m *Manager) Start() (ServiceStatus, error) {
	if err := m.requireServiceBinary(); err != nil {
		return m.Status(), err
	}
	_, _ = m.StopStandalone()
	if !IsElevated() {
		args := fmt.Sprintf(`--start-service --config "%s"`, m.ConfigPath)
		if err := runElevated(m.ExePath, args); err != nil {
			return m.Status(), fmt.Errorf("需要管理员权限启动服务: %w", err)
		}
		time.Sleep(1200 * time.Millisecond)
		return m.Status(), nil
	}
	scm, err := mgr.Connect()
	if err != nil {
		return m.Status(), err
	}
	defer scm.Disconnect()
	s, err := scm.OpenService(ServiceName)
	if err != nil {
		return m.Status(), errors.New("服务尚未安装，请先注册系统服务")
	}
	defer s.Close()
	if err := s.Start(); err != nil {
		return m.Status(), err
	}
	time.Sleep(600 * time.Millisecond)
	return m.Status(), nil
}

// Stop stops a running Windows Service (auto-elevates via UAC if needed).
func (m *Manager) Stop() (ServiceStatus, error) {
	if !IsElevated() {
		args := fmt.Sprintf(`--stop-service --config "%s"`, m.ConfigPath)
		if err := runElevated(m.ExePath, args); err != nil {
			return m.Status(), fmt.Errorf("需要管理员权限停止服务: %w", err)
		}
		time.Sleep(1200 * time.Millisecond)
		return m.Status(), nil
	}
	scm, err := mgr.Connect()
	if err != nil {
		return m.Status(), err
	}
	defer scm.Disconnect()
	s, err := scm.OpenService(ServiceName)
	if err != nil {
		return m.Status(), nil
	}
	defer s.Close()
	_, _ = s.Control(svc.Stop)
	waitServiceStopped(s, 5*time.Second)
	return m.Status(), nil
}

// SetUserAutoStart toggles HKCU\...\Run background login autostart (zero admin rights required!).
func (m *Manager) SetUserAutoStart(enabled bool) (ServiceStatus, error) {
	if enabled {
		if err := m.requireServiceBinary(); err != nil {
			return m.Status(), err
		}
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runRegistryKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return m.Status(), fmt.Errorf("open Windows Run registry key: %w", err)
	}
	defer k.Close()

	if enabled {
		cmdLine := fmt.Sprintf(`"%s" --background --config "%s"`, m.ExePath, m.ConfigPath)
		if err := k.SetStringValue(runRegistryVal, cmdLine); err != nil {
			return m.Status(), fmt.Errorf("write autostart registry value: %w", err)
		}
	} else {
		err := k.DeleteValue(runRegistryVal)
		if err != nil && !errors.Is(err, registry.ErrNotExist) {
			return m.Status(), fmt.Errorf("remove autostart registry value: %w", err)
		}
	}
	return m.Status(), nil
}

func (m *Manager) isUserAutoStartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runRegistryKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetStringValue(runRegistryVal)
	return err == nil && strings.TrimSpace(val) != ""
}

func waitServiceStopped(s *mgr.Service, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := s.Query()
		if err != nil || st.State == svc.Stopped {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
}

var (
	shell32DLL    = syscall.NewLazyDLL("shell32.dll")
	procShellExec = shell32DLL.NewProc("ShellExecuteW")
)

func runElevated(exe, args string) error {
	verbPtr, _ := syscall.UTF16PtrFromString("runas")
	exePtr, _ := syscall.UTF16PtrFromString(exe)
	argsPtr, _ := syscall.UTF16PtrFromString(args)
	cwdPtr, _ := syscall.UTF16PtrFromString(filepath.Dir(exe))
	ret, _, callErr := procShellExec.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(exePtr)),
		uintptr(unsafe.Pointer(argsPtr)),
		uintptr(unsafe.Pointer(cwdPtr)),
		0, // SW_HIDE
	)
	if ret <= 32 {
		return fmt.Errorf("ShellExecuteW runas failed (code=%d): %v", ret, callErr)
	}
	return nil
}

// RunAsWindowsService executes the headless Node Service under Windows SCM control.
func RunAsWindowsService(configPath string) error {
	return svc.Run(ServiceName, &windowsServiceHandler{configPath: configPath})
}

type windowsServiceHandler struct {
	configPath string
}

func (h *windowsServiceHandler) Execute(_ []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown
	status <- svc.Status{State: svc.StartPending}

	dataDir := filepath.Dir(h.configPath)
	_ = os.MkdirAll(dataDir, 0o755)
	logFile, _ := os.OpenFile(DefaultLogPath(dataDir), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if logFile != nil {
		defer logFile.Close()
	}
	out := os.Stderr
	if logFile != nil {
		out = logFile
	}
	logger := slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := LoadConfig(h.configPath)
	if err != nil || cfg.RelayAddr == "" {
		logger.Error("windows service config invalid or missing relayAddr", "configPath", h.configPath, "err", err)
		status <- svc.Status{State: svc.Stopped}
		return false, 1
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	agentCfg := cfg.ToAgentConfig()
	agentCfg.OnLog = AttachLoggerHook(logger)
	ag := agent.New(agentCfg)
	StartStatePublisher(ctx, ag, DefaultStatePath(dataDir))
	StartPolicyWatcher(ctx, h.configPath, ag)
	done := make(chan struct{})
	go func() {
		defer close(done)
		logger.Info("RelayMesh Windows background service started",
			"version", buildinfo.Version,
			"nodeId", ag.NodeID(),
			"relay", cfg.RelayAddr,
			"tlsMode", cfg.ToAgentConfig().TLSMode(),
		)
		_ = ag.Run(ctx)
		logger.Info("RelayMesh Windows background service stopped")
	}()

	status <- svc.Status{State: svc.Running, Accepts: accepted}

	for {
		select {
		case r := <-req:
			switch r.Cmd {
			case svc.Interrogate:
				status <- r.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				ag.Stop()
				select {
				case <-done:
				case <-time.After(5 * time.Second):
				}
				status <- svc.Status{State: svc.Stopped}
				return false, 0
			}
		case <-done:
			status <- svc.Status{State: svc.Stopped}
			return false, 0
		}
	}
}
