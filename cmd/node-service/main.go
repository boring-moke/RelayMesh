package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/relaymesh/relaymesh/internal/agent"
	"github.com/relaymesh/relaymesh/internal/service"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
)

type fileConfig struct {
	RelayAddr            string          `json:"relayAddr"`
	RelayAddrAlt         string          `json:"relay"`
	AuthToken            string          `json:"authToken"`
	AuthTokenAlt         string          `json:"token"`
	NodeID               string          `json:"nodeId"`
	NodeIDAlt            string          `json:"id"`
	NodeName             string          `json:"nodeName"`
	NodeNameAlt          string          `json:"name"`
	DeviceCode           string          `json:"deviceCode"`
	RemotePasscodePolicy string          `json:"remotePasscodePolicy"`
	Region               string          `json:"region"`
	Tags                 []string        `json:"tags"`
	AllowPrivate         *bool           `json:"allowPrivate"`
	InsecureSkipVerify   *bool           `json:"insecureSkipVerify"`
	InsecureAlt          *bool           `json:"insecure"`
	PinnedSHA256         string          `json:"pinnedSha256"`
	PinnedSHA256Alt      string          `json:"pinSha256"`
	BandwidthLimitKbps   *int64          `json:"bandwidthLimitKbps"`
	BandwidthAlt         *int64          `json:"bandwidthKbps"`
	MaxConcurrentStreams *int            `json:"maxConcurrentStreams"`
	MaxStreamsAlt        *int            `json:"maxStreams"`
	ExitIPOverride       string          `json:"exitIp"`
	DisableIPProbe       *bool           `json:"disableIpProbe"`
	AppPolicies          map[string]bool `json:"appPolicies"`
}

func parseTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parseEnvBool(raw string) (bool, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false, false
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return false, false
	}
	return b, true
}

func loadConfigFile(path string) (*fileConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		raw = raw[3:]
	}
	var fc fileConfig
	if err := json.Unmarshal(raw, &fc); err != nil {
		return nil, err
	}
	return &fc, nil
}

