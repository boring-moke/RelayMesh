package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/relaymesh/relaymesh/internal/agent"
	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/crypto"
)

const (
	// ServiceName is the canonical OS service identifier.
	ServiceName        = "RelayMeshNodeService"
	ServiceDisplayName = "RelayMesh Node Service"
	ServiceDescription = "RelayMesh distributed node reverse tunnel background service (TLS 1.3 + HMAC-SHA256)"
	MacOSLabel         = "com.relaymesh.node"
	LinuxUnitName      = "relaymesh-node-service"
)

// PersistentConfig is the unified JSON configuration shared by the RelayMesh Node Desktop UI,
// headless background OS service (--service), mobile NodeCore, and CLI (--config).
type PersistentConfig struct {
	RelayAddr            string          `json:"relayAddr"`
	AuthToken            string          `json:"authToken"`
	NodeID               string          `json:"nodeId"`
	NodeName             string          `json:"nodeName"`
	DeviceCode           string          `json:"deviceCode,omitempty"`
	RemotePasscodePolicy string          `json:"remotePasscodePolicy,omitempty"`
	PasscodeRotateSeq    int64           `json:"passcodeRotateSeq,omitempty"`
	RevokeSessionsSeq    int64           `json:"revokeSessionsSeq,omitempty"`
	Region               string          `json:"region"`
	Tags                 []string        `json:"tags"`
	PinnedSHA256         string          `json:"pinnedSha256"`
	InsecureSkipVerify   bool            `json:"insecureSkipVerify"`
	AllowPrivate         bool            `json:"allowPrivate"`
	BandwidthLimitKbps   int64           `json:"bandwidthLimitKbps"`
	MaxConcurrentStreams int             `json:"maxConcurrentStreams"`
	AutoConnectOnLaunch  bool            `json:"autoConnectOnLaunch"`
	AppPolicies          map[string]bool `json:"appPolicies,omitempty"`
}

// ServiceStatus describes the live OS background service, independent standalone daemon & autostart state.
type ServiceStatus struct {
	Supported          bool   `json:"supported"`
	Platform           string `json:"platform"` // "windows-scm" | "macos-launchd" | "linux-systemd" | "unsupported"
	ServiceName        string `json:"serviceName"`
	Installed          bool   `json:"installed"`
	Running            bool   `json:"running"`
	StandaloneRunning  bool   `json:"standaloneRunning"`
	StandalonePID      int    `json:"standalonePid"`
	Mode               string `json:"mode"` // "os-service" | "standalone" | "stopped"
	AutoStart          bool   `json:"autoStart"`
	UserAutoStart      bool   `json:"userAutoStart"`
	Elevated           bool   `json:"elevated"`
	ConfigPath         string `json:"configPath"`
	LogPath            string `json:"logPath"`
	ExecutablePath     string `json:"executablePath"`     // Path to the independent relaymesh-node-service binary
	ServiceBinaryFound bool   `json:"serviceBinaryFound"` // Whether relaymesh-node-service exists on disk
	UIBinaryPath       string `json:"uiBinaryPath"`       // Path to the separate RelayMesh-Node-UI binary
	Detail             string `json:"detail"`
}

// ServiceBinaryName returns the canonical standalone background service executable name for this OS.
func ServiceBinaryName() string {
	if runtime.GOOS == "windows" {
		return "relaymesh-node-service.exe"
	}
	return "relaymesh-node-service"
}

