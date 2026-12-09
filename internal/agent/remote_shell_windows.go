//go:build windows

package agent

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func buildShellCommand() (*exec.Cmd, string) {
	if p, err := exec.LookPath("powershell.exe"); err == nil && p != "" {
		cmd := exec.Command(p, "-NoLogo", "-NoProfile", "-NoExit", "-Command", "[Console]::OutputEncoding = [System.Text.Encoding]::UTF8; $OutputEncoding = [System.Text.Encoding]::UTF8")
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: windows.CREATE_NO_WINDOW,
		}
		return cmd, "powershell.exe"
	}
	cmd := exec.Command("cmd.exe", "/K", "chcp 65001 >nul")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	return cmd, "cmd.exe"
}
