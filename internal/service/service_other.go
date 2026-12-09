//go:build !windows && !darwin && !linux

package service

import "errors"

func IsWindowsService() bool { return false }
func IsElevated() bool       { return false }

func (m *Manager) Status() ServiceStatus {
	return m.enrichStatus(ServiceStatus{
		Supported:      false,
		Platform:       "unsupported",
		ServiceName:    ServiceName,
		ConfigPath:     m.ConfigPath,
		LogPath:        m.LogPath,
		ExecutablePath: m.ExePath,
		Detail:         "当前操作系统不支持内置后台服务注册，请使用系统自带 init/rc 脚本运行",
	})
}

func (m *Manager) Install() (ServiceStatus, error) {
	return m.Status(), errors.New("service registration not supported on this OS")
}

func (m *Manager) Uninstall() (ServiceStatus, error) {
	return m.Status(), errors.New("service registration not supported on this OS")
}

func (m *Manager) Start() (ServiceStatus, error) {
	return m.Status(), errors.New("service control not supported on this OS")
}

func (m *Manager) Stop() (ServiceStatus, error) {
	return m.Status(), errors.New("service control not supported on this OS")
}

func (m *Manager) SetUserAutoStart(_ bool) (ServiceStatus, error) {
	return m.Status(), errors.New("user autostart not supported on this OS")
}

func RunAsWindowsService(_ string) error {
	return errors.New("windows service runner is only available on windows")
}