// FindServiceExecutable locates the independent relaymesh-node-service binary relative to uiExePath or PATH.
// The Desktop UI NEVER registers itself as a system service; it strictly delegates to relaymesh-node-service.
func FindServiceExecutable(uiExePath string) (string, bool) {
	for _, envKey := range []string{"RELAYMESH_NODE_SERVICE_BIN", "RELAYMESH_EXIT_SERVICE_BIN"} {
		if env := strings.TrimSpace(os.Getenv(envKey)); env != "" {
			if abs, err := filepath.Abs(env); err == nil {
				if st, err := os.Stat(abs); err == nil && !st.IsDir() {
					return abs, true
				}
			}
		}
	}

	binName := ServiceBinaryName()
	var candidates []string
	if strings.TrimSpace(uiExePath) != "" {
		if absUI, err := filepath.Abs(uiExePath); err == nil {
			uiDir := filepath.Dir(absUI)
			candidates = append(candidates,
				filepath.Join(uiDir, binName),
				filepath.Join(uiDir, "service", binName),
				filepath.Join(uiDir, "..", "service", binName),
				filepath.Join(uiDir, "..", "..", "dist", "node", binName),
				filepath.Join(uiDir, "..", "..", "..", "dist", "node", binName),
				filepath.Join(uiDir, "..", "..", "..", "..", "dist", "node", binName),
			)
		}
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		candidates = append(candidates,
			filepath.Join(wd, binName),
			filepath.Join(wd, "dist", "node", binName),
		)
	}

	for _, c := range candidates {
		clean := filepath.Clean(c)
		if st, err := os.Stat(clean); err == nil && !st.IsDir() {
			return clean, true
		}
	}

	if found, err := exec.LookPath(binName); err == nil && found != "" {
		if abs, err := filepath.Abs(found); err == nil {
			return abs, true
		}
		return found, true
	}

	if len(candidates) > 0 {
		return filepath.Clean(candidates[0]), false
	}
	return binName, false
}

// DefaultDataDir returns the persistent directory for RelayMesh Node config and service logs.
func DefaultDataDir() string {
	for _, envKey := range []string{"RELAYMESH_NODE_DATA_DIR", "RELAYMESH_AGENT_DATA_DIR"} {
		if env := strings.TrimSpace(os.Getenv(envKey)); env != "" {
			return env
		}
	}
	if runtime.GOOS == "windows" {
		if pd := strings.TrimSpace(os.Getenv("ProgramData")); pd != "" {
			// Prefer ProgramData when writable (shared cleanly between Windows SCM LocalSystem service and Desktop GUI!).
			dir := filepath.Join(pd, "RelayMeshNode")
			if err := os.MkdirAll(dir, 0o755); err == nil {
				testFile := filepath.Join(dir, ".writecheck")
				if wErr := os.WriteFile(testFile, []byte("ok"), 0o644); wErr == nil {
					_ = os.Remove(testFile)
					return dir
				}
			}
		}
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		return filepath.Join(".", ".relaymesh-node")
	}
	return filepath.Join(cfgDir, "RelayMeshNode")
}

// DefaultConfigPath returns the canonical node-config.json path.
func DefaultConfigPath(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = DefaultDataDir()
	}
	return filepath.Join(dataDir, "node-config.json")
}

// DefaultLogPath returns the background service log file path.
func DefaultLogPath(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = DefaultDataDir()
	}
	return filepath.Join(dataDir, "service.log")
}

// DefaultStatePath returns the live telemetry snapshot file path shared between background OS service and Desktop UI.
func DefaultStatePath(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = DefaultDataDir()
	}
	return filepath.Join(dataDir, "runtime-state.json")
}

// RuntimeState is periodically persisted by the headless background OS service so the Desktop UI
// can seamlessly display real-time telemetry and logs without opening any extra IPC port.
type RuntimeState struct {
	UpdatedAt int64            `json:"updatedAt"`
	PID       int              `json:"pid"`
	Stats     agent.AgentStats `json:"stats"`
	Logs      []agent.LogEntry `json:"logs"`
}

// SaveRuntimeState atomically writes the latest background service telemetry snapshot.
func SaveRuntimeState(path string, st RuntimeState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadRuntimeState reads the background service telemetry snapshot if it is fresh (within maxAge).
func LoadRuntimeState(path string, maxAge time.Duration) (RuntimeState, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return RuntimeState{}, false
	}
	var st RuntimeState
	if err := json.Unmarshal(data, &st); err != nil {
		return RuntimeState{}, false
	}
	if maxAge > 0 && time.Since(time.UnixMilli(st.UpdatedAt)) > maxAge {
		return RuntimeState{}, false
	}
	return st, true
}

// RemoveRuntimeState removes the runtime-state.json snapshot on clean service stop.
func RemoveRuntimeState(path string) {
	_ = os.Remove(path)
}

