package browser

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// BrowserProfileConfig describes an isolated, leak-hardened browser profile bound to a single RelayMesh exit node.
type BrowserProfileConfig struct {
	NodeID          string   `json:"nodeId"`
	NodeName        string   `json:"nodeName"`
	ExitIP          string   `json:"exitIp"`
	LocalPort       int      `json:"localPort,omitempty"`
	ProxyURL        string   `json:"proxyUrl"`
	UserDataDir     string   `json:"userDataDir"`
	DisableWebRTC   bool     `json:"disableWebRTC"`
	CustomUserAgent string   `json:"customUserAgent,omitempty"`
	Timezone        string   `json:"timezone,omitempty"`
	Language        string   `json:"language,omitempty"`
	StartURL        string   `json:"startUrl,omitempty"`
	InjectBadge     bool     `json:"injectBadge"`
	ExtraArgs       []string `json:"extraArgs,omitempty"`
	BrowserPath     string   `json:"browserPath,omitempty"`
	BrowserID       string   `json:"browserId,omitempty"`
}

// EffectiveLocalPort resolves the proxy port from LocalPort or ProxyURL.
func (c BrowserProfileConfig) EffectiveLocalPort() int {
	if c.LocalPort > 0 {
		return c.LocalPort
	}
	if c.ProxyURL == "" {
		return 0
	}
	u, err := url.Parse(c.ProxyURL)
	if err != nil {
		return 0
	}
	_, portStr, err := net.SplitHostPort(u.Host)
	if err != nil {
		return 0
	}
	p, err := strconv.Atoi(portStr)
	if err != nil || p < 0 {
		return 0
	}
	return p
}

// EffectiveNodeName returns a human-readable node label falling back to NodeID.
func (c BrowserProfileConfig) EffectiveNodeName() string {
	if strings.TrimSpace(c.NodeName) != "" {
		return strings.TrimSpace(c.NodeName)
	}
	if strings.TrimSpace(c.NodeID) != "" {
		return strings.TrimSpace(c.NodeID)
	}
	return "unknown-node"
}

// WriteChromiumPreferences ensures UserDataDir/Default/Preferences exists and merges
// RelayMesh anti-leak (WebRTC non-proxied UDP blocking, DNS prefetch disable), language,
// and first-run suppression settings without erasing existing profile data.
func WriteChromiumPreferences(cfg BrowserProfileConfig) (string, error) {
	if strings.TrimSpace(cfg.UserDataDir) == "" {
		return "", fmt.Errorf("browser userDataDir must not be empty")
	}
	absDir, err := filepath.Abs(cfg.UserDataDir)
	if err != nil {
		return "", fmt.Errorf("resolve userDataDir: %w", err)
	}
	defaultDir := filepath.Join(absDir, "Default")
	if err := os.MkdirAll(defaultDir, 0o755); err != nil {
		return "", fmt.Errorf("create chromium Default dir: %w", err)
	}

	// Touch "First Run" sentinel so Chromium skips its initial setup dialog.
	firstRunPath := filepath.Join(absDir, "First Run")
	if _, statErr := os.Stat(firstRunPath); os.IsNotExist(statErr) {
		_ = os.WriteFile(firstRunPath, []byte{}, 0o644)
	}

	prefsPath := filepath.Join(defaultDir, "Preferences")
	prefs := make(map[string]any)
	if raw, readErr := os.ReadFile(prefsPath); readErr == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &prefs)
	}

	// Suppress first-run popups, welcome pages, and default-browser nags.
	browserSec := ensureMap(prefs, "browser")
	browserSec["check_default_browser"] = false
	browserSec["has_seen_welcome_page"] = true

	distSec := ensureMap(prefs, "distribution")
	distSec["skip_first_run_ui"] = true
	distSec["suppress_first_run_default_browser_prompt"] = true
	distSec["make_chrome_default"] = false
	distSec["make_chrome_default_for_user"] = false

	profileSec := ensureMap(prefs, "profile")
	profileSec["exit_type"] = "Normal"
	profileSec["exited_cleanly"] = true

	prefs["first_run_tabs"] = []string{}

	// Prevent background DNS prefetching / network prediction leaks.
	dnsPrefetch := ensureMap(prefs, "dns_prefetching")
	dnsPrefetch["enabled"] = false

	netSec := ensureMap(prefs, "net")
	netSec["network_prediction_options"] = 2 // NETWORK_PREDICTION_NEVER

	if cfg.DisableWebRTC {
		webrtcSec := ensureMap(prefs, "webrtc")
		webrtcSec["ip_handling_policy"] = "disable_non_proxied_udp"
		webrtcSec["multiple_routes_enabled"] = false
		webrtcSec["nonproxied_udp_enabled"] = false
	}

	if lang := strings.TrimSpace(cfg.Language); lang != "" {
		intlSec := ensureMap(prefs, "intl")
		intlSec["accept_languages"] = lang
	}

	if cfg.InjectBadge {
		extSec := ensureMap(prefs, "extensions")
		uiSec := ensureMap(extSec, "ui")
		uiSec["developer_mode"] = true
	}

	encoded, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal chromium preferences: %w", err)
	}
	if err := os.WriteFile(prefsPath, encoded, 0o644); err != nil {
		return "", fmt.Errorf("write chromium preferences: %w", err)
	}
	return prefsPath, nil
}