func main() {
	var (
		showVersion      = flag.Bool("version", false, "print build version and exit")
		showStatus       = flag.Bool("status", false, "print JSON status of background service and exit")
		runService       = flag.Bool("service", false, "run under OS background service manager (launchd/systemd/SCM)")
		runBackground    = flag.Bool("background", false, "run as detached headless background service daemon")
		installService   = flag.Bool("install-service", false, "register and start as native OS background service")
		uninstallService = flag.Bool("uninstall-service", false, "stop and remove native OS background service")
		startService     = flag.Bool("start-service", false, "start installed native OS background service")
		stopService      = flag.Bool("stop-service", false, "stop installed native OS background service")
		configPath       = flag.String("config", "", "path to persistent JSON node-config.json")
		relayAddr        = flag.String("relay", "127.0.0.1:33000", "relay server tunnel address (host:port)")
		token            = flag.String("token", "", "cluster authentication token")
		nodeID           = flag.String("id", "", "unique node ID (auto-generated if empty)")
		nodeName         = flag.String("name", "", "display name for this node (defaults to hostname)")
		deviceCode       = flag.String("device-code", "", "permanent 9-digit exclusive device code (auto-generated if empty)")
		passcodePolicy   = flag.String("passcode-policy", "", "mandatory remote passcode rotation policy (after_session|15m|1h|6h|24h)")
		region           = flag.String("region", "", "region label for this node")
		tagsRaw          = flag.String("tags", "", "comma-separated list of tags")
		allowPrivate     = flag.Bool("allow-private", false, "allow dialing private/LAN IP targets (disables anti-SSRF guard)")
		insecure         = flag.Bool("insecure", false, "skip TLS certificate verification (NOT recommended in production)")
		pinSHA256        = flag.String("pin-sha256", "", "expected SHA-256 fingerprint of relay TLS certificate")
		bandwidthKbps    = flag.Int64("bandwidth-kbps", 0, "optional bandwidth limit in kilobits/sec (0 = unlimited)")
		maxStreams       = flag.Int("max-streams", 0, "maximum concurrent egress streams (0 = unlimited)")
		exitIPOverride   = flag.String("exit-ip", "", "override reported egress IP address")
		disableIPProbe   = flag.Bool("disable-ip-probe", false, "disable outbound HTTP public IP auto-detection")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(buildinfo.String("node-service"))
		return
	}

	// 1. Windows Service Control Manager (SCM) invocation — pure headless service binary!
	if service.IsWindowsService() {
		cfgFile := strings.TrimSpace(*configPath)
		if cfgFile == "" {
			cfgFile = service.DefaultConfigPath("")
		}
		if err := service.RunAsWindowsService(cfgFile); err != nil {
			os.Exit(1)
		}
		return
	}

	svcDataDir := service.DefaultDataDir()
	svcCfgPath := strings.TrimSpace(*configPath)
	if svcCfgPath == "" {
		svcCfgPath = service.DefaultConfigPath(svcDataDir)
	} else {
		svcDataDir = filepath.Dir(svcCfgPath)
	}

	svcMgr := service.NewManager("", svcDataDir)
	svcMgr.ConfigPath = svcCfgPath
	svcMgr.LogPath = service.DefaultLogPath(svcDataDir)
	svcMgr.PIDPath = service.DefaultPIDPath(svcDataDir)
	svcMgr.StatePath = service.DefaultStatePath(svcDataDir)

	if *showStatus {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(svcMgr.Status())
		return
	}

	isHeadlessDaemon := *runService || *runBackground
	var logWriter io.Writer = os.Stdout
	var logFile *os.File
	if isHeadlessDaemon {
		_ = os.MkdirAll(filepath.Dir(svcMgr.LogPath), 0o755)
		if f, err := os.OpenFile(svcMgr.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			logFile = f
			defer logFile.Close()
			if *runBackground {
				logWriter = f
			} else {
				logWriter = io.MultiWriter(os.Stdout, f)
			}
		}
	}
	logger := slog.New(slog.NewTextHandler(logWriter, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	// 2. Service control commands
	if *uninstallService {
		st, err := svcMgr.Uninstall()
		if err != nil {
			logger.Error("uninstall background service failed", "error", err)
			os.Exit(1)
		}
		logger.Info("background service removed", "service", st.ServiceName, "platform", st.Platform)
		return
	}
	if *startService {
		st, err := svcMgr.Start()
		if err != nil {
			logger.Error("start background service failed", "error", err)
			os.Exit(1)
		}
		logger.Info("background service started", "service", st.ServiceName, "running", st.Running)
		return
	}
	if *stopService {
		st, err := svcMgr.Stop()
		if err != nil {
			logger.Error("stop background service failed", "error", err)
			os.Exit(1)
		}
		logger.Info("background service stopped", "service", st.ServiceName, "running", st.Running)
		return
	}

	// Track explicitly passed CLI flags: CLI flags > Env vars > JSON --config > defaults.
	setFlags := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

	cfg := agent.Config{
		RelayAddr: "127.0.0.1:33000",
	}

	// Layer 1: JSON config file (always loaded if --config set OR running as --service / --background / --install-service).
	effectiveCfgFile := strings.TrimSpace(*configPath)
	if effectiveCfgFile == "" && (isHeadlessDaemon || *installService) {
		if _, err := os.Stat(svcCfgPath); errors.Is(err, os.ErrNotExist) {
			// Auto-migrate legacy RelayMeshAgent\agent-config.json -> RelayMeshNode\node-config.json if present.
			if migrated, mErr := service.LoadConfig(svcCfgPath); mErr == nil && strings.TrimSpace(migrated.AuthToken) != "" {
				_, _ = service.SaveConfig(svcCfgPath, migrated)
			}
		}
		if _, err := os.Stat(svcCfgPath); err == nil {
			effectiveCfgFile = svcCfgPath
		}
	}
	if effectiveCfgFile != "" {
		fc, err := loadConfigFile(effectiveCfgFile)
		if err != nil {
			logger.Error("failed to load agent config file", "path", effectiveCfgFile, "error", err)
			os.Exit(1)
		}
		if v := strings.TrimSpace(fc.RelayAddr); v != "" {
			cfg.RelayAddr = v
		} else if v := strings.TrimSpace(fc.RelayAddrAlt); v != "" {
			cfg.RelayAddr = v
		}
		if v := strings.TrimSpace(fc.AuthToken); v != "" {
			cfg.AuthToken = v
		} else if v := strings.TrimSpace(fc.AuthTokenAlt); v != "" {
			cfg.AuthToken = v
		}
		if v := strings.TrimSpace(fc.NodeID); v != "" {
			cfg.NodeID = v
		} else if v := strings.TrimSpace(fc.NodeIDAlt); v != "" {
			cfg.NodeID = v
		}
		if v := strings.TrimSpace(fc.NodeName); v != "" {
			cfg.NodeName = v
		} else if v := strings.TrimSpace(fc.NodeNameAlt); v != "" {
			cfg.NodeName = v
		}
		if v := strings.TrimSpace(fc.DeviceCode); v != "" {
			cfg.DeviceCode = v
		}
		if v := strings.TrimSpace(fc.RemotePasscodePolicy); v != "" {
			cfg.RemotePasscodePolicy = v
		}
		if strings.TrimSpace(fc.Region) != "" {
			cfg.Region = strings.TrimSpace(fc.Region)
		}
		if len(fc.Tags) > 0 {
			cfg.Tags = append([]string(nil), fc.Tags...)
		}
		if fc.AllowPrivate != nil {
			cfg.AllowPrivate = *fc.AllowPrivate
		}
		if fc.InsecureSkipVerify != nil {
			cfg.InsecureSkipVerify = *fc.InsecureSkipVerify
		} else if fc.InsecureAlt != nil {
			cfg.InsecureSkipVerify = *fc.InsecureAlt
		}
		if v := strings.TrimSpace(fc.PinnedSHA256); v != "" {
			cfg.PinnedSHA256 = v
		} else if v := strings.TrimSpace(fc.PinnedSHA256Alt); v != "" {
			cfg.PinnedSHA256 = v
		}
		if fc.BandwidthLimitKbps != nil {
			cfg.BandwidthLimitKbps = *fc.BandwidthLimitKbps
		} else if fc.BandwidthAlt != nil {
			cfg.BandwidthLimitKbps = *fc.BandwidthAlt
		}
		if fc.MaxConcurrentStreams != nil {
			cfg.MaxConcurrentStreams = *fc.MaxConcurrentStreams
		} else if fc.MaxStreamsAlt != nil {
			cfg.MaxConcurrentStreams = *fc.MaxStreamsAlt
		}
		if strings.TrimSpace(fc.ExitIPOverride) != "" {
			cfg.ExitIPOverride = strings.TrimSpace(fc.ExitIPOverride)
		}
		if fc.DisableIPProbe != nil {
			cfg.DisableIPProbe = *fc.DisableIPProbe
		}
		if len(fc.AppPolicies) > 0 {
			cfg.AppPolicies = make(map[string]bool, len(fc.AppPolicies))
			for k, v := range fc.AppPolicies {
				cfg.AppPolicies[k] = v
			}
		}
	}

	// Layer 2: environment variables.
	if v := strings.TrimSpace(os.Getenv("RELAYMESH_RELAY")); v != "" {
		cfg.RelayAddr = v
	}
	if v := strings.TrimSpace(os.Getenv("RELAYMESH_TOKEN")); v != "" {
		cfg.AuthToken = v
	}
	if v := strings.TrimSpace(os.Getenv("RELAYMESH_PIN_SHA256")); v != "" {
		cfg.PinnedSHA256 = v
	}
	if v := strings.TrimSpace(os.Getenv("RELAYMESH_NODE_ID")); v != "" {
		cfg.NodeID = v
	}
	if v := strings.TrimSpace(os.Getenv("RELAYMESH_NODE_NAME")); v != "" {
		cfg.NodeName = v
	}
	if v := strings.TrimSpace(os.Getenv("RELAYMESH_REGION")); v != "" {
		cfg.Region = v
	}
	if v := strings.TrimSpace(os.Getenv("RELAYMESH_TAGS")); v != "" {
		cfg.Tags = parseTags(v)
	}
	if b, ok := parseEnvBool(os.Getenv("RELAYMESH_INSECURE")); ok {
		cfg.InsecureSkipVerify = b
	}

	// Layer 3: explicit CLI flags.
	if setFlags["relay"] {
		cfg.RelayAddr = strings.TrimSpace(*relayAddr)
	}
	if setFlags["token"] {
		cfg.AuthToken = strings.TrimSpace(*token)
	}
	if setFlags["id"] {
		cfg.NodeID = strings.TrimSpace(*nodeID)
	}
	if setFlags["name"] {
		cfg.NodeName = strings.TrimSpace(*nodeName)
	}
	if setFlags["device-code"] {
		cfg.DeviceCode = strings.TrimSpace(*deviceCode)
	}
	if setFlags["passcode-policy"] {
		cfg.RemotePasscodePolicy = strings.TrimSpace(*passcodePolicy)
	}
	if setFlags["region"] {
		cfg.Region = strings.TrimSpace(*region)
	}
	if setFlags["tags"] {
		cfg.Tags = parseTags(*tagsRaw)
	}
	if setFlags["allow-private"] {
		cfg.AllowPrivate = *allowPrivate
	}
	if setFlags["insecure"] {
		cfg.InsecureSkipVerify = *insecure
	}
	if setFlags["pin-sha256"] {
		cfg.PinnedSHA256 = strings.TrimSpace(*pinSHA256)
	}
	if setFlags["bandwidth-kbps"] {
		cfg.BandwidthLimitKbps = *bandwidthKbps
	}
	if setFlags["max-streams"] {
		cfg.MaxConcurrentStreams = *maxStreams
	}
	if setFlags["exit-ip"] {
		cfg.ExitIPOverride = strings.TrimSpace(*exitIPOverride)
	}
	if setFlags["disable-ip-probe"] {
		cfg.DisableIPProbe = *disableIPProbe
	}

	if *installService {
		if strings.TrimSpace(cfg.AuthToken) == "" {
			logger.Error("cluster auth token is required to install background service")
			os.Exit(1)
		}
		saved, saveErr := service.SaveConfig(svcCfgPath, service.PersistentConfig{
			RelayAddr:            cfg.RelayAddr,
			AuthToken:            cfg.AuthToken,
			NodeID:               cfg.NodeID,
			NodeName:             cfg.NodeName,
			DeviceCode:           cfg.DeviceCode,
			RemotePasscodePolicy: cfg.RemotePasscodePolicy,
			Region:               cfg.Region,
			Tags:                 cfg.Tags,
			PinnedSHA256:         cfg.PinnedSHA256,
			InsecureSkipVerify:   cfg.InsecureSkipVerify,
			AllowPrivate:         cfg.AllowPrivate,
			BandwidthLimitKbps:   cfg.BandwidthLimitKbps,
			MaxConcurrentStreams: cfg.MaxConcurrentStreams,
			AutoConnectOnLaunch:  true,
			AppPolicies:          cfg.AppPolicies,
		})
		if saveErr != nil {
			logger.Error("save service config failed", "path", svcCfgPath, "error", saveErr)
			os.Exit(1)
		}
		st, instErr := svcMgr.Install()
		if instErr != nil {
			logger.Error("install background service failed", "error", instErr)
			os.Exit(1)
		}
		logger.Info("background service installed and started",
			"service", st.ServiceName,
			"platform", st.Platform,
			"executable", st.ExecutablePath,
			"nodeId", saved.NodeID,
			"config", svcCfgPath,
			"running", st.Running,
		)
		return
	}

	if strings.TrimSpace(cfg.AuthToken) == "" {
		logger.Error("cluster auth token is required (pass --token, --config, or set RELAYMESH_TOKEN)")
		os.Exit(1)
	}

	cfg.OnLog = service.AttachLoggerHook(logger)
	ag := agent.New(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if isHeadlessDaemon {
		_ = service.WritePIDFile(svcMgr.PIDPath, os.Getpid())
		defer service.RemovePIDFile(svcMgr.PIDPath)
	}
	if isHeadlessDaemon || effectiveCfgFile != "" {
		service.StartStatePublisher(ctx, ag, svcMgr.StatePath)
		service.StartPolicyWatcher(ctx, svcCfgPath, ag)
	}

	logger.Info("starting relaymesh node-service",
		"version", buildinfo.Version,
		"nodeId", ag.NodeID(),
		"deviceCode", ag.DeviceCode(),
		"relay", cfg.RelayAddr,
		"region", cfg.Region,
		"tlsMode", cfg.TLSMode(),
		"allowPrivate", cfg.AllowPrivate,
		"allowedApps", ag.AllowedAppIDs(),
	)

	err := ag.Run(ctx)
	if err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("node-service exited with error", "error", err)
		os.Exit(1)
	}
	logger.Info("relaymesh node-service stopped cleanly", "nodeId", ag.NodeID())
}