// AttachLoggerHook returns an agent.Config OnLog callback that forwards all live agent events to logger.
func AttachLoggerHook(logger *slog.Logger) func(agent.LogEntry) {
	if logger == nil {
		return nil
	}
	return func(entry agent.LogEntry) {
		switch entry.Level {
		case "error":
			logger.Error(entry.Message)
		case "warn":
			logger.Warn(entry.Message)
		default:
			logger.Info(entry.Message)
		}
	}
}

// StartStatePublisher periodically snapshots ag's live telemetry & recent logs to statePath until ctx cancels.
func StartStatePublisher(ctx context.Context, ag *agent.Agent, statePath string) {
	if ag == nil || statePath == "" {
		return
	}
	writeSnap := func() {
		_ = SaveRuntimeState(statePath, RuntimeState{
			UpdatedAt: time.Now().UnixMilli(),
			PID:       os.Getpid(),
			Stats:     ag.Stats(),
			Logs:      ag.RecentLogs(120),
		})
	}
	writeSnap()
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		defer RemoveRuntimeState(statePath)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				writeSnap()
			}
		}
	}()
}

// StartPolicyWatcher polls cfgPath every 350ms and live-reloads AppPolicies, DeviceCode,
// mandatory passcode rotation policy, manual passcode rotation, and emergency session kill
// into ag without dropping the tunnel.
func StartPolicyWatcher(ctx context.Context, cfgPath string, ag *agent.Agent) {
	if ag == nil || strings.TrimSpace(cfgPath) == "" {
		return
	}
	var lastMod time.Time
	var lastDeviceCode string
	var lastPassPolicy string
	var lastRotateSeq int64
	var lastRevokeSeq int64
	if info, err := os.Stat(cfgPath); err == nil {
		lastMod = info.ModTime()
	}
	if initCfg, err := LoadConfig(cfgPath); err == nil {
		lastDeviceCode = initCfg.DeviceCode
		lastPassPolicy = initCfg.RemotePasscodePolicy
		lastRotateSeq = initCfg.PasscodeRotateSeq
		lastRevokeSeq = initCfg.RevokeSessionsSeq
	}
	go func() {
		ticker := time.NewTicker(350 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				info, err := os.Stat(cfgPath)
				if err != nil {
					continue
				}
				if !info.ModTime().Equal(lastMod) {
					lastMod = info.ModTime()
					if cfg, err := LoadConfig(cfgPath); err == nil {
						ag.UpdateAppPolicies(cfg.AppPolicies)
						if cfg.DeviceCode != "" && cfg.DeviceCode != lastDeviceCode {
							lastDeviceCode = cfg.DeviceCode
							ag.UpdateDeviceCode(cfg.DeviceCode)
						}
						if cfg.RemotePasscodePolicy != "" && cfg.RemotePasscodePolicy != lastPassPolicy {
							lastPassPolicy = cfg.RemotePasscodePolicy
							ag.UpdatePasscodePolicy(cfg.RemotePasscodePolicy)
						}
						if cfg.PasscodeRotateSeq > lastRotateSeq {
							lastRotateSeq = cfg.PasscodeRotateSeq
							ag.RotateRemotePasscode("节点端手动刷新动态连接密钥")
						}
						if cfg.RevokeSessionsSeq > lastRevokeSeq {
							lastRevokeSeq = cfg.RevokeSessionsSeq
							ag.DisconnectAllRemoteSessions("节点端执行了一键紧急切断，安全断开所有远程控制连接")
						}
					}
				}
			}
		}
	}()
}

// DefaultConfig returns sensible first-run defaults with a stable generated NodeID and exclusive DeviceCode.
func DefaultConfig() PersistentConfig {
	sys := agent.CollectSystemInfo()
	host := sys.Hostname
	if host == "" {
		host = "relaymesh-node"
	}
	return PersistentConfig{
		NodeID:               "node-" + uuid.NewString()[:8],
		NodeName:             host,
		DeviceCode:           appcatalog.GenerateDeviceCode(),
		RemotePasscodePolicy: appcatalog.PasscodePolicy1h,
		Region:               "默认区域",
		Tags:                 []string{runtime.GOOS, runtime.GOARCH},
		AllowPrivate:         false,
		AutoConnectOnLaunch:  true,
	}
}