// BuildChromiumArgs builds hardened CLI flags for Chromium/Chrome/Edge/Brave enforcing
// profile isolation, zero local DNS leaks, optional WebRTC blocking, and MV3 badge loading.
func BuildChromiumArgs(cfg BrowserProfileConfig, badgeExtDir string) []string {
	userDataDir := cfg.UserDataDir
	if abs, err := filepath.Abs(userDataDir); err == nil && userDataDir != "" {
		userDataDir = abs
	}

	args := make([]string, 0, 20+len(cfg.ExtraArgs))
	if userDataDir != "" {
		args = append(args, "--user-data-dir="+userDataDir)
	}

	if proxy := strings.TrimSpace(cfg.ProxyURL); proxy != "" {
		args = append(args,
			"--proxy-server="+proxy,
			"--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1",
		)
	}

	// Hardened anti-leak & quiet startup flags.
	args = append(args,
		"--new-window",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-sync",
		"--metrics-recording-only",
		"--disable-component-update",
		"--disable-domain-reliability",
		"--disable-features=AsyncDns,DnsOverHttps",
	)

	if cfg.DisableWebRTC {
		args = append(args,
			"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
			"--enforce-webrtc-ip-permission-check",
		)
	}

	if ua := strings.TrimSpace(cfg.CustomUserAgent); ua != "" {
		args = append(args, "--user-agent="+ua)
	}
	if lang := strings.TrimSpace(cfg.Language); lang != "" {
		args = append(args, "--lang="+lang)
	}
	if cfg.InjectBadge && strings.TrimSpace(badgeExtDir) != "" {
		extPath := badgeExtDir
		if abs, err := filepath.Abs(extPath); err == nil {
			extPath = abs
		}
		args = append(args, "--load-extension="+extPath)
	}

	for _, extra := range cfg.ExtraArgs {
		if trimmed := strings.TrimSpace(extra); trimmed != "" {
			args = append(args, trimmed)
		}
	}

	if startURL := strings.TrimSpace(cfg.StartURL); startURL != "" {
		args = append(args, startURL)
	}

	return args
}

// BuildBrowserEnv constructs the child process environment with optional timezone and RelayMesh metadata.
func BuildBrowserEnv(baseEnv []string, cfg BrowserProfileConfig) []string {
	overrides := map[string]string{
		"RELAYMESH_NODE_ID":   cfg.NodeID,
		"RELAYMESH_NODE_NAME": cfg.EffectiveNodeName(),
		"RELAYMESH_EXIT_IP":   cfg.ExitIP,
		"RELAYMESH_PROXY_URL": cfg.ProxyURL,
	}
	if tz := strings.TrimSpace(cfg.Timezone); tz != "" {
		overrides["TZ"] = tz
	}
	return MergeEnv(baseEnv, overrides)
}

