package appruntime

import (
	"fmt"
	"runtime"
	"strings"
)

// AppTemplate category constants.
const (
	CategoryBrowser = "browser"
	CategoryCLI     = "cli"
	CategoryScript  = "script"
	CategoryDesktop = "desktop"
	CategoryCustom  = "custom"
)

// AdapterMode constants control how proxy routing is injected into launched apps.
const (
	AdapterModeBrowser = "browser"
	AdapterModeArg     = "arg"
	AdapterModeEnv     = "env"
	AdapterModeUnified = "unified"
)

// Instance status constants.
const (
	StatusRunning = "running"
	StatusStopped = "stopped"
	StatusError   = "error"
)

// BrowserOptions configures anti-leak browser isolation behavior for browser-mode templates.
type BrowserOptions struct {
	BrowserID       string `json:"browserId,omitempty"`
	DisableWebRTC   bool   `json:"disableWebRTC"`
	InjectBadge     bool   `json:"injectBadge"`
	CustomUserAgent string `json:"customUserAgent,omitempty"`
	Timezone        string `json:"timezone,omitempty"`
	Language        string `json:"language,omitempty"`
	StartURL        string `json:"startUrl,omitempty"`
}

// AppTemplate defines a launchable application recipe (built-in or user-registered).
type AppTemplate struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Category        string            `json:"category"` // "browser"|"cli"|"script"|"desktop"|"custom"
	Icon            string            `json:"icon"`
	Description     string            `json:"description"`
	Executable      string            `json:"executable"`
	ArgsTemplate    []string          `json:"argsTemplate"`
	EnvTemplate     map[string]string `json:"envTemplate"`
	AdapterMode     string            `json:"adapterMode"` // "browser"|"arg"|"env"|"unified"
	IsolatedProfile bool              `json:"isolatedProfile"`
	Builtin         bool              `json:"builtin"`
	BrowserOptions  *BrowserOptions   `json:"browserOptions,omitempty"`
}

// AppInstance represents a live or recently exited child process bound to a remote RelayMesh node.
type AppInstance struct {
	InstanceID   string `json:"instanceId"`
	AppID        string `json:"appId"`
	AppName      string `json:"appName"`
	Category     string `json:"category"`
	NodeID       string `json:"nodeId"`
	NodeName     string `json:"nodeName"`
	ExitIP       string `json:"exitIp"`
	LocalPort    int    `json:"localPort"`
	ProxyURL     string `json:"proxyUrl"`
	HTTPProxyURL string `json:"httpProxyUrl"`
	PID          int    `json:"pid"`
	Status       string `json:"status"`
	StartedAt    int64  `json:"startedAt"`
	StoppedAt    int64  `json:"stoppedAt,omitempty"`
	ProfileDir   string `json:"profileDir,omitempty"`
	WindowTitle  string `json:"windowTitle,omitempty"`
	Error        string `json:"error,omitempty"`
}

// ChannelBindInfo carries decoupled remote node & local proxy binding metadata for launching an app.
type ChannelBindInfo struct {
	NodeID          string `json:"nodeId"`
	NodeName        string `json:"nodeName"`
	ExitIP          string `json:"exitIp"`
	LocalPort       int    `json:"localPort"`
	ProxyURL        string `json:"proxyUrl"`
	SocksURL        string `json:"socksUrl,omitempty"`
	HTTPProxyURL    string `json:"httpProxyUrl,omitempty"`
	UnifiedProxyURL string `json:"unifiedProxyUrl,omitempty"`
}