// Normalize sanitizes strings, normalizes SHA-256 fingerprints, and ensures a stable NodeID & DeviceCode.
func (c PersistentConfig) Normalize() PersistentConfig {
	c.RelayAddr = strings.TrimSpace(c.RelayAddr)
	c.RelayAddr = strings.TrimPrefix(c.RelayAddr, "https://")
	c.RelayAddr = strings.TrimPrefix(c.RelayAddr, "http://")
	c.RelayAddr = strings.TrimPrefix(c.RelayAddr, "wss://")
	c.RelayAddr = strings.TrimPrefix(c.RelayAddr, "ws://")
	c.RelayAddr = strings.TrimRight(c.RelayAddr, "/")
	c.AuthToken = strings.TrimSpace(c.AuthToken)
	c.NodeID = strings.TrimSpace(c.NodeID)
	if c.NodeID == "" {
		c.NodeID = "node-" + uuid.NewString()[:8]
	}
	c.NodeName = strings.TrimSpace(c.NodeName)
	if c.NodeName == "" {
		c.NodeName = agent.CollectSystemInfo().Hostname
	}
	c.DeviceCode = appcatalog.NormalizeDeviceCode(c.DeviceCode)
	if len(c.DeviceCode) < 6 {
		c.DeviceCode = appcatalog.GenerateDeviceCode()
	}
	c.RemotePasscodePolicy = appcatalog.NormalizePasscodePolicy(c.RemotePasscodePolicy)
	c.Region = strings.TrimSpace(c.Region)
	c.PinnedSHA256 = crypto.NormalizeFingerprint(c.PinnedSHA256)
	cleanedTags := make([]string, 0, len(c.Tags))
	seen := make(map[string]struct{}, len(c.Tags))
	for _, t := range c.Tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if _, dup := seen[t]; !dup {
			seen[t] = struct{}{}
			cleanedTags = append(cleanedTags, t)
		}
	}
	c.Tags = cleanedTags
	if c.BandwidthLimitKbps < 0 {
		c.BandwidthLimitKbps = 0
	}
	if c.MaxConcurrentStreams < 0 {
		c.MaxConcurrentStreams = 0
	}
	if len(c.AppPolicies) > 0 {
		cleanPol := make(map[string]bool, len(c.AppPolicies))
		for k, v := range c.AppPolicies {
			id := strings.ToLower(strings.TrimSpace(k))
			if id != "" {
				cleanPol[id] = v
			}
		}
		c.AppPolicies = cleanPol
	}
	return c
}

// ToAgentConfig converts PersistentConfig into an internal/agent.Config.
func (c PersistentConfig) ToAgentConfig() agent.Config {
	n := c.Normalize()
	var policies map[string]bool
	if len(n.AppPolicies) > 0 {
		policies = make(map[string]bool, len(n.AppPolicies))
		for k, v := range n.AppPolicies {
			policies[k] = v
		}
	}
	return agent.Config{
		RelayAddr:            n.RelayAddr,
		AuthToken:            n.AuthToken,
		NodeID:               n.NodeID,
		NodeName:             n.NodeName,
		DeviceCode:           n.DeviceCode,
		RemotePasscodePolicy: n.RemotePasscodePolicy,
		Region:               n.Region,
		Tags:                 n.Tags,
		AllowPrivate:         n.AllowPrivate,
		InsecureSkipVerify:   n.InsecureSkipVerify,
		PinnedSHA256:         n.PinnedSHA256,
		MaxConcurrentStreams: n.MaxConcurrentStreams,
		BandwidthLimitKbps:   n.BandwidthLimitKbps,
		AppPolicies:          policies,
	}
}

