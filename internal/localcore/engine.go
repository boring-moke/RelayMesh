package localcore

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	rmcrypto "github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

const (
	defaultChannelTestURL = "https://api.ip.sb/ip"
	probeAllConcurrency   = 20
)

// Config holds startup settings for the RelayMesh Local Core Engine.
type Config struct {
	DataDir            string
	UnifiedProxyPort   int
	DedicatedPortStart int
	DedicatedPortEnd   int
	RelayTunnelAddr    string
	RelayControlAddr   string
	AuthToken          string
	InsecureTLS        bool
	PinnedCertSHA256   string
}

// ChannelTestResult summarizes a live HTTP/HTTPS verification probe through a node's local proxy.
type ChannelTestResult struct {
	OK          bool   `json:"ok"`
	StatusCode  int    `json:"statusCode"`
	LatencyMs   int64  `json:"latencyMs"`
	TargetURL   string `json:"targetUrl"`
	BodyPreview string `json:"bodyPreview"`
	ProxyUsed   string `json:"proxyUsed"`
	Error       string `json:"error,omitempty"`
}

// Engine coordinates ChannelStore, TunnelClient, and ProxyGateway
// as an independent pure-Go local core with clean event callbacks.
type Engine struct {
	store      *ChannelStore
	tunnel     *TunnelClient
	gateway    *ProxyGateway
	catalog    *CatalogManager
	appTunnels *appTunnelManager

	mu        sync.Mutex
	cfg       Config
	started   bool
	runCtx    context.Context
	runCancel context.CancelFunc
	startedAt time.Time

	subMu       sync.RWMutex
	subSeq      atomic.Uint64
	subscribers map[uint64]func(eventType string, payload any)

	// Optional hooks used only in unit tests for in-memory proxy & HTTPS verification.
	httpTestDialContext func(ctx context.Context, network, addr string) (net.Conn, error)
	httpTestTLSConfig   *tls.Config
}

// NewEngine constructs a Local Core Engine without starting network listeners yet.
func NewEngine(cfg Config) (*Engine, error) {
	cfg.RelayTunnelAddr = strings.TrimSpace(cfg.RelayTunnelAddr)
	cfg.RelayControlAddr = strings.TrimSpace(cfg.RelayControlAddr)
	cfg.AuthToken = strings.TrimSpace(cfg.AuthToken)
	cfg.PinnedCertSHA256 = rmcrypto.NormalizeFingerprint(cfg.PinnedCertSHA256)

	store, err := NewChannelStore(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("init channel store: %w", err)
	}

	e := &Engine{
		cfg:         cfg,
		store:       store,
		catalog:     newCatalogManager(cfg.DataDir),
		subscribers: make(map[uint64]func(eventType string, payload any)),
	}
	e.appTunnels = newAppTunnelManager(e)

	e.tunnel = NewTunnelClient(store, TunnelClientConfig{}, TunnelCallbacks{
		OnSnapshot: func(nodes []protocol.NodeInfo) {
			e.ensurePersistedPorts(nodes)
			e.emitEvent("snapshot", nodes)
		},
		OnNodeUpsert: func(node protocol.NodeInfo) {
			if node.LocalPort > 0 {
				e.ensureNodePort(node.ID, node.LocalPort)
			}
			e.emitEvent("node_upsert", node)
		},
		OnNodeRemove: func(nodeID string) {
			e.gateway.KillNodeStreams(nodeID)
			e.emitEvent("node_remove", map[string]string{"nodeId": nodeID})
		},
		OnMetricsBatch: func(metrics []protocol.NodeMetricsDelta) {
			e.emitEvent("metrics_batch", metrics)
		},
		OnCatalogSync: func(snap appcatalog.CatalogSnapshot) {
			e.emitEvent("catalog_updated", e.catalog.State())
		},
		OnRelayStatusChange: func(status TunnelStatus) {
			if status.Connected {
				// Auto-register the Master Console's Application Service Catalog to the Relay Server upon connect!
				go func() {
					_, _ = e.SyncCatalogToRelay()
				}()
			}
			if !status.Connected && (status.ConnectionState == protocol.ConnStateReconnecting || status.ConnectionState == protocol.ConnStateDisconnected) {
				e.gateway.KillAllStreams()
			}
			e.emitEvent("relay_status", map[string]any{
				"connected":       status.Connected,
				"connectionState": status.ConnectionState,
				"relayId":         status.RelayID,
				"certFingerprint": status.CertFingerprint,
				"tlsMode":         status.TLSMode,
				"error":           status.LastError,
			})
		},
	})

	e.gateway = NewProxyGateway(store, e.tunnel, ProxyGatewayConfig{
		UnifiedPort:        cfg.UnifiedProxyPort,
		DedicatedPortStart: cfg.DedicatedPortStart,
		DedicatedPortEnd:   cfg.DedicatedPortEnd,
		AuthToken:          cfg.AuthToken,
		OnStreamLog: func(entry protocol.StreamLogEntry) {
			e.emitEvent("stream_log", entry)
		},
	})

	return e, nil
}

