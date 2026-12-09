package appcatalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Built-in official application service IDs.
const (
	AppExitProxy         = "exit-proxy"
	AppBuiltinBrowser    = "builtin-browser"
	AppBuiltinRemoteDesk = "builtin-remote-desktop"
	AppBuiltinRemoteCmd  = "builtin-remote-shell"
)

// AccessMode defines what kind of service or network target an Application Service exposes on an Exit node.
const (
	AccessModeEgressProxy    = "egress_proxy"           // Outbound Internet traffic (subject to Anti-SSRF)
	AccessModeRemoteDesktop  = "builtin_remote_desktop" // Built-in real-time screen+mouse+keyboard stream (+ optional RDP 3389 / VNC 5900 loopback tunnel)
	AccessModeRemoteShell    = "builtin_remote_shell"   // Built-in interactive command shell stream (+ optional SSH 22 loopback tunnel)
	AccessModeLoopbackTunnel = "loopback_tunnel"        // Localhost-only service on Exit PC (127.0.0.1:<allowedPort>)
	AccessModeLANTunnel      = "lan_tunnel"             // Specific pre-declared LAN/local target host + allowed ports
)

// RiskLevel communicates the security impact of authorizing an application on an Exit node.
const (
	RiskLow    = "low"
	RiskMedium = "medium"
	RiskHigh   = "high"
)

// Source identifies whether an application is built-in or loaded from a Master plugin.
const (
	SourceBuiltin = "builtin"
	SourcePlugin  = "plugin"
)

var validIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,62}$`)

// AppService describes an application service registered by the Master Console to the Relay Server
// and presented to Exit nodes for explicit opt-in/opt-out authorization.
type AppService struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Category       string   `json:"category"` // "network" | "browser" | "remote-access" | "web" | "database" | "file" | "custom"
	Icon           string   `json:"icon"`     // Lucide icon name hint
	Version        string   `json:"version"`
	Source         string   `json:"source"` // "builtin" | "plugin"
	PluginID       string   `json:"pluginId,omitempty"`
	Enabled        bool     `json:"enabled"`        // Master-side global toggle
	DefaultAllowed bool     `json:"defaultAllowed"` // Safe default when Exit node has not explicitly toggled this app
	RiskLevel      string   `json:"riskLevel"`      // "low" | "medium" | "high"
	AccessMode     string   `json:"accessMode"`     // "egress_proxy" | "loopback_tunnel" | "lan_tunnel"
	TargetHost     string   `json:"targetHost,omitempty"`
	TargetPort     int      `json:"targetPort,omitempty"`
	AllowedPorts   []int    `json:"allowedPorts,omitempty"`
	ProtocolHint   string   `json:"protocolHint,omitempty"` // "socks5-http" | "browser" | "rdp" | "vnc" | "ssh" | "http" | "tcp"
	ClientCommand  string   `json:"clientCommand,omitempty"`
	ClientArgs     []string `json:"clientArgs,omitempty"`
	UpdatedAt      int64    `json:"updatedAt"`
}

// CatalogSnapshot is the versioned application service list synced across Master -> Relay -> Exit nodes.
type CatalogSnapshot struct {
	Version   int64        `json:"version"`
	UpdatedAt int64        `json:"updatedAt"`
	Apps      []AppService `json:"apps"`
}

// BuiltinApps returns the canonical official built-in application services.
func BuiltinApps() []AppService {
	now := time.Now().UnixMilli()
	return []AppService{
		{
			ID:             AppExitProxy,
			Name:           "网络代理出口",
			Description:    "允许总控端通过本机出口转发公网 SOCKS5 / HTTP 代理流量（受 Anti-SSRF 私网护栏保护）。",
			Category:       "network",
			Icon:           "globe",
			Version:        "2.0.0",
			Source:         SourceBuiltin,
			Enabled:        true,
			DefaultAllowed: true,
			RiskLevel:      RiskLow,
			AccessMode:     AccessModeEgressProxy,
			ProtocolHint:   "socks5-http",
			UpdatedAt:      now,
		},
		{
			ID:             AppBuiltinBrowser,
			Name:           "隔离浏览器通道",
			Description:    "允许总控端绑定本机出口启动独立环境与零 DNS 泄漏的隔离浏览器窗口。",
			Category:       "browser",
			Icon:           "compass",
			Version:        "2.0.0",
			Source:         SourceBuiltin,
			Enabled:        true,
			DefaultAllowed: true,
			RiskLevel:      RiskLow,
			AccessMode:     AccessModeEgressProxy,
			ProtocolHint:   "browser",
			ClientCommand:  "builtin-browser",
			UpdatedAt:      now,
		},
		{
			ID:             AppBuiltinRemoteDesk,
			Name:           "内置远程桌面控制",
			Description:    "内置加密远程桌面：支持实时桌面控制、双向剪贴板、中文输入法共享与系统声音同步，需本机专属设备码与动态连接密钥双重校验。默认关闭，关闭授权后立即安全切断所有活跃连接。",
			Category:       "remote-access",
			Icon:           "monitor",
			Version:        "2.0.0",
			Source:         SourceBuiltin,
			Enabled:        true,
			DefaultAllowed: false,
			RiskLevel:      RiskHigh,
			AccessMode:     AccessModeRemoteDesktop,
			TargetHost:     "127.0.0.1",
			TargetPort:     3389,
			AllowedPorts:   []int{3389, 5900},
			ProtocolHint:   "remote-desktop",
			ClientCommand:  "builtin-remote-desktop",
			UpdatedAt:      now,
		},
		{
			ID:             AppBuiltinRemoteCmd,
			Name:           "内置远程命令行控制",
			Description:    "独立加密远程命令行应用（PowerShell / Bash），需本机专属设备码与动态连接密钥校验，并可选直连本机 SSH (22)。默认关闭，撤回授权立即安全终止。",
			Category:       "remote-access",
			Icon:           "terminal",
			Version:        "2.0.0",
			Source:         SourceBuiltin,
			Enabled:        true,
			DefaultAllowed: false,
			RiskLevel:      RiskHigh,
			AccessMode:     AccessModeRemoteShell,
			TargetHost:     "127.0.0.1",
			TargetPort:     22,
			AllowedPorts:   []int{22, 2222},
			ProtocolHint:   "remote-shell",
			ClientCommand:  "builtin-remote-shell",
			UpdatedAt:      now,
		},
	}
}

// DefaultSnapshot returns the initial built-in catalog snapshot.
func DefaultSnapshot() CatalogSnapshot {
	now := time.Now().UnixMilli()
	return CatalogSnapshot{
		Version:   1,
		UpdatedAt: now,
		Apps:      BuiltinApps(),
	}
}

// Normalize validates and sanitizes an AppService definition (for both built-ins and third-party plugins).
func (a AppService) Normalize() (AppService, error) {
	out := a
	out.ID = strings.ToLower(strings.TrimSpace(out.ID))
	if !validIDPattern.MatchString(out.ID) {
		return AppService{}, fmt.Errorf("invalid app id %q (must match ^[a-z0-9][a-z0-9._-]{1,62}$)", a.ID)
	}
	out.Name = strings.TrimSpace(out.Name)
	if out.Name == "" {
		return AppService{}, errors.New("app name is required")
	}
	out.Description = strings.TrimSpace(out.Description)
	out.Category = strings.ToLower(strings.TrimSpace(out.Category))
	if out.Category == "" {
		out.Category = "custom"
	}
	out.Icon = strings.TrimSpace(out.Icon)
	if out.Icon == "" {
		out.Icon = "plug"
	}
	out.Version = strings.TrimSpace(out.Version)
	if out.Version == "" {
		out.Version = "1.0.0"
	}
	if out.Source != SourceBuiltin {
		out.Source = SourcePlugin
	}
	switch strings.ToLower(strings.TrimSpace(out.RiskLevel)) {
	case RiskLow:
		out.RiskLevel = RiskLow
	case RiskMedium:
		out.RiskLevel = RiskMedium
	case RiskHigh:
		out.RiskLevel = RiskHigh
	default:
		if out.AccessMode == AccessModeEgressProxy {
			out.RiskLevel = RiskLow
		} else {
			out.RiskLevel = RiskHigh
		}
	}

	switch strings.ToLower(strings.TrimSpace(out.AccessMode)) {
	case AccessModeEgressProxy:
		out.AccessMode = AccessModeEgressProxy
	case AccessModeRemoteDesktop:
		out.AccessMode = AccessModeRemoteDesktop
		out.TargetHost = "127.0.0.1"
	case AccessModeRemoteShell:
		out.AccessMode = AccessModeRemoteShell
		out.TargetHost = "127.0.0.1"
	case AccessModeLoopbackTunnel:
		out.AccessMode = AccessModeLoopbackTunnel
		out.TargetHost = "127.0.0.1"
	case AccessModeLANTunnel:
		out.AccessMode = AccessModeLANTunnel
		out.TargetHost = strings.TrimSpace(out.TargetHost)
		if out.TargetHost == "" {
			out.TargetHost = "127.0.0.1"
		}
	default:
		if out.TargetPort > 0 {
			out.AccessMode = AccessModeLoopbackTunnel
			out.TargetHost = "127.0.0.1"
		} else {
			out.AccessMode = AccessModeEgressProxy
		}
	}

	// Sanitize and deduplicate allowed ports for tunnel and remote-control services.
	if out.AccessMode == AccessModeLoopbackTunnel || out.AccessMode == AccessModeLANTunnel ||
		out.AccessMode == AccessModeRemoteDesktop || out.AccessMode == AccessModeRemoteShell {
		portSet := make(map[int]struct{})
		var ports []int
		addPort := func(p int) {
			if p < 1 || p > 65535 {
				return
			}
			if _, ok := portSet[p]; !ok {
				portSet[p] = struct{}{}
				ports = append(ports, p)
			}
		}
		if out.TargetPort > 0 {
			addPort(out.TargetPort)
		}
		for _, p := range out.AllowedPorts {
			addPort(p)
		}
		if len(ports) == 0 && (out.AccessMode == AccessModeLoopbackTunnel || out.AccessMode == AccessModeLANTunnel) {
			return AppService{}, fmt.Errorf("tunnel app %q must specify a valid targetPort (1-65535)", out.ID)
		}
		sort.Ints(ports)
		if out.TargetPort <= 0 && len(ports) > 0 {
			out.TargetPort = ports[0]
		}
		out.AllowedPorts = ports
		// Security baseline: third-party tunnel plugins default to NOT allowed until Exit explicitly enables them.
		if out.Source == SourcePlugin && out.RiskLevel == RiskHigh {
			out.DefaultAllowed = false
		}
	} else {
		out.TargetHost = ""
		out.TargetPort = 0
		out.AllowedPorts = nil
	}

	out.ProtocolHint = strings.ToLower(strings.TrimSpace(out.ProtocolHint))
	if out.ProtocolHint == "" {
		if out.AccessMode == AccessModeEgressProxy {
			out.ProtocolHint = "socks5-http"
		} else {
			out.ProtocolHint = "tcp"
		}
	}
	if out.UpdatedAt <= 0 {
		out.UpdatedAt = time.Now().UnixMilli()
	}
	return out, nil
}

// IsAppAllowed evaluates whether an Exit node's policy allows a given AppService.
// Explicit Exit user policy overrides AppService.DefaultAllowed.
// Disabled apps on the Master catalog are always denied.
func IsAppAllowed(app AppService, policies map[string]bool) bool {
	if !app.Enabled {
		return false
	}
	if policies != nil {
		if allowed, exists := policies[app.ID]; exists {
			return allowed
		}
	}
	return app.DefaultAllowed
}

// AllowedAppIDs returns the sorted list of app IDs currently authorized by this Exit node.
func AllowedAppIDs(catalog []AppService, policies map[string]bool) []string {
	var out []string
	for _, app := range catalog {
		if IsAppAllowed(app, policies) {
			out = append(out, app.ID)
		}
	}
	sort.Strings(out)
	return out
}

// ResolveAppTunnelTarget validates an incoming StreamKindAppTunnel request against the Exit node's
// synced AppService catalog and local consent policies, returning the strictly vetted dial host & port.
func ResolveAppTunnelTarget(catalog []AppService, policies map[string]bool, appID, reqHost string, reqPort uint16) (string, uint16, AppService, error) {
	id := strings.ToLower(strings.TrimSpace(appID))
	var found *AppService
	for i := range catalog {
		if catalog[i].ID == id {
			found = &catalog[i]
			break
		}
	}
	if found == nil {
		return "", 0, AppService{}, fmt.Errorf("unknown application service %q", appID)
	}
	if !found.Enabled {
		return "", 0, *found, fmt.Errorf("application service %q is disabled by master", found.ID)
	}
	if !IsAppAllowed(*found, policies) {
		return "", 0, *found, fmt.Errorf("node denied application %q (%s)", found.ID, found.Name)
	}

	switch found.AccessMode {
	case AccessModeRemoteDesktop, AccessModeRemoteShell:
		// Port 0 selects the built-in zero-config remote desktop / shell protocol directly inside node-service!
		if reqPort == 0 {
			return "builtin", 0, *found, nil
		}
		if !portAllowed(int(reqPort), found.TargetPort, found.AllowedPorts) {
			return "", 0, *found, fmt.Errorf("port %d not permitted for application %q", reqPort, found.ID)
		}
		return "127.0.0.1", reqPort, *found, nil

	case AccessModeLoopbackTunnel:
		port := int(reqPort)
		if port == 0 {
			port = found.TargetPort
		}
		if !portAllowed(port, found.TargetPort, found.AllowedPorts) {
			return "", 0, *found, fmt.Errorf("port %d not permitted for application %q", port, found.ID)
		}
		// Strictly pin to loopback IPv4 regardless of client-supplied host to prevent pivot abuse!
		return "127.0.0.1", uint16(port), *found, nil

	case AccessModeLANTunnel:
		port := int(reqPort)
		if port == 0 {
			port = found.TargetPort
		}
		if !portAllowed(port, found.TargetPort, found.AllowedPorts) {
			return "", 0, *found, fmt.Errorf("port %d not permitted for application %q", port, found.ID)
		}
		host := strings.TrimSpace(found.TargetHost)
		if host == "" {
			host = "127.0.0.1"
		}
		// If plugin specifies exact target host, strictly enforce it (ignore untrusted client host override).
		if reqHost != "" && !strings.EqualFold(reqHost, host) && !isLocalhostAlias(reqHost, host) {
			return "", 0, *found, fmt.Errorf("host %q not permitted for application %q (expected %s)", reqHost, found.ID, host)
		}
		return host, uint16(port), *found, nil

	default:
		return "", 0, *found, fmt.Errorf("application %q does not support direct tunnel access mode %q", found.ID, found.AccessMode)
	}
}

func portAllowed(port, defaultPort int, allowlist []int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	if len(allowlist) == 0 {
		return port == defaultPort
	}
	for _, p := range allowlist {
		if p == port {
			return true
		}
	}
	return false
}

func isLocalhostAlias(a, b string) bool {
	isLocal := func(h string) bool {
		h = strings.ToLower(strings.TrimSpace(h))
		if h == "localhost" {
			return true
		}
		ip := net.ParseIP(h)
		return ip != nil && ip.IsLoopback()
	}
	return isLocal(a) && isLocal(b)
}

// EncodeAppStreamHost packs appID and optional targetHost into StreamOpenReq.Host for StreamKindAppTunnel.
func EncodeAppStreamHost(appID, targetHost string) string {
	appID = strings.ToLower(strings.TrimSpace(appID))
	targetHost = strings.TrimSpace(targetHost)
	if targetHost == "" {
		return appID
	}
	return appID + "|" + targetHost
}

// DecodeAppStreamHost unpacks appID and optional targetHost from StreamOpenReq.Host.
func DecodeAppStreamHost(encoded string) (appID, targetHost string) {
	if idx := strings.IndexByte(encoded, '|'); idx >= 0 {
		return strings.ToLower(strings.TrimSpace(encoded[:idx])), strings.TrimSpace(encoded[idx+1:])
	}
	return strings.ToLower(strings.TrimSpace(encoded)), ""
}

// LoadPluginFile reads a single JSON plugin manifest (either a single AppService object or {"apps": [...]}).
func LoadPluginFile(path string) ([]AppService, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, nil
	}

	var out []AppService
	// Try bundle wrapper {"apps": [...]} first.
	var wrapper struct {
		PluginID string       `json:"pluginId"`
		Apps     []AppService `json:"apps"`
	}
	if err := json.Unmarshal(raw, &wrapper); err == nil && len(wrapper.Apps) > 0 {
		for _, item := range wrapper.Apps {
			item.Source = SourcePlugin
			if item.PluginID == "" {
				item.PluginID = wrapper.PluginID
			}
			norm, err := item.Normalize()
			if err != nil {
				return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
			}
			out = append(out, norm)
		}
		return out, nil
	}

	// Fallback: single AppService JSON object.
	var single AppService
	if err := json.Unmarshal(raw, &single); err != nil {
		return nil, fmt.Errorf("parse plugin %s: %w", filepath.Base(path), err)
	}
	single.Source = SourcePlugin
	norm, err := single.Normalize()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return []AppService{norm}, nil
}

// LoadPluginsDir scans dir for *.json application service plugin manifests.
func LoadPluginsDir(dir string) ([]AppService, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var all []AppService
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		items, err := LoadPluginFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue // Skip malformed plugin files cleanly without breaking built-ins
		}
		all = append(all, items...)
	}
	return all, nil
}

// SaveSnapshot atomically writes a CatalogSnapshot JSON file.
func SaveSnapshot(path string, snap CatalogSnapshot) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadSnapshot reads a persisted CatalogSnapshot JSON file.
func LoadSnapshot(path string) (CatalogSnapshot, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return CatalogSnapshot{}, err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var snap CatalogSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return CatalogSnapshot{}, err
	}
	return snap, nil
}