// legacyConfigCandidates returns old RelayMeshAgent config paths for seamless one-time migration.
func legacyConfigCandidates(targetPath string) []string {
	var out []string
	dir := filepath.Dir(targetPath)
	out = append(out, filepath.Join(dir, "agent-config.json"))
	if filepath.Clean(targetPath) == filepath.Clean(DefaultConfigPath("")) {
		if runtime.GOOS == "windows" {
			if pd := strings.TrimSpace(os.Getenv("ProgramData")); pd != "" {
				out = append(out, filepath.Join(pd, "RelayMeshAgent", "agent-config.json"))
			}
		}
		if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
			out = append(out, filepath.Join(cfgDir, "RelayMeshAgent", "agent-config.json"))
		}
	}
	return out
}

// LoadConfig loads PersistentConfig from path (auto-migrating legacy agent-config.json if present).
func LoadConfig(path string) (PersistentConfig, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultConfigPath("")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Attempt seamless migration from legacy RelayMeshAgent/agent-config.json.
			for _, cand := range legacyConfigCandidates(path) {
				if cand == path {
					continue
				}
				if legacyRaw, lErr := os.ReadFile(cand); lErr == nil && len(legacyRaw) > 0 {
					legacyRaw = bytes.TrimPrefix(legacyRaw, []byte{0xEF, 0xBB, 0xBF})
					var migrated PersistentConfig
					if json.Unmarshal(legacyRaw, &migrated) == nil && strings.TrimSpace(migrated.RelayAddr) != "" {
						norm := migrated.Normalize()
						_, _ = SaveConfig(path, norm)
						return norm, nil
					}
				}
			}
			def := DefaultConfig()
			return def, nil
		}
		return PersistentConfig{}, fmt.Errorf("read node config: %w", err)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var cfg PersistentConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return PersistentConfig{}, fmt.Errorf("parse node config: %w", err)
	}
	norm := cfg.Normalize()
	if strings.TrimSpace(cfg.DeviceCode) == "" {
		// Persist generated exclusive device code so it remains permanent across restarts!
		_, _ = SaveConfig(path, norm)
	}
	return norm, nil
}

// SaveConfig persists PersistentConfig atomically to path.
func SaveConfig(path string, cfg PersistentConfig) (PersistentConfig, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultConfigPath("")
	}
	cfg = cfg.Normalize()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return PersistentConfig{}, fmt.Errorf("create config dir: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return PersistentConfig{}, fmt.Errorf("marshal agent config: %w", err)
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return PersistentConfig{}, fmt.Errorf("write temp agent config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		if wErr := os.WriteFile(path, data, 0o600); wErr != nil {
			return PersistentConfig{}, fmt.Errorf("write agent config: %w", wErr)
		}
	}
	return cfg, nil
}