// Start launches the local dual-mode ProxyGateway and initiates Relay connections if configured.
func (e *Engine) Start(ctx context.Context) error {
	e.mu.Lock()
	if e.started {
		e.mu.Unlock()
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	e.runCtx = runCtx
	e.runCancel = cancel
	e.startedAt = time.Now()

	if err := e.gateway.Start(runCtx); err != nil {
		cancel()
		e.runCtx = nil
		e.runCancel = nil
		e.mu.Unlock()
		return err
	}
	e.started = true
	relayCfg := protocol.RelayConnectionConfig{
		TunnelAddr:         e.cfg.RelayTunnelAddr,
		ControlAddr:        e.cfg.RelayControlAddr,
		Token:              e.cfg.AuthToken,
		PinnedSHA256:       e.cfg.PinnedCertSHA256,
		InsecureSkipVerify: e.cfg.InsecureTLS,
	}
	if relayCfg.ControlAddr == "" && relayCfg.TunnelAddr != "" {
		relayCfg.ControlAddr = relayCfg.TunnelAddr
		e.cfg.RelayControlAddr = relayCfg.ControlAddr
	}
	e.mu.Unlock()

	if relayCfg.TunnelAddr != "" || relayCfg.ControlAddr != "" {
		_ = e.tunnel.Connect(runCtx, relayCfg)
	}
	return nil
}

// Stop gracefully shuts down the Relay tunnel and ProxyGateway.
func (e *Engine) Stop() error {
	e.mu.Lock()
	if !e.started {
		e.mu.Unlock()
		return nil
	}
	e.started = false
	cancel := e.runCancel
	e.runCancel = nil
	e.mu.Unlock()

	e.appTunnels.stopAll()
	e.tunnel.Disconnect()
	err := e.gateway.Stop()
	if cancel != nil {
		cancel()
	}
	return err
}

// ConnectRelay connects (or switches) the data-plane and control-plane tunnel to a Relay Server
// using dynamic TLS pinning and HMAC-SHA256 authentication parameters.
func (e *Engine) ConnectRelay(cfg protocol.RelayConnectionConfig) error {
	cfg.TunnelAddr = strings.TrimSpace(cfg.TunnelAddr)
	cfg.ControlAddr = strings.TrimSpace(cfg.ControlAddr)
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.PinnedSHA256 = rmcrypto.NormalizeFingerprint(cfg.PinnedSHA256)

	if cfg.TunnelAddr == "" && cfg.ControlAddr == "" {
		return errors.New("at least one of tunnelAddr or controlAddr must be provided")
	}
	if cfg.ControlAddr == "" && cfg.TunnelAddr != "" {
		cfg.ControlAddr = cfg.TunnelAddr
	}

	e.mu.Lock()
	ctx := e.runCtx
	if ctx == nil {
		ctx = context.Background()
	}
	e.cfg.RelayTunnelAddr = cfg.TunnelAddr
	e.cfg.RelayControlAddr = cfg.ControlAddr
	e.cfg.AuthToken = cfg.Token
	e.cfg.PinnedCertSHA256 = cfg.PinnedSHA256
	e.cfg.InsecureTLS = cfg.InsecureSkipVerify
	e.mu.Unlock()

	// Synchronize unified proxy port authentication token with the active cluster secret.
	e.gateway.SetAuthToken(cfg.Token)

	return e.tunnel.Connect(ctx, cfg)
}

// GetRelayConfig returns the currently configured Relay connection & TLS pinning parameters.
func (e *Engine) GetRelayConfig() protocol.RelayConnectionConfig {
	e.mu.Lock()
	defer e.mu.Unlock()
	return protocol.RelayConnectionConfig{
		TunnelAddr:         e.cfg.RelayTunnelAddr,
		ControlAddr:        e.cfg.RelayControlAddr,
		Token:              e.cfg.AuthToken,
		PinnedSHA256:       e.cfg.PinnedCertSHA256,
		InsecureSkipVerify: e.cfg.InsecureTLS,
	}
}

// DisconnectRelay closes active Relay connections, marks all exit nodes offline, and severs all streams.
func (e *Engine) DisconnectRelay() error {
	e.tunnel.Disconnect()
	e.gateway.KillAllStreams()
	e.store.MarkAllRelayNodesOffline()
	status := e.tunnel.Status()
	e.emitEvent("relay_status", map[string]any{
		"connected":       false,
		"connectionState": status.ConnectionState,
		"relayId":         "",
		"certFingerprint": "",
		"tlsMode":         status.TLSMode,
		"error":           "",
	})
	return nil
}

// GetClusterStats computes a live summary of all exit nodes, proxy ports, and Relay health.
func (e *Engine) GetClusterStats(runningApps int, extAPIPort int) protocol.ClusterStats {
	status := e.tunnel.Status()

	e.mu.Lock()
	startedAt := e.startedAt
	tunnelAddr := status.TunnelAddr
	if tunnelAddr == "" {
		tunnelAddr = e.cfg.RelayTunnelAddr
	}
	controlAddr := status.ControlAddr
	if controlAddr == "" {
		controlAddr = e.cfg.RelayControlAddr
	}
	tlsMode := status.TLSMode
	if tlsMode == "" {
		tlsMode = ComputeTLSMode(e.cfg.PinnedCertSHA256, e.cfg.InsecureTLS)
	}
	e.mu.Unlock()

	var uptimeSec int64
	if !startedAt.IsZero() {
		uptimeSec = int64(time.Since(startedAt).Seconds())
		if uptimeSec < 0 {
			uptimeSec = 0
		}
	}

	connState := status.ConnectionState
	if connState == "" {
		connState = protocol.ConnStateDisconnected
	}

	stats := protocol.ClusterStats{
		RelayConnected:   status.Connected,
		ConnectionState:  connState,
		LastError:        status.LastError,
		RelayAddr:        tunnelAddr,
		RelayControlAddr: controlAddr,
		RelayID:          status.RelayID,
		CertFingerprint:  status.CertFingerprint,
		TLSMode:          tlsMode,
		UnifiedProxyPort: e.gateway.UnifiedPort(),
		ExtensionAPIPort: extAPIPort,
		GlobalKillSwitch: e.gateway.GlobalKillSwitch(),
		RunningApps:      runningApps,
		UptimeSec:        uptimeSec,
		Version:          buildinfo.Version,
	}
	e.store.FillClusterStats(&stats)
	return stats
}

// ListNodes returns a sorted snapshot of all tracked remote exit nodes.
func (e *Engine) ListNodes() []protocol.NodeInfo {
	return e.store.ListNodes()
}

// GetNode returns a cloned NodeInfo for nodeID.
func (e *Engine) GetNode(nodeID string) (*protocol.NodeInfo, error) {
	return e.store.GetNode(nodeID)
}

// UpdateChannelConfig applies mutable local overrides (Alias, Group, Tags, Notes,
// KillSwitch, BandwidthLimitKbps, LocalPort) and persists them atomically.
func (e *Engine) UpdateChannelConfig(update protocol.ChannelConfigUpdate) (*protocol.NodeInfo, error) {
	if _, err := e.store.GetNode(update.NodeID); err != nil {
		return nil, err
	}

	if update.LocalPort != nil {
		requestedPort := *update.LocalPort
		if requestedPort > 0 {
			boundPort, err := e.gateway.AllocateNodePort(update.NodeID, requestedPort)
			if err != nil {
				return nil, err
			}
			update.LocalPort = &boundPort
		} else {
			if err := e.gateway.ReleaseNodePort(update.NodeID); err != nil {
				return nil, err
			}
			zero := 0
			update.LocalPort = &zero
		}
	}

	updated, err := e.store.UpdateChannelConfig(update)
	if err != nil {
		return nil, err
	}

	if update.KillSwitch != nil && *update.KillSwitch {
		e.gateway.KillNodeStreams(update.NodeID)
	}
	if update.BandwidthLimitKbps != nil {
		e.gateway.UpdateNodeRateLimit(update.NodeID, *update.BandwidthLimitKbps)
	}

	e.emitEvent("node_upsert", *updated)
	return updated, nil
}

// AllocateNodePort binds a dedicated no-auth local proxy port for nodeID and persists the binding.
func (e *Engine) AllocateNodePort(nodeID string, preferredPort int) (int, error) {
	if _, err := e.store.GetNode(nodeID); err != nil {
		return 0, err
	}
	port, err := e.gateway.AllocateNodePort(nodeID, preferredPort)
	if err != nil {
		return 0, err
	}
	if err := e.store.SetNodeLocalPort(nodeID, port); err != nil {
		_ = e.gateway.ReleaseNodePort(nodeID)
		return 0, err
	}
	if updated, err := e.store.GetNode(nodeID); err == nil {
		e.emitEvent("node_upsert", *updated)
	}
	return port, nil
}

// ReleaseNodePort closes a node's dedicated local proxy port and clears its persisted binding.
func (e *Engine) ReleaseNodePort(nodeID string) error {
	if err := e.gateway.ReleaseNodePort(nodeID); err != nil {
		return err
	}
	if err := e.store.SetNodeLocalPort(nodeID, 0); err != nil {
		return err
	}
	if updated, err := e.store.GetNode(nodeID); err == nil {
		e.emitEvent("node_upsert", *updated)
	}
	return nil
}

// ProbeNodeLatency measures round-trip tunnel latency to nodeID over the encrypted Relay tunnel.
func (e *Engine) ProbeNodeLatency(ctx context.Context, nodeID string) (int64, error) {
	node, err := e.store.GetNode(nodeID)
	if err != nil {
		return 0, err
	}
	if e.gateway.GlobalKillSwitch() || node.KillSwitch || node.Status != protocol.NodeStatusOnline {
		return 0, errors.New("node is offline or blocked by kill switch")
	}
	return e.tunnel.PingNode(ctx, nodeID)
}

// ProbeAllNodes concurrently probes RTT across all online, non-kill-switched nodes
// with bounded concurrency (20) and returns the number of successfully probed nodes.
func (e *Engine) ProbeAllNodes(ctx context.Context) int {
	if e.gateway.GlobalKillSwitch() {
		return 0
	}
	if ctx == nil {
		ctx = context.Background()
	}

	nodes := e.store.ListNodes()
	targets := make([]string, 0, len(nodes))
	for i := range nodes {
		if nodes[i].Status == protocol.NodeStatusOnline && !nodes[i].KillSwitch {
			targets = append(targets, nodes[i].ID)
		}
	}
	if len(targets) == 0 {
		return 0
	}

	sem := make(chan struct{}, probeAllConcurrency)
	var (
		wg        sync.WaitGroup
		succeeded atomic.Int64
	)

	for _, nodeID := range targets {
		select {
		case <-ctx.Done():
			goto wait
		case sem <- struct{}{}:
		}

		wg.Add(1)
		go func(id string) {
			defer func() {
				<-sem
				wg.Done()
			}()
			probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			if _, err := e.ProbeNodeLatency(probeCtx, id); err == nil {
				succeeded.Add(1)
			}
		}(nodeID)
	}

wait:
	wg.Wait()

	count := int(succeeded.Load())
	if count > 0 {
		e.emitEvent("snapshot", e.store.ListNodes())
	}
	return count
}

// TestChannelHTTP executes a live HTTP/HTTPS GET request routed through nodeID's local proxy
// (dedicated port if bound, otherwise unified auth-routing port) to verify end-to-end egress.
// Defaults to https://api.ip.sb/ip when targetURL is empty.
func (e *Engine) TestChannelHTTP(ctx context.Context, nodeID string, targetURL string) (*ChannelTestResult, error) {
	targetURL = strings.TrimSpace(targetURL)
	if targetURL == "" {
		targetURL = defaultChannelTestURL
	}
	parsedTarget, err := url.Parse(targetURL)
	if err != nil || (parsedTarget.Scheme != "http" && parsedTarget.Scheme != "https") || parsedTarget.Host == "" {
		return &ChannelTestResult{
			OK:        false,
			TargetURL: targetURL,
			Error:     "invalid target URL (must be http:// or https://)",
		}, errors.New("invalid target URL")
	}

	if _, err := e.store.GetNode(nodeID); err != nil {
		return &ChannelTestResult{
			OK:        false,
			TargetURL: targetURL,
			Error:     err.Error(),
		}, err
	}

	var (
		proxyURL     *url.URL
		proxyDisplay string
	)
	if dedicatedPort := e.gateway.GetNodePort(nodeID); dedicatedPort > 0 {
		proxyURL = &url.URL{
			Scheme: "http",
			Host:   fmt.Sprintf("127.0.0.1:%d", dedicatedPort),
		}
		proxyDisplay = proxyURL.String()
	} else {
		uPort := e.gateway.UnifiedPort()
		if uPort <= 0 {
			return &ChannelTestResult{
				OK:        false,
				TargetURL: targetURL,
				Error:     "proxy gateway is not started",
			}, errors.New("proxy gateway is not started")
		}
		proxyURL = &url.URL{
			Scheme: "http",
			User:   url.UserPassword(nodeID, e.gateway.AuthToken()),
			Host:   fmt.Sprintf("127.0.0.1:%d", uPort),
		}
		proxyDisplay = fmt.Sprintf("http://%s@127.0.0.1:%d", nodeID, uPort)
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyURL(proxyURL),
		DialContext:           e.httpTestDialContext,
		TLSClientConfig:       e.httpTestTLSConfig,
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{Transport: transport}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return &ChannelTestResult{
			OK:        false,
			TargetURL: targetURL,
			ProxyUsed: proxyDisplay,
			Error:     err.Error(),
		}, err
	}
	req.Header.Set("User-Agent", "RelayMesh-ChannelProbe/2.0")

	start := time.Now()
	resp, err := client.Do(req)
	latencyMs := time.Since(start).Milliseconds()
	if err != nil {
		return &ChannelTestResult{
			OK:        false,
			LatencyMs: latencyMs,
			TargetURL: targetURL,
			ProxyUsed: proxyDisplay,
			Error:     err.Error(),
		}, nil
	}
	defer resp.Body.Close()

	previewBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	preview := strings.TrimSpace(string(previewBytes))
	ok := resp.StatusCode >= 200 && resp.StatusCode < 400
	errMsg := ""
	if !ok {
		errMsg = fmt.Sprintf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
		if preview != "" {
			errMsg = errMsg + ": " + preview
		}
	}

	return &ChannelTestResult{
		OK:          ok,
		StatusCode:  resp.StatusCode,
		LatencyMs:   latencyMs,
		TargetURL:   targetURL,
		BodyPreview: preview,
		ProxyUsed:   proxyDisplay,
		Error:       errMsg,
	}, nil
}

// GetNodeStreamLogs returns recent proxied connection logs for a specific node (newest first).
func (e *Engine) GetNodeStreamLogs(nodeID string, limit int) []protocol.StreamLogEntry {
	return e.store.GetNodeStreamLogs(nodeID, limit)
}

// GetAllStreamLogs returns recent proxied connection logs across all nodes (newest first).
func (e *Engine) GetAllStreamLogs(limit int) []protocol.StreamLogEntry {
	return e.store.GetAllStreamLogs(limit)
}

// SetGlobalKillSwitch toggles the global kill switch, immediately severing all active streams when enabled.
func (e *Engine) SetGlobalKillSwitch(enabled bool) {
	e.gateway.SetGlobalKillSwitch(enabled)
	e.emitEvent("kill_switch", map[string]any{"enabled": enabled})
}

// GlobalKillSwitch returns whether the global kill switch is engaged.
func (e *Engine) GlobalKillSwitch() bool {
	return e.gateway.GlobalKillSwitch()
}

// DisconnectNode severs all active streams for nodeID, marks it offline locally,
// and forwards a disconnect command to the Relay Server.
func (e *Engine) DisconnectNode(nodeID string) error {
	if _, err := e.store.GetNode(nodeID); err != nil {
		return err
	}

	e.gateway.KillNodeStreams(nodeID)

	updated, err := e.store.SetNodeStatus(nodeID, protocol.NodeStatusOffline)
	if err == nil {
		e.emitEvent("node_upsert", updated)
	}
	if sendErr := e.tunnel.SendControlCommand("disconnect_node", map[string]any{"nodeId": nodeID}); sendErr != nil && !errors.Is(sendErr, ErrControlNotConnected) {
		return sendErr
	}
	return nil
}

// SubscribeEvents registers a fan-out callback for all engine events and returns an unsubscribe closure.
func (e *Engine) SubscribeEvents(fn func(eventType string, payload any)) (unsubscribe func()) {
	if fn == nil {
		return func() {}
	}
	id := e.subSeq.Add(1)
	e.subMu.Lock()
	e.subscribers[id] = fn
	e.subMu.Unlock()

	return func() {
		e.subMu.Lock()
		delete(e.subscribers, id)
		e.subMu.Unlock()
	}
}

// UnifiedProxyPort returns the actual loopback port currently bound by the unified proxy listener.
func (e *Engine) UnifiedProxyPort() int {
	return e.gateway.UnifiedPort()
}

// SetBoundInstances updates the count of bound local app/browser instances for a node.
func (e *Engine) SetBoundInstances(nodeID string, count int) {
	e.store.SetBoundInstances(nodeID, count)
}

// Store returns the underlying ChannelStore.
func (e *Engine) Store() *ChannelStore {
	return e.store
}

// Gateway returns the underlying ProxyGateway.
func (e *Engine) Gateway() *ProxyGateway {
	return e.gateway
}

// Tunnel returns the underlying TunnelClient.
func (e *Engine) Tunnel() *TunnelClient {
	return e.tunnel
}

func (e *Engine) emitEvent(eventType string, payload any) {
	e.subMu.RLock()
	if len(e.subscribers) == 0 {
		e.subMu.RUnlock()
		return
	}
	cbs := make([]func(string, any), 0, len(e.subscribers))
	for _, cb := range e.subscribers {
		cbs = append(cbs, cb)
	}
	e.subMu.RUnlock()

	for _, cb := range cbs {
		cb(eventType, payload)
	}
}

func (e *Engine) ensurePersistedPorts(nodes []protocol.NodeInfo) {
	for i := range nodes {
		if nodes[i].LocalPort > 0 {
			e.ensureNodePort(nodes[i].ID, nodes[i].LocalPort)
		}
	}
}

func (e *Engine) ensureNodePort(nodeID string, preferredPort int) {
	if preferredPort <= 0 || e.gateway.GetNodePort(nodeID) > 0 {
		return
	}
	_, _ = e.gateway.AllocateNodePort(nodeID, preferredPort)
}