// MergeEnv merges override variables into baseEnv, replacing existing keys (case-insensitive for compatibility on Windows).
func MergeEnv(baseEnv []string, overrides map[string]string) []string {
	if len(overrides) == 0 {
		out := make([]string, len(baseEnv))
		copy(out, baseEnv)
		return out
	}
	overrideUpper := make(map[string]string, len(overrides))
	for k := range overrides {
		overrideUpper[strings.ToUpper(k)] = k
	}

	result := make([]string, 0, len(baseEnv)+len(overrides))
	for _, kv := range baseEnv {
		idx := strings.IndexByte(kv, '=')
		if idx <= 0 {
			result = append(result, kv)
			continue
		}
		key := kv[:idx]
		if _, replaced := overrideUpper[strings.ToUpper(key)]; replaced {
			continue
		}
		result = append(result, kv)
	}
	for k, v := range overrides {
		result = append(result, k+"="+v)
	}
	return result
}

// WriteFirefoxPreferences creates a hardened Firefox user.js for fallback Firefox launches.
func WriteFirefoxPreferences(cfg BrowserProfileConfig) (string, error) {
	if strings.TrimSpace(cfg.UserDataDir) == "" {
		return "", fmt.Errorf("browser userDataDir must not be empty")
	}
	absDir, err := filepath.Abs(cfg.UserDataDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("// Generated by RelayMesh anti-leak isolation\n")
	if cfg.DisableWebRTC {
		b.WriteString("user_pref(\"media.peerconnection.enabled\", false);\n")
	}
	if u, err := url.Parse(cfg.ProxyURL); err == nil && u.Hostname() != "" {
		port := cfg.EffectiveLocalPort()
		b.WriteString("user_pref(\"network.proxy.type\", 1);\n")
		if strings.HasPrefix(strings.ToLower(u.Scheme), "socks") {
			b.WriteString(fmt.Sprintf("user_pref(\"network.proxy.socks\", %q);\n", u.Hostname()))
			b.WriteString(fmt.Sprintf("user_pref(\"network.proxy.socks_port\", %d);\n", port))
			b.WriteString("user_pref(\"network.proxy.socks_version\", 5);\n")
			b.WriteString("user_pref(\"network.proxy.socks_remote_dns\", true);\n")
		} else {
			b.WriteString(fmt.Sprintf("user_pref(\"network.proxy.http\", %q);\n", u.Hostname()))
			b.WriteString(fmt.Sprintf("user_pref(\"network.proxy.http_port\", %d);\n", port))
			b.WriteString(fmt.Sprintf("user_pref(\"network.proxy.ssl\", %q);\n", u.Hostname()))
			b.WriteString(fmt.Sprintf("user_pref(\"network.proxy.ssl_port\", %d);\n", port))
		}
		b.WriteString("user_pref(\"network.trr.mode\", 5);\n")
	}
	if ua := strings.TrimSpace(cfg.CustomUserAgent); ua != "" {
		b.WriteString(fmt.Sprintf("user_pref(\"general.useragent.override\", %q);\n", ua))
	}
	if lang := strings.TrimSpace(cfg.Language); lang != "" {
		b.WriteString(fmt.Sprintf("user_pref(\"intl.accept_languages\", %q);\n", lang))
	}

	userJS := filepath.Join(absDir, "user.js")
	if err := os.WriteFile(userJS, []byte(b.String()), 0o644); err != nil {
		return "", err
	}
	return userJS, nil
}

// BuildFirefoxArgs builds isolated profile flags for Mozilla Firefox.
func BuildFirefoxArgs(cfg BrowserProfileConfig) []string {
	absDir := cfg.UserDataDir
	if abs, err := filepath.Abs(absDir); err == nil && absDir != "" {
		absDir = abs
	}
	args := []string{"-no-remote", "-profile", absDir}
	for _, extra := range cfg.ExtraArgs {
		if trimmed := strings.TrimSpace(extra); trimmed != "" {
			args = append(args, trimmed)
		}
	}
	if startURL := strings.TrimSpace(cfg.StartURL); startURL != "" {
		args = append(args, startURL)
	}
	return args
}

func ensureMap(parent map[string]any, key string) map[string]any {
	if existing, ok := parent[key]; ok {
		if m, ok := existing.(map[string]any); ok {
			return m
		}
	}
	m := make(map[string]any)
	parent[key] = m
	return m
}
