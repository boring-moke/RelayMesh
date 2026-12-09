package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/relaymesh/relaymesh/internal/relay"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	"github.com/relaymesh/relaymesh/pkg/crypto"
)

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return b
}

func main() {
	var (
		showVersion     = flag.Bool("version", false, "print build version and exit")
		tunnelAddr      = flag.String("tunnel-addr", envOrDefault("RELAYMESH_TUNNEL_ADDR", ":33000"), "TLS 1.3 tunnel data-plane listen address")
		controlAddr     = flag.String("control-addr", envOrDefault("RELAYMESH_CONTROL_ADDR", ""), "HTTPS/WSS control-plane listen address (defaults to --tunnel-addr for 1-port encrypted deployment)")
		token           = flag.String("token", os.Getenv("RELAYMESH_TOKEN"), "cluster authentication token (auto-generated if empty)")
		relayID         = flag.String("relay-id", envOrDefault("RELAYMESH_RELAY_ID", ""), "unique relay server identifier (auto-generated if empty)")
		dataDir         = flag.String("data-dir", envOrDefault("RELAYMESH_DATA_DIR", "./data"), "directory for persistent relay TLS certificate & key")
		certCN          = flag.String("cert-cn", envOrDefault("RELAYMESH_CERT_CN", ""), "Common Name / SAN host or IP for self-signed TLS certificate")
		certFile        = flag.String("cert", "", "path to explicit TLS certificate PEM file (overrides --data-dir auto cert)")
		keyFile         = flag.String("key", "", "path to explicit TLS private key PEM file")
		allowPlainHTTP  = flag.Bool("allow-plain-http", envBool("RELAYMESH_ALLOW_PLAIN_HTTP", false), "allow unencrypted HTTP control connections (legacy reverse proxies only)")
		maxNodes        = flag.Int("max-nodes", 0, "maximum concurrent exit agents (0 = unlimited)")
		metricsInterval = flag.Duration("metrics-interval", time.Second, "control-plane metrics batch push interval")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(buildinfo.String("relay-server"))
		return
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	ctrlAddr := strings.TrimSpace(*controlAddr)
	if ctrlAddr == "" {
		ctrlAddr = *tunnelAddr
	}

	authToken := strings.TrimSpace(*token)
	generatedToken := false
	if authToken == "" {
		authToken = crypto.GenerateRandomToken(24)
		generatedToken = true
	}

	srv, err := relay.NewServer(relay.Config{
		RelayID:           *relayID,
		TunnelListenAddr:  *tunnelAddr,
		ControlListenAddr: ctrlAddr,
		AuthToken:         authToken,
		CertFile:          *certFile,
		KeyFile:           *keyFile,
		DataDir:           *dataDir,
		CertCN:            *certCN,
		AllowPlainHTTP:    *allowPlainHTTP,
		MetricsInterval:   *metricsInterval,
		MaxNodes:          *maxNodes,
	})
	if err != nil {
		logger.Error("failed to initialize relay server", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := srv.Start(ctx); err != nil {
		logger.Error("failed to start relay server", "error", err)
		os.Exit(1)
	}

	singlePort := ctrlAddr == *tunnelAddr || strings.EqualFold(ctrlAddr, "same")
	logger.Info("relaymesh relay-server started",
		"version", buildinfo.Version,
		"relayId", srv.RelayID(),
		"tunnelAddr", srv.TunnelAddr(),
		"controlAddr", srv.ControlAddr(),
		"singlePortTLS", singlePort,
		"allowPlainHTTP", *allowPlainHTTP,
		"dataDir", *dataDir,
		"certSha256", srv.CertFingerprint(),
		"maxNodes", *maxNodes,
		"metricsInterval", (*metricsInterval).String(),
	)
	if generatedToken {
		logger.Warn("no --token or RELAYMESH_TOKEN provided; generated ephemeral cluster auth token", "token", srv.AuthToken())
	}

	<-ctx.Done()
	logger.Info("shutdown signal received; draining relay server")

	if err := srv.Stop(); err != nil {
		logger.Error("relay server shutdown error", "error", err)
		os.Exit(1)
	}
	logger.Info("relaymesh relay-server stopped cleanly")
}