// ParseQuickJoin parses a quick-onboarding payload into an updated PersistentConfig.
// Supports 3 convenient formats:
//  1. JSON object matching PersistentConfig
//  2. relaymesh://connect?relay=...&token=...&pin=...&region=...&name=...&tags=...
//  3. Pasted CLI deployment command (e.g. `./relaymesh-node-service --relay relay.example.com:33000 --token ... --pin-sha256 ...`)
func ParseQuickJoin(raw string, base PersistentConfig) (PersistentConfig, error) {
	input := strings.TrimSpace(raw)
	if input == "" {
		return PersistentConfig{}, errors.New("导入内容不能为空")
	}

	out := base.Normalize()

	// Format 1: JSON object
	if strings.HasPrefix(input, "{") {
		var parsed PersistentConfig
		if err := json.Unmarshal([]byte(input), &parsed); err != nil {
			return PersistentConfig{}, fmt.Errorf("JSON 解析失败: %w", err)
		}
		if parsed.RelayAddr != "" {
			out.RelayAddr = parsed.RelayAddr
		}
		if parsed.AuthToken != "" {
			out.AuthToken = parsed.AuthToken
		}
		if parsed.PinnedSHA256 != "" {
			out.PinnedSHA256 = parsed.PinnedSHA256
		}
		if parsed.NodeID != "" {
			out.NodeID = parsed.NodeID
		}
		if parsed.NodeName != "" {
			out.NodeName = parsed.NodeName
		}
		if parsed.Region != "" {
			out.Region = parsed.Region
		}
		if len(parsed.Tags) > 0 {
			out.Tags = parsed.Tags
		}
		out.InsecureSkipVerify = parsed.InsecureSkipVerify
		out.AllowPrivate = parsed.AllowPrivate
		if parsed.BandwidthLimitKbps > 0 {
			out.BandwidthLimitKbps = parsed.BandwidthLimitKbps
		}
		return out.Normalize(), nil
	}

	// Format 2: relaymesh:// URI
	if strings.HasPrefix(strings.ToLower(input), "relaymesh://") {
		u, err := url.Parse(input)
		if err != nil {
			return PersistentConfig{}, fmt.Errorf("URI 格式无效: %w", err)
		}
		q := u.Query()
		if v := q.Get("relay"); v != "" {
			out.RelayAddr = v
		} else if u.Host != "" && u.Host != "connect" {
			out.RelayAddr = u.Host
		}
		if v := q.Get("token"); v != "" {
			out.AuthToken = v
		}
		if v := q.Get("pin"); v != "" {
			out.PinnedSHA256 = v
		} else if v := q.Get("pinSha256"); v != "" {
			out.PinnedSHA256 = v
		}
		if v := q.Get("region"); v != "" {
			out.Region = v
		}
		if v := q.Get("name"); v != "" {
			out.NodeName = v
		}
		if v := q.Get("id"); v != "" {
			out.NodeID = v
		}
		if v := q.Get("tags"); v != "" {
			out.Tags = strings.Split(v, ",")
		}
		if v := q.Get("insecure"); v == "1" || strings.EqualFold(v, "true") {
			out.InsecureSkipVerify = true
		}
		if out.RelayAddr == "" {
			return PersistentConfig{}, errors.New("URI 中未找到 relay 地址")
		}
		return out.Normalize(), nil
	}

	// Format 3: Pasted CLI command (Bash/PowerShell multiline with \ or `)
	cleaned := strings.ReplaceAll(input, "\\\r\n", " ")
	cleaned = strings.ReplaceAll(cleaned, "\\\n", " ")
	cleaned = strings.ReplaceAll(cleaned, "`\r\n", " ")
	cleaned = strings.ReplaceAll(cleaned, "`\n", " ")
	tokens := splitShellTokens(cleaned)

	foundAny := false
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		// Support Docker `-e RELAYMESH_RELAY=...` or `RELAYMESH_RELAY=...`
		if strings.Contains(tok, "=") && !strings.HasPrefix(tok, "-") {
			k, v, _ := strings.Cut(tok, "=")
			switch strings.ToUpper(strings.TrimSpace(k)) {
			case "RELAYMESH_RELAY", "RELAYMESH_RELAY_ADDR":
				out.RelayAddr = v
				foundAny = true
			case "RELAYMESH_TOKEN":
				out.AuthToken = v
				foundAny = true
			case "RELAYMESH_PIN_SHA256":
				out.PinnedSHA256 = v
				foundAny = true
			case "RELAYMESH_NODE_ID":
				out.NodeID = v
				foundAny = true
			case "RELAYMESH_NODE_NAME":
				out.NodeName = v
				foundAny = true
			case "RELAYMESH_REGION":
				out.Region = v
				foundAny = true
			case "RELAYMESH_TAGS":
				out.Tags = strings.Split(v, ",")
				foundAny = true
			}
			continue
		}

		if !strings.HasPrefix(tok, "-") {
			continue
		}
		key := strings.TrimLeft(tok, "-")
		val := ""
		hasEq := false
		if eqIdx := strings.IndexByte(key, '='); eqIdx >= 0 {
			val = key[eqIdx+1:]
			key = key[:eqIdx]
			hasEq = true
		}

		nextVal := func() string {
			if hasEq {
				return val
			}
			if i+1 < len(tokens) {
				i++
				return tokens[i]
			}
			return ""
		}

		switch strings.ToLower(key) {
		case "relay":
			out.RelayAddr = nextVal()
			foundAny = true
		case "token":
			out.AuthToken = nextVal()
			foundAny = true
		case "pin-sha256", "pin":
			out.PinnedSHA256 = nextVal()
			foundAny = true
		case "id":
			out.NodeID = nextVal()
			foundAny = true
		case "name":
			out.NodeName = nextVal()
			foundAny = true
		case "region":
			out.Region = nextVal()
			foundAny = true
		case "tags":
			out.Tags = strings.Split(nextVal(), ",")
			foundAny = true
		case "bandwidth-kbps":
			if n, err := strconv.ParseInt(nextVal(), 10, 64); err == nil {
				out.BandwidthLimitKbps = n
			}
			foundAny = true
		case "insecure":
			if hasEq {
				out.InsecureSkipVerify = val == "true" || val == "1"
			} else {
				out.InsecureSkipVerify = true
			}
			foundAny = true
		case "allow-private":
			if hasEq {
				out.AllowPrivate = val == "true" || val == "1"
			} else {
				out.AllowPrivate = true
			}
			foundAny = true
		}
	}

	if !foundAny || out.RelayAddr == "" {
		return PersistentConfig{}, errors.New("未能识别有效的 Relay 地址，请粘贴主控端生成的接入命令、relaymesh:// 链接或 JSON 配置")
	}
	return out.Normalize(), nil
}

