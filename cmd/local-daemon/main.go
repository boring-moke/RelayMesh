package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/relaymesh/relaymesh/internal/localcore"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
)

func main() {
	var (
		showVersion    = flag.Bool("version", false, "print build version and exit")
		relayAddr      = flag.String("relay", "", "Relay single-port TLS 1.3 address (e.g. relay.example.com:33000; falls back to RELAYMESH_RELAY)")
		controlAddr    = flag.String("control", "", "optional Relay control-plane address (defaults to --relay for single-port WSS)")
		token          = flag.String("token", "", "cluster authentication token (falls back to RELAYMESH_TOKEN)")
		pinSHA256      = flag.String("pin-sha256", "", "lowercase hex SHA-256 TLS certificate fingerprint to pin (falls back to RELAYMESH_PIN_SHA256)")
		insecure       = flag.Bool("insecure", false, "skip TLS CA verification when --pin-sha256 is not set (dev/self-signed only)")
		dataDir        = flag.String("data-dir", "./data/local-daemon", "directory for persistent channel configuration (channels.json)")
		proxyPort      = flag.Int("proxy-port", 1080, "preferred loopback port for unified SOCKS5h/HTTP auth-routing proxy")
		portStart      = flag.Int("port-start", 20001, "starting port for dedicated per-node proxy listeners")
		portEnd        = flag.Int("port-end", 29999, "ending port for dedicated per-node proxy listeners")
		statusInterval = flag.Duration("status-interval", 30*time.Second, "periodic cluster status log interval (0 disables)")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(buildinfo.String("local-daemon"))
		os.Exit(0)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	relay := firstNonEmpty(*relayAddr, os.Getenv("RELAYMESH_RELAY"), os.Getenv("RELAYMESH_RELAY_TUNNEL"))
	control := firstNonEmpty(*controlAddr, os.Getenv("RELAYMESH_CONTROL"), os.Getenv("RELAYMESH_RELAY_CONTROL"))
	if control == "" && relay != "" {
		control = relay
	}
	authToken := firstNonEmpty(*token, os.Getenv("RELAYMESH_TOKEN"))
	pinned := firstNonEmpty(*pinSHA256, os.Getenv("RELAYMESH_PIN_SHA256"))

	engine, err := localcore.NewEngine(localcore.Config{
		DataDir:            *dataDir,
		UnifiedProxyPort:   *proxyPort,
		DedicatedPortStart: *portStart,
		DedicatedPortEnd:   *portEnd,
		RelayTunnelAddr:    relay,
		RelayControlAddr:   control,
		AuthToken:          authToken,
		InsecureTLS:        *insecure,
		PinnedCertSHA256:   pinned,
	})
	if err != nil {
		logger.Error("failed to initialize local core engine", "error", err)
		os.Exit(1)
	}

	unsub := engine.SubscribeEvents(func(eventType string, payload any) {
		switch eventType {
		case "relay_status":
			if m, ok := payload.(map[string]any); ok {
				logger.Info("relay status changed",
					"state", m["connectionState"],
					"connected", m["connected"],
					"relayId", m["relayId"],
					"tlsMode", m["tlsMode"],
					"certFingerprint", m["certFingerprint"],
					"error", m["error"],
				)
			}
		case "kill_switch":
			if m, ok := payload.(map[string]any); ok {
				logger.Warn("global kill switch toggled", "enabled", m["enabled"])
			}
		}
	})
	defer unsub()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := engine.Start(ctx); err != nil {
		logger.Error("failed to start local core engine", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := engine.Stop(); err != nil {
			logger.Warn("shutdown warning", "error", err)
		}
	}()

	logger.Info("relaymesh local-daemon started",
		"version", buildinfo.Version,
		"unifiedProxy", fmt.Sprintf("127.0.0.1:%d", engine.UnifiedProxyPort()),
		"dedicatedPool", fmt.Sprintf("%d-%d", *portStart, *portEnd),
		"relay", relay,
		"control", control,
		"tlsMode", localcore.ComputeTLSMode(pinned, *insecure),
	)

	if *statusInterval > 0 {
		ticker := time.NewTicker(*statusInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				logger.Info("shutting down local-daemon")
				return
			case <-ticker.C:
				st := engine.GetClusterStats(0, 0)
				logger.Info("cluster status",
					"state", st.ConnectionState,
					"relayConnected", st.RelayConnected,
					"tlsMode", st.TLSMode,
					"nodes", st.TotalNodes,
					"online", st.OnlineNodes,
					"offline", st.OfflineNodes,
					"activeStreams", st.TotalActiveStreams,
					"rxRate", formatBytes(st.TotalRxBps)+"/s",
					"txRate", formatBytes(st.TotalTxBps)+"/s",
					"avgRttMs", st.AvgRTTMs,
					"killSwitch", st.GlobalKillSwitch,
				)
			}
		}
	}

	<-ctx.Done()
	logger.Info("shutting down local-daemon")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func formatBytes(b int64) string {
	switch {
	case b >= 1024*1024:
		return fmt.Sprintf("%.2fMB", float64(b)/(1024*1024))
	case b >= 1024:
		return fmt.Sprintf("%.1fKB", float64(b)/1024)
	default:
		return fmt.Sprintf("%dB", b)
	}
}
