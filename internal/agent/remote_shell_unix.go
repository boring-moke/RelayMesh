//go:build !windows

package agent

import (
	"os"
	"os/exec"
)

func buildShellCommand() (*exec.Cmd, string) {
	if p, err := exec.LookPath("bash"); err == nil && p != "" {
		return exec.Command(p), "bash"
	}
	if _, err := os.Stat("/system/bin/sh"); err == nil {
		return exec.Command("/system/bin/sh"), "sh"
	}
	return exec.Command("/bin/sh"), "sh"
}
