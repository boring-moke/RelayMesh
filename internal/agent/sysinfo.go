package agent

import (
	"os"
	"runtime"
	"strings"
)

// SystemInfo holds host platform metadata reported by an exit agent during handshake.
type SystemInfo struct {
	OS       string
	Arch     string
	Hostname string
}

// CollectSystemInfo safely gathers OS, architecture, and hostname without failing.
func CollectSystemInfo() SystemInfo {
	hostname, err := os.Hostname()
	if err != nil || strings.TrimSpace(hostname) == "" {
		hostname = "unknown"
	} else {
		hostname = strings.TrimSpace(hostname)
	}
	return SystemInfo{
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
		Hostname: hostname,
	}
}
