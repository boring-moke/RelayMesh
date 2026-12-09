package mastercore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/relaymesh/relaymesh/internal/localcore"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	"github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

// EventListener receives asynchronous JSON status updates on Android (Kotlin) / iOS (Swift).
// All method parameter types strictly conform to gomobile bind rules.
type EventListener interface {
	OnStateChanged(statusJSON string)
}

// MasterCore embeds the complete RelayMesh Master LocalCore Engine (TLS 1.3 + Yamux +
// App Catalog & Plugin Manager + Remote Desktop/Shell Tunnel Bridge + Local Proxy Gateway)
// and exposes an authenticated loopback HTTP/WebSocket bridge for native iOS/Android WebViews.
type MasterCore struct {
	mu           sync.Mutex
	started      bool
	dataDir      string
	webAssetsDir string
	bridgeAddr   string
	sessionToken string

	runCtx    context.Context
	runCancel context.CancelFunc
	engine    *localcore.Engine
	unsub     func()
	httpSrv   *http.Server
	listener  net.Listener

	eventListener EventListener

	wsMu      sync.Mutex
	wsClients map[*wsClient]struct{}
}

type wsClient struct {
	conn *websocket.Conn
	send chan []byte
}

// NewMasterCore creates a new mobile MasterCore runtime instance.
func NewMasterCore() *MasterCore {
	return &MasterCore{
		wsClients: make(map[*wsClient]struct{}),
	}
}

// Version returns the official RelayMesh build version string.
func (m *MasterCore) Version() string {
	return buildinfo.Version
}

// SetEventListener attaches an optional native Android/iOS listener for live status changes.
func (m *MasterCore) SetEventListener(l EventListener) {
	m.mu.Lock()
	m.eventListener = l
	m.mu.Unlock()
}

// Start initializes LocalCore and starts the loopback HTTP+WebSocket Mobile Bridge.
// Returns the loopback BridgeURL (e.g. "http://127.0.0.1:54321").
func (m *MasterCore) Start(dataDir string, webAssetsDir string) (string, error) {
	m.mu.Lock()
	if m.started {
		url := "http://" + m.bridgeAddr
		m.mu.Unlock()
		return url, nil
	}
	m.mu.Unlock()

	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		return "", errors.New("mastercore: dataDir is required")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", fmt.Errorf("mastercore: create dataDir: %w", err)
	}

	savedRelay := loadRelayConfig(dataDir)

	engine, err := localcore.NewEngine(localcore.Config{
		DataDir:            dataDir,
		UnifiedProxyPort:   1080,
		DedicatedPortStart: 20001,
		DedicatedPortEnd:   29999,
		RelayTunnelAddr:    savedRelay.TunnelAddr,
		RelayControlAddr:   savedRelay.ControlAddr,
		AuthToken:          savedRelay.Token,
		PinnedCertSHA256:   savedRelay.PinnedSHA256,
		InsecureTLS:        savedRelay.InsecureSkipVerify,
	})
	if err != nil {
		return "", fmt.Errorf("mastercore: init engine: %w", err)
	}

	runCtx, runCancel := context.WithCancel(context.Background())
	sessionToken := "rmm_" + crypto.GenerateRandomToken(24)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		runCancel()
		return "", fmt.Errorf("mastercore: listen loopback bridge: %w", err)
	}

	m.mu.Lock()
	m.started = true
	m.dataDir = dataDir
	m.webAssetsDir = strings.TrimSpace(webAssetsDir)
	m.bridgeAddr = ln.Addr().String()
	m.sessionToken = sessionToken
	m.runCtx = runCtx
	m.runCancel = runCancel
	m.engine = engine
	m.listener = ln
	m.mu.Unlock()

	unsub := engine.SubscribeEvents(func(eventType string, payload any) {
		switch eventType {
		case "snapshot":
			m.broadcastEvent("nodes:snapshot", payload)
		case "metrics_batch":
			m.broadcastEvent("nodes:metrics_batch", payload)
		case "node_upsert":
			m.broadcastEvent("nodes:upsert", payload)
		case "node_remove":
			if mp, ok := payload.(map[string]string); ok {
				m.broadcastEvent("nodes:remove", map[string]string{"id": mp["nodeId"]})
			}
		case "stream_log":
			m.broadcastEvent("streams:log", payload)
		case "catalog_updated":
			m.broadcastEvent("catalog:updated", payload)
		case "app_tunnels_changed":
			m.broadcastEvent("apptunnels:changed", payload)
		case "relay_status", "kill_switch":
			stats := m.clusterStats()
			m.broadcastEvent("cluster:stats", stats)
			m.notifyNativeListener(stats)
		}
	})

	m.mu.Lock()
	m.unsub = unsub
	m.mu.Unlock()

	if err := engine.Start(runCtx); err != nil {
		m.Stop()
		return "", fmt.Errorf("mastercore: start engine: %w", err)
	}

	srv := &http.Server{
		Handler:           m.buildHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	m.mu.Lock()
	m.httpSrv = srv
	m.mu.Unlock()

	go func() {
		_ = srv.Serve(ln)
	}()

	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				stats := m.clusterStats()
				m.broadcastEvent("cluster:stats", stats)
				m.notifyNativeListener(stats)
			}
		}
	}()

	return "http://" + m.bridgeAddr, nil
}