// Normalized fills in derived proxy URLs and fallback display labels from LocalPort/NodeID.
func (b ChannelBindInfo) Normalized() ChannelBindInfo {
	out := b
	if strings.TrimSpace(out.NodeName) == "" {
		out.NodeName = out.NodeID
	}
	if out.LocalPort > 0 {
		if strings.TrimSpace(out.ProxyURL) == "" {
			out.ProxyURL = fmt.Sprintf("socks5://127.0.0.1:%d", out.LocalPort)
		}
		if strings.TrimSpace(out.SocksURL) == "" {
			out.SocksURL = fmt.Sprintf("socks5h://127.0.0.1:%d", out.LocalPort)
		}
		if strings.TrimSpace(out.HTTPProxyURL) == "" {
			out.HTTPProxyURL = fmt.Sprintf("http://127.0.0.1:%d", out.LocalPort)
		}
	} else {
		if strings.TrimSpace(out.SocksURL) == "" {
			out.SocksURL = out.ProxyURL
		}
		if strings.TrimSpace(out.HTTPProxyURL) == "" {
			out.HTTPProxyURL = out.ProxyURL
		}
	}
	return out
}

// Clone returns a deep copy of an AppTemplate to avoid shared slice/map mutation.
func (t AppTemplate) Clone() AppTemplate {
	cp := t
	if t.ArgsTemplate != nil {
		cp.ArgsTemplate = make([]string, len(t.ArgsTemplate))
		copy(cp.ArgsTemplate, t.ArgsTemplate)
	} else {
		cp.ArgsTemplate = []string{}
	}
	if t.EnvTemplate != nil {
		cp.EnvTemplate = make(map[string]string, len(t.EnvTemplate))
		for k, v := range t.EnvTemplate {
			cp.EnvTemplate[k] = v
		}
	} else {
		cp.EnvTemplate = map[string]string{}
	}
	if t.BrowserOptions != nil {
		bo := *t.BrowserOptions
		cp.BrowserOptions = &bo
	}
	return cp
}

