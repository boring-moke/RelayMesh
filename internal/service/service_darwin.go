//go:build darwin

package service

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/template"
)

const launchdPlistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>{{.Label}}</string>
    <key>ProgramArguments</key>
    <array>
        <string>{{.ExePath}}</string>
        <string>--service</string>
        <string>--config</string>
        <string>{{.ConfigPath}}</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>StandardOutPath</key>
    <string>{{.LogPath}}</string>
    <key>StandardErrorPath</key>
    <string>{{.LogPath}}</string>
</dict>
</plist>
`

// IsWindowsService always returns false on macOS.
func IsWindowsService() bool { return false }

// IsElevated reports whether the current macOS process runs as root.
func IsElevated() bool { return os.Geteuid() == 0 }

func (m *Manager) plistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", MacOSLabel+".plist")
}

// RenderLaunchdPlist renders the launchd plist XML for macOS background service registration.
func (m *Manager) RenderLaunchdPlist() (string, error) {
	tmpl, err := template.New("plist").Parse(launchdPlistTemplate)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	err = tmpl.Execute(&buf, map[string]string{
		"Label":      MacOSLabel,
		"ExePath":    m.ExePath,
		"ConfigPath": m.ConfigPath,
		"LogPath":    m.LogPath,
	})
	return buf.String(), err
}

func (m *Manager) Status() ServiceStatus {
	plist := m.plistPath()
	_, statErr := os.Stat(plist)
	installed := statErr == nil

	running := false
	if installed {
		out, err := exec.Command("launchctl", "list", MacOSLabel).CombinedOutput()
		if err == nil && strings.Contains(string(out), `"PID"`) {
			running = true
		}
	}

	detail := "尚未注册 macOS LaunchAgent 后台服务"
	if installed && running {
		detail = "macOS LaunchAgent 后台服务运行中（开机/登录自动拉起）"
	} else if installed {
		detail = "macOS LaunchAgent 已注册（当前已停止）"
	}

	return m.enrichStatus(ServiceStatus{
		Supported:      true,
		Platform:       "macos-launchd",
		ServiceName:    MacOSLabel,
		Installed:      installed,
		Running:        running,
		AutoStart:      installed,
		UserAutoStart:  installed,
		Elevated:       IsElevated(),
		ConfigPath:     m.ConfigPath,
		LogPath:        m.LogPath,
		ExecutablePath: m.ExePath,
		Detail:         detail,
	})
}

func (m *Manager) Install() (ServiceStatus, error) {
	if err := m.requireServiceBinary(); err != nil {
		return m.Status(), err
	}
	_, _ = m.StopStandalone()
	plist := m.plistPath()
	if err := os.MkdirAll(filepath.Dir(plist), 0o755); err != nil {
		return m.Status(), err
	}
	if err := os.MkdirAll(filepath.Dir(m.LogPath), 0o755); err != nil {
		return m.Status(), err
	}
	content, err := m.RenderLaunchdPlist()
	if err != nil {
		return m.Status(), err
	}
	_ = exec.Command("launchctl", "unload", "-w", plist).Run()
	if err := os.WriteFile(plist, []byte(content), 0o644); err != nil {
		return m.Status(), fmt.Errorf("write launchd plist: %w", err)
	}
	if out, err := exec.Command("launchctl", "load", "-w", plist).CombinedOutput(); err != nil {
		return m.Status(), fmt.Errorf("launchctl load failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return m.Status(), nil
}

func (m *Manager) Uninstall() (ServiceStatus, error) {
	plist := m.plistPath()
	_ = exec.Command("launchctl", "unload", "-w", plist).Run()
	_ = os.Remove(plist)
	return m.Status(), nil
}

func (m *Manager) Start() (ServiceStatus, error) {
	if err := m.requireServiceBinary(); err != nil {
		return m.Status(), err
	}
	_, _ = m.StopStandalone()
	if err := exec.Command("launchctl", "start", MacOSLabel).Run(); err != nil {
		return m.Install()
	}
	return m.Status(), nil
}

func (m *Manager) Stop() (ServiceStatus, error) {
	_ = exec.Command("launchctl", "stop", MacOSLabel).Run()
	return m.Status(), nil
}

func (m *Manager) SetUserAutoStart(enabled bool) (ServiceStatus, error) {
	if enabled {
		return m.Install()
	}
	return m.Uninstall()
}

// RunAsWindowsService is unsupported on macOS.
func RunAsWindowsService(_ string) error {
	return fmt.Errorf("windows service runner is only available on windows")
}