// Stop shuts down the loopback HTTP bridge, closes all WebSockets, and stops LocalCore cleanly.
func (m *MasterCore) Stop() {
	m.mu.Lock()
	if !m.started {
		m.mu.Unlock()
		return
	}
	m.started = false
	cancel := m.runCancel
	unsub := m.unsub
	srv := m.httpSrv
	eng := m.engine
	m.runCancel = nil
	m.unsub = nil
	m.httpSrv = nil
	m.engine = nil
	m.listener = nil
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if unsub != nil {
		unsub()
	}
	m.closeAllWS()
	if srv != nil {
		ctx, c := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		c()
	}
	if eng != nil {
		_ = eng.Stop()
	}
}

// BridgeURL returns the loopback HTTP base URL (e.g. "http://127.0.0.1:54321").
func (m *MasterCore) BridgeURL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.bridgeAddr == "" {
		return ""
	}
	return "http://" + m.bridgeAddr
}

// SessionToken returns the per-launch 256-bit loopback bridge authentication token.
func (m *MasterCore) SessionToken() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessionToken
}

// ProxyPort returns the local loopback unified SOCKS5/HTTP proxy port (0 if stopped).
func (m *MasterCore) ProxyPort() int {
	m.mu.Lock()
	eng := m.engine
	m.mu.Unlock()
	if eng == nil {
		return 0
	}
	return eng.UnifiedProxyPort()
}

// ConnectRelayJSON parses a JSON RelayConnectionConfig, persists it, and connects to the Relay.
func (m *MasterCore) ConnectRelayJSON(cfgJSON string) error {
	var cfg protocol.RelayConnectionConfig
	if err := json.Unmarshal([]byte(cfgJSON), &cfg); err != nil {
		return fmt.Errorf("invalid relay config JSON: %w", err)
	}
	return m.connectRelay(cfg)
}

// DisconnectRelay disconnects from the active Relay Server.
func (m *MasterCore) DisconnectRelay() error {
	m.mu.Lock()
	eng := m.engine
	m.mu.Unlock()
	if eng == nil {
		return errors.New("mastercore is not running")
	}
	return eng.DisconnectRelay()
}

// StatusJSON returns a JSON snapshot of ClusterStats for native mobile notifications/UI.
func (m *MasterCore) StatusJSON() string {
	stats := m.clusterStats()
	raw, _ := json.Marshal(stats)
	return string(raw)
}

func (m *MasterCore) connectRelay(cfg protocol.RelayConnectionConfig) error {
	m.mu.Lock()
	eng := m.engine
	dataDir := m.dataDir
	m.mu.Unlock()
	if eng == nil {
		return errors.New("mastercore is not running")
	}
	cfg.TunnelAddr = strings.TrimSpace(cfg.TunnelAddr)
	cfg.ControlAddr = strings.TrimSpace(cfg.ControlAddr)
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.PinnedSHA256 = crypto.NormalizeFingerprint(cfg.PinnedSHA256)
	if cfg.TunnelAddr != "" && cfg.ControlAddr == "" {
		cfg.ControlAddr = cfg.TunnelAddr
	}
	saveRelayConfig(dataDir, cfg)
	return eng.ConnectRelay(cfg)
}

func (m *MasterCore) clusterStats() protocol.ClusterStats {
	m.mu.Lock()
	eng := m.engine
	m.mu.Unlock()
	if eng == nil {
		return protocol.ClusterStats{
			ConnectionState: protocol.ConnStateDisconnected,
			Version:         buildinfo.Version,
		}
	}
	return eng.GetClusterStats(0, 0)
}

func (m *MasterCore) notifyNativeListener(stats protocol.ClusterStats) {
	m.mu.Lock()
	l := m.eventListener
	m.mu.Unlock()
	if l == nil {
		return
	}
	if raw, err := json.Marshal(stats); err == nil {
		l.OnStateChanged(string(raw))
	}
}

func loadRelayConfig(dataDir string) protocol.RelayConnectionConfig {
	var cfg protocol.RelayConnectionConfig
	raw, err := os.ReadFile(filepath.Join(dataDir, "relay.json"))
	if err != nil {
		return cfg
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	_ = json.Unmarshal(raw, &cfg)
	cfg.TunnelAddr = strings.TrimSpace(cfg.TunnelAddr)
	cfg.ControlAddr = strings.TrimSpace(cfg.ControlAddr)
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.PinnedSHA256 = crypto.NormalizeFingerprint(cfg.PinnedSHA256)
	if cfg.TunnelAddr != "" && cfg.ControlAddr == "" {
		cfg.ControlAddr = cfg.TunnelAddr
	}
	return cfg
}

func saveRelayConfig(dataDir string, cfg protocol.RelayConnectionConfig) {
	if dataDir == "" {
		return
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dataDir, "relay.json"), data, 0o600)
}