// BuiltinTemplates returns the canonical built-in app templates shipped with RelayMesh.
func BuiltinTemplates() []AppTemplate {
	termExe := "/bin/bash"
	termArgs := []string{
		"-c",
		`printf '\033]0;RelayMesh | {{NODE_NAME}} ({{EXIT_IP}}) :{{PORT}}\007'; echo "RelayMesh Channel Ready: {{NODE_NAME}} -> {{PROXY_URL}}"; exec ${SHELL:-/bin/bash}`,
	}
	curlExe := "curl"
	pythonExe := "python3"

	if runtime.GOOS == "windows" {
		termExe = "powershell.exe"
		termArgs = []string{
			"-NoLogo",
			"-NoExit",
			"-Command",
			"$Host.UI.RawUI.WindowTitle = 'RelayMesh | {{NODE_NAME}} ({{EXIT_IP}}) :{{PORT}}'; Write-Host 'RelayMesh Channel Ready: {{NODE_NAME}} ({{EXIT_IP}}) -> {{PROXY_URL}}' -ForegroundColor Cyan",
		}
		curlExe = "curl.exe"
		pythonExe = "python"
	}

	return []AppTemplate{
		{
			ID:              "builtin-browser",
			Name:            "隔离浏览器组件",
			Category:        CategoryBrowser,
			Icon:            "globe",
			Description:     "自动调用内置或本机 Chrome/Edge/Chromium，独立隔离 Profile、强制阻断 WebRTC 与本地 DNS 泄露，并自动注入节点状态角标。",
			Executable:      "",
			ArgsTemplate:    []string{},
			EnvTemplate:     map[string]string{},
			AdapterMode:     AdapterModeBrowser,
			IsolatedProfile: true,
			Builtin:         true,
			BrowserOptions: &BrowserOptions{
				DisableWebRTC: true,
				InjectBadge:   true,
				StartURL:      "https://ip.sb",
			},
		},
		{
			ID:              "builtin-edge-browser",
			Name:            "Edge 隔离窗口",
			Category:        CategoryBrowser,
			Icon:            "compass",
			Description:     "使用 Microsoft Edge 启动独立通道隔离窗口，自带防泄露策略与远程节点状态角标。",
			Executable:      "",
			ArgsTemplate:    []string{},
			EnvTemplate:     map[string]string{},
			AdapterMode:     AdapterModeBrowser,
			IsolatedProfile: true,
			Builtin:         true,
			BrowserOptions: &BrowserOptions{
				BrowserID:     "edge",
				DisableWebRTC: true,
				InjectBadge:   true,
				StartURL:      "https://ip.sb",
			},
		},
		{
			ID:           "builtin-proxy-terminal",
			Name:         "代理终端",
			Category:     CategoryCLI,
			Icon:         "terminal",
			Description:  "启动预注入 HTTP_PROXY / HTTPS_PROXY / ALL_PROXY / RELAYMESH_NODE_ID 环境变量的隔离终端窗口。",
			Executable:   termExe,
			ArgsTemplate: termArgs,
			EnvTemplate: map[string]string{
				"HTTP_PROXY":                  "{{HTTP_PROXY_URL}}",
				"HTTPS_PROXY":                 "{{HTTP_PROXY_URL}}",
				"ALL_PROXY":                   "{{SOCKS_URL}}",
				"http_proxy":                  "{{HTTP_PROXY_URL}}",
				"https_proxy":                 "{{HTTP_PROXY_URL}}",
				"all_proxy":                   "{{SOCKS_URL}}",
				"RELAYMESH_NODE_ID":           "{{NODE_ID}}",
				"RELAYMESH_NODE_NAME":         "{{NODE_NAME}}",
				"RELAYMESH_EXIT_IP":           "{{EXIT_IP}}",
				"RELAYMESH_PORT":              "{{PORT}}",
				"RELAYMESH_PROXY_URL":         "{{PROXY_URL}}",
				"RELAYMESH_UNIFIED_PROXY_URL": "{{UNIFIED_PROXY_URL}}",
			},
			AdapterMode:     AdapterModeEnv,
			IsolatedProfile: false,
			Builtin:         true,
		},
		{
			ID:           "builtin-curl-check",
			Name:         "通道连通性检测",
			Category:     CategoryCLI,
			Icon:         "activity",
			Description:  "通过节点专属代理端口执行 cURL 出口 IP 与响应验证。",
			Executable:   curlExe,
			ArgsTemplate: []string{"-sS", "--max-time", "15", "-x", "{{SOCKS_URL}}", "https://ipinfo.io/json"},
			EnvTemplate: map[string]string{
				"ALL_PROXY":         "{{SOCKS_URL}}",
				"RELAYMESH_NODE_ID": "{{NODE_ID}}",
			},
			AdapterMode:     AdapterModeArg,
			IsolatedProfile: false,
			Builtin:         true,
		},
		{
			ID:           "builtin-python-runner",
			Name:         "Python 代理运行环境",
			Category:     CategoryScript,
			Icon:         "code",
			Description:  "预注入代理环境变量的 Python 运行环境，便于运行自动化脚本、爬虫与采集任务。",
			Executable:   pythonExe,
			ArgsTemplate: []string{"-i", "-c", "import os; print('RelayMesh Python Channel Ready:', os.environ.get('RELAYMESH_NODE_NAME'), os.environ.get('ALL_PROXY'))"},
			EnvTemplate: map[string]string{
				"HTTP_PROXY":                  "{{HTTP_PROXY_URL}}",
				"HTTPS_PROXY":                 "{{HTTP_PROXY_URL}}",
				"ALL_PROXY":                   "{{SOCKS_URL}}",
				"http_proxy":                  "{{HTTP_PROXY_URL}}",
				"https_proxy":                 "{{HTTP_PROXY_URL}}",
				"all_proxy":                   "{{SOCKS_URL}}",
				"PYTHONUNBUFFERED":            "1",
				"RELAYMESH_NODE_ID":           "{{NODE_ID}}",
				"RELAYMESH_NODE_NAME":         "{{NODE_NAME}}",
				"RELAYMESH_EXIT_IP":           "{{EXIT_IP}}",
				"RELAYMESH_PORT":              "{{PORT}}",
				"RELAYMESH_PROXY_URL":         "{{PROXY_URL}}",
				"RELAYMESH_UNIFIED_PROXY_URL": "{{UNIFIED_PROXY_URL}}",
			},
			AdapterMode:     AdapterModeEnv,
			IsolatedProfile: false,
			Builtin:         true,
		},
	}
}