func splitShellTokens(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	for _, r := range s {
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
		case ' ', '\t', '\r', '\n':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// ReadTailLines reads the last maxLines lines from a text file safely.
func ReadTailLines(path string, maxLines int) string {
	if maxLines <= 0 {
		maxLines = 120
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		return fmt.Sprintf("读取服务日志失败: %v", err)
	}
	// Cap read tail to last 128KB for snappy UI rendering.
	if len(data) > 128*1024 {
		data = data[len(data)-128*1024:]
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// DefaultPIDPath returns the standalone background service PID file path.
func DefaultPIDPath(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = DefaultDataDir()
	}
	return filepath.Join(dataDir, "service.pid")
}

// WritePIDFile persists the PID of the independent background service process.
func WritePIDFile(path string, pid int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strconv.Itoa(pid)), 0o644)
}

// ReadPIDFile reads the persisted PID if present.
func ReadPIDFile(path string) (int, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, true
}

// RemovePIDFile cleans up the standalone PID file on exit.
func RemovePIDFile(path string) {
	_ = os.Remove(path)
}

// Manager controls the independent relaymesh-node-service OS background service,
// standalone detached background process, and user login autostart.
type Manager struct {
	ExePath    string // Path to independent relaymesh-node-service executable
	UIExePath  string // Optional path to separate RelayMesh-Node-UI executable
	ConfigPath string
	LogPath    string
	PIDPath    string
	StatePath  string
}

// NewManager creates a cross-platform service manager targeting exePath and dataDir.
func NewManager(exePath, dataDir string) *Manager {
	if strings.TrimSpace(exePath) == "" {
		exePath, _ = os.Executable()
	}
	if abs, err := filepath.Abs(exePath); err == nil {
		exePath = abs
	}
	if strings.TrimSpace(dataDir) == "" {
		dataDir = DefaultDataDir()
	}
	return &Manager{
		ExePath:    exePath,
		ConfigPath: DefaultConfigPath(dataDir),
		LogPath:    DefaultLogPath(dataDir),
		PIDPath:    DefaultPIDPath(dataDir),
		StatePath:  DefaultStatePath(dataDir),
	}
}

// NewManagerForUI creates a Manager owned by the separate Desktop UI executable,
// automatically locating the independent companion relaymesh-node-service binary.
func NewManagerForUI(uiExePath, dataDir string) *Manager {
	if strings.TrimSpace(uiExePath) == "" {
		uiExePath, _ = os.Executable()
	}
	if abs, err := filepath.Abs(uiExePath); err == nil {
		uiExePath = abs
	}
	svcPath, _ := FindServiceExecutable(uiExePath)
	m := NewManager(svcPath, dataDir)
	m.UIExePath = uiExePath
	return m
}

// ServiceBinaryExists reports whether the independent relaymesh-node-service binary exists on disk.
func (m *Manager) ServiceBinaryExists() bool {
	if strings.TrimSpace(m.ExePath) == "" {
		return false
	}
	st, err := os.Stat(m.ExePath)
	return err == nil && !st.IsDir()
}

func (m *Manager) requireServiceBinary() error {
	if m.ServiceBinaryExists() {
		return nil
	}
	// Re-probe once in case user copied relaymesh-node-service into place after opening UI.
	if m.UIExePath != "" {
		if found, ok := FindServiceExecutable(m.UIExePath); ok {
			m.ExePath = found
			return nil
		}
	}
	return fmt.Errorf("未找到独立的后台服务程序 %s（期望路径：%s）。请将独立后台服务程序与桌面界面放在同一目录或系统 PATH 中", ServiceBinaryName(), m.ExePath)
}

// StandaloneStatus checks whether an independent relaymesh-node-service --background process is alive.
func (m *Manager) StandaloneStatus() (running bool, pid int) {
	if p, ok := ReadPIDFile(m.PIDPath); ok && isProcessAlive(p) {
		return true, p
	}
	// Fallback to runtime-state.json PID if service was started from CLI with --background.
	if snap, ok := LoadRuntimeState(m.StatePath, 10*time.Second); ok && snap.PID > 0 && isProcessAlive(snap.PID) {
		return true, snap.PID
	}
	return false, 0
}

func (m *Manager) enrichStatus(st ServiceStatus) ServiceStatus {
	// Re-resolve service binary path if previously missing.
	if !m.ServiceBinaryExists() && m.UIExePath != "" {
		if found, ok := FindServiceExecutable(m.UIExePath); ok {
			m.ExePath = found
		}
	}
	st.ExecutablePath = m.ExePath
	st.ServiceBinaryFound = m.ServiceBinaryExists()
	st.UIBinaryPath = m.UIExePath

	standaloneRunning, standalonePID := m.StandaloneStatus()
	// Avoid double-reporting when the active PID belongs to the OS System Service itself.
	if st.Running {
		st.StandaloneRunning = false
		st.StandalonePID = 0
		st.Mode = "os-service"
	} else if standaloneRunning {
		st.StandaloneRunning = true
		st.StandalonePID = standalonePID
		st.Mode = "standalone"
		st.Detail = fmt.Sprintf("独立后台服务进程运行中（PID %d，免管理员模式）", standalonePID)
	} else {
		st.StandaloneRunning = false
		st.StandalonePID = 0
		st.Mode = "stopped"
	}

	if !st.ServiceBinaryFound && !st.Running && !st.StandaloneRunning {
		st.Detail = fmt.Sprintf("未检测到独立后台服务程序 %s", ServiceBinaryName())
	}
	return st
}

// StartStandalone launches the independent relaymesh-node-service executable in detached --background mode
// without requiring OS administrator privileges. Closing the Desktop UI will NOT terminate it.
func (m *Manager) StartStandalone() (ServiceStatus, error) {
	if err := m.requireServiceBinary(); err != nil {
		return m.Status(), err
	}
	cur := m.Status()
	if cur.Running {
		return cur, errors.New("系统后台服务当前已在运行中，无需重复启动独立后台进程")
	}
	if cur.StandaloneRunning {
		return cur, nil
	}

	pid, err := startDetachedServiceProcess(m.ExePath, []string{"--background", "--config", m.ConfigPath})
	if err != nil {
		return m.Status(), err
	}
	_ = WritePIDFile(m.PIDPath, pid)

	// Wait briefly for the detached process to initialize runtime-state.json.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := LoadRuntimeState(m.StatePath, 5*time.Second); ok {
			break
		}
		if !isProcessAlive(pid) {
			RemovePIDFile(m.PIDPath)
			return m.Status(), errors.New("独立后台服务启动后提前退出，请查看后台服务日志定位配置问题")
		}
		time.Sleep(150 * time.Millisecond)
	}
	return m.Status(), nil
}

// StopStandalone cleanly terminates the independent detached relaymesh-node-service process if running.
func (m *Manager) StopStandalone() (ServiceStatus, error) {
	running, pid := m.StandaloneStatus()
	if running && pid > 0 {
		_ = terminateProcess(pid)
	}
	RemovePIDFile(m.PIDPath)
	RemoveRuntimeState(m.StatePath)
	return m.Status(), nil
}
