//go:build linux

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

const systemdUnitTemplate = `[Unit]
Description={{.Description}}
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart="{{.ExePath}}" --service --config "{{.ConfigPath}}"
Restart=always
RestartSec=3
StandardOutput=append:{{.LogPath}}
StandardError=append:{{.LogPath}}

[Install]
WantedBy={{.WantedBy}}
`

// IsWindowsService always returns false on Linux.
func IsWindowsService() bool { return false }

// IsElevated reports whether the current Linux process runs as root.
func IsElevated() bool { return os.Geteuid() == 0 }

func (m *Manager) useSystemScope() bool {
	return IsElevated()
}

func (m *Manager) unitPath() string {
	if m.useSystemScope() {
		return filepath.Join("/etc/systemd/system", LinuxUnitName+".service")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "systemd", "user", LinuxUnitName+".service")
}

func (m *Manager) systemctl(args ...string) *exec.Cmd {
	if !m.useSystemScope() {
		args = append([]string{"--user"}, args...)
	}
	return exec.Command("systemctl", args...)
}

// RenderSystemdUnit renders the systemd unit file content.
func (m *Manager) RenderSystemdUnit() (string, error) {
	wantedBy := "default.target"
	if m.useSystemScope() {
		wantedBy = "multi-user.target"
	}
	tmpl, err := template.New("systemd").Parse(systemdUnitTemplate)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	err = tmpl.Execute(&buf, map[string]string{
		"Description": ServiceDescription,
		"ExePath":     m.ExePath,
		"ConfigPath":  m.ConfigPath,
		"LogPath":     m.LogPath,
		"WantedBy":    wantedBy,
	})
	return buf.String(), err
}

func (m *Manager) Status() ServiceStatus {
	unit := m.unitPath()
	_, statErr := os.Stat(unit)
	installed := statErr == nil

	running := false
	autoStart := false
	if installed {
		if out, err := m.systemctl("is-active", LinuxUnitName).Output(); err == nil {
			running = strings.TrimSpace(string(out)) == "active"
		}
		if out, err := m.systemctl("is-enabled", LinuxUnitName).Output(); err == nil {
			autoStart = strings.TrimSpace(string(out)) == "enabled"
		}
	}

	scope := "用户级"
	if m.useSystemScope() {
		scope = "系统级"
	}
	detail := fmt.Sprintf("尚未注册 Linux systemd (%s) 后台服务", scope)
	if installed && running {
		detail = fmt.Sprintf("Linux systemd (%s) 后台服务运行中", scope)
	} else if installed {
		detail = fmt.Sprintf("Linux systemd (%s) 已注册（当前已停止）", scope)
	}

	return m.enrichStatus(ServiceStatus{
		Supported:      true,
		Platform:       "linux-systemd",
		ServiceName:    LinuxUnitName,
		Installed:      installed,
		Running:        running,
		AutoStart:      autoStart,
		UserAutoStart:  !m.useSystemScope() && autoStart,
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
	unit := m.unitPath()
	if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
		return m.Status(), err
	}
	if err := os.MkdirAll(filepath.Dir(m.LogPath), 0o755); err != nil {
		return m.Status(), err
	}
	content, err := m.RenderSystemdUnit()
	if err != nil {
		return m.Status(), err
	}
	if err := os.WriteFile(unit, []byte(content), 0o644); err != nil {
		return m.Status(), fmt.Errorf("write systemd unit: %w", err)
	}
	_ = m.systemctl("daemon-reload").Run()
	if out, err := m.systemctl("enable", "--now", LinuxUnitName).CombinedOutput(); err != nil {
		return m.Status(), fmt.Errorf("systemctl enable --now failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return m.Status(), nil
}

func (m *Manager) Uninstall() (ServiceStatus, error) {
	_ = m.systemctl("disable", "--now", LinuxUnitName).Run()
	_ = os.Remove(m.unitPath())
	_ = m.systemctl("daemon-reload").Run()
	return m.Status(), nil
}

func (m *Manager) Start() (ServiceStatus, error) {
	if err := m.requireServiceBinary(); err != nil {
		return m.Status(), err
	}
	_, _ = m.StopStandalone()
	if out, err := m.systemctl("start", LinuxUnitName).CombinedOutput(); err != nil {
		return m.Status(), fmt.Errorf("systemctl start failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return m.Status(), nil
}

func (m *Manager) Stop() (ServiceStatus, error) {
	if out, err := m.systemctl("stop", LinuxUnitName).CombinedOutput(); err != nil {
		return m.Status(), fmt.Errorf("systemctl stop failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return m.Status(), nil
}

func (m *Manager) SetUserAutoStart(enabled bool) (ServiceStatus, error) {
	if enabled {
		return m.Install()
	}
	return m.Uninstall()
}

// RunAsWindowsService is unsupported on Linux.
func RunAsWindowsService(_ string) error {
	return fmt.Errorf("windows service runner is only available on windows")
}
