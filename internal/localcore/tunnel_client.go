package localcore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	rmcrypto "github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

const (
	defaultInitialBackoff  = 300 * time.Millisecond
	defaultMaxBackoff      = 15 * time.Second
	defaultPingInterval    = 15 * time.Second
	defaultPingTimeout     = 8 * time.Second
	defaultMaxPingFailures = 2
	streamRetryMaxWait     = 2 * time.Second
	wsReadLimitBytes       = 16 << 20 // 16 MiB (handles 1,000+ node snapshots safely)
	wsPingInterval         = 20 * time.Second
	wsPongTimeout          = 60 * time.Second
)

var (
	// ErrRelayNotConnected indicates the data-plane Yamux session is not currently established.
	ErrRelayNotConnected = errors.New("relay tunnel is not connected")

	// ErrControlNotConnected indicates the control-plane WebSocket is not currently connected.
	ErrControlNotConnected = errors.New("relay control channel is not connected")
)

// StreamOpenError wraps a non-OK StreamOpenResp returned by the Relay or Exit Agent.
type StreamOpenError struct {
	Status uint8
	ErrMsg string
}

func (e *StreamOpenError) Error() string {
	if e.ErrMsg != "" {
		return fmt.Sprintf("stream open failed (%s): %s", protocol.StatusText(e.Status), e.ErrMsg)
	}
	return fmt.Sprintf("stream open failed: %s", protocol.StatusText(e.Status))
}

// TunnelStatus snapshots the full connection state machine of TunnelClient.
type TunnelStatus struct {
	Connected       bool   `json:"connected"`
	ConnectionState string `json:"connectionState"`
	LastError       string `json:"lastError,omitempty"`
	RelayID         string `json:"relayId"`
	TunnelAddr      string `json:"tunnelAddr"`
	ControlAddr     string `json:"controlAddr"`
	CertFingerprint string `json:"certFingerprint,omitempty"`
	TLSMode         string `json:"tlsMode,omitempty"` // "pinned" | "system-ca" | "insecure"
}

// TunnelCallbacks receives lifecycle and control-plane events from TunnelClient.
type TunnelCallbacks struct {
	OnSnapshot          func(nodes []protocol.NodeInfo)
	OnNodeUpsert        func(node protocol.NodeInfo)
	OnNodeRemove        func(nodeID string)
	OnMetricsBatch      func(metrics []protocol.NodeMetricsDelta)
	OnCatalogSync       func(snap appcatalog.CatalogSnapshot)
	OnRelayStatusChange func(status TunnelStatus)
}

// TunnelClientConfig configures identity, watchdog timers, and backoff behavior for TunnelClient.
type TunnelClientConfig struct {
	ClientID        string
	InitialBackoff  time.Duration
	MaxBackoff      time.Duration
	PingInterval    time.Duration
	PingTimeout     time.Duration
	MaxPingFailures int
	// DialContext optionally overrides TCP dialing (defaults to net.Dialer).
	DialContext func(ctx context.Context, network, address string) (net.Conn, error)
}

// TunnelClient maintains both the TLS 1.3 + Yamux data-plane tunnel (with Protocol v2
// HMAC-SHA256 anti-replay authentication) and the TLS 1.3 WSS control-plane channel
// to a RelayMesh Relay Server.
type TunnelClient struct {
	store     *ChannelStore
	callbacks TunnelCallbacks
	cfg       TunnelClientConfig
	hostname  string

	streamIDSeq atomic.Uint64

	lifecycleMu sync.Mutex
	runCancel   context.CancelFunc
	wg          sync.WaitGroup

	mu              sync.RWMutex
	connCfg         protocol.RelayConnectionConfig
	session         *yamux.Session
	sessionWaitCh   chan struct{}
	connected       bool
	state           string
	lastError       string
	relayID         string
	certFingerprint string
	tlsMode         string

	wsMu      sync.RWMutex
	wsConn    *websocket.Conn
	wsWriteMu sync.Mutex
}

// NewTunnelClient creates a TunnelClient backed by the provided ChannelStore.
func NewTunnelClient(store *ChannelStore, cfg TunnelClientConfig, callbacks TunnelCallbacks) *TunnelClient {
	if cfg.ClientID == "" {
		cfg.ClientID = "local-" + rmcrypto.GenerateRandomToken(8)
	}
	if cfg.InitialBackoff <= 0 {
		cfg.InitialBackoff = defaultInitialBackoff
	}
	if cfg.MaxBackoff <= 0 {
		cfg.MaxBackoff = defaultMaxBackoff
	}
	if cfg.PingInterval <= 0 {
		cfg.PingInterval = defaultPingInterval
	}
	if cfg.PingTimeout <= 0 {
		cfg.PingTimeout = defaultPingTimeout
	}
	if cfg.MaxPingFailures <= 0 {
		cfg.MaxPingFailures = defaultMaxPingFailures
	}
	host, _ := os.Hostname()
	return &TunnelClient{
		store:     store,
		callbacks: callbacks,
		cfg:       cfg,
		hostname:  host,
		state:     protocol.ConnStateDisconnected,
	}
}

// ComputeTLSMode returns "pinned", "insecure", or "system-ca" for the given TLS parameters.
func ComputeTLSMode(pinnedSHA256 string, insecureSkipVerify bool) string {
	if rmcrypto.NormalizeFingerprint(pinnedSHA256) != "" {
		return "pinned"
	}
	if insecureSkipVerify {
		return "insecure"
	}
	return "system-ca"
}

// Connect starts (or switches) the background data-plane and control-plane loops using
// dynamic per-connection TLS pinning and HMAC-SHA256 authentication parameters.
func (c *TunnelClient) Connect(parentCtx context.Context, connCfg protocol.RelayConnectionConfig) error {
	connCfg.TunnelAddr = strings.TrimSpace(connCfg.TunnelAddr)
	connCfg.ControlAddr = strings.TrimSpace(connCfg.ControlAddr)
	connCfg.Token = strings.TrimSpace(connCfg.Token)
	connCfg.PinnedSHA256 = rmcrypto.NormalizeFingerprint(connCfg.PinnedSHA256)

	if connCfg.TunnelAddr == "" && connCfg.ControlAddr == "" {
		return errors.New("at least one of tunnelAddr or controlAddr must be provided")
	}

	var wsURL string
	if connCfg.ControlAddr != "" {
		var err error
		wsURL, err = buildControlWSURL(connCfg.ControlAddr)
		if err != nil {
			return err
		}
	}

	c.lifecycleMu.Lock()
	c.stopLoopsLocked(false)

	c.mu.Lock()
	c.connCfg = connCfg
	c.tlsMode = ComputeTLSMode(connCfg.PinnedSHA256, connCfg.InsecureSkipVerify)
	c.relayID = ""
	c.certFingerprint = ""
	c.lastError = ""
	c.connected = false
	c.state = protocol.ConnStateConnecting
	connectingSnap := c.statusLocked()
	c.mu.Unlock()

	if parentCtx == nil {
		parentCtx = context.Background()
	}
	runCtx, cancel := context.WithCancel(parentCtx)
	c.runCancel = cancel

	hasDataPlane := connCfg.TunnelAddr != ""
	if hasDataPlane {
		c.wg.Add(1)
		go c.dataPlaneLoop(runCtx, connCfg)
	}
	if wsURL != "" {
		c.wg.Add(1)
		go c.controlPlaneLoop(runCtx, wsURL, connCfg, !hasDataPlane)
	}
	c.lifecycleMu.Unlock()

	c.notifyStatus(connectingSnap)
	return nil
}

// Disconnect terminates active Relay connections, stops reconnect loops, and transitions
// the connection state machine to "disconnected".
func (c *TunnelClient) Disconnect() {
	c.lifecycleMu.Lock()
	snap, changed := c.stopLoopsLocked(true)
	c.lifecycleMu.Unlock()

	if changed {
		c.notifyStatus(snap)
	}
}

func (c *TunnelClient) stopLoopsLocked(transitionToDisconnected bool) (TunnelStatus, bool) {
	if c.runCancel != nil {
		c.runCancel()
		c.runCancel = nil
	}

	c.mu.Lock()
	sess := c.session
	wasConnected := c.connected
	prevState := c.state
	c.session = nil
	c.connected = false
	if transitionToDisconnected {
		c.state = protocol.ConnStateDisconnected
		c.lastError = ""
		c.certFingerprint = ""
		c.relayID = ""
	}
	c.notifySessionWaitersLocked()
	snap := c.statusLocked()
	c.mu.Unlock()

	if sess != nil {
		_ = sess.Close()
	}

	c.wsMu.Lock()
	ws := c.wsConn
	c.wsConn = nil
	c.wsMu.Unlock()

	if ws != nil {
		_ = ws.Close()
	}

	c.wg.Wait()

	if wasConnected && c.store != nil {
		c.store.MarkAllRelayNodesOffline()
	}

	changed := transitionToDisconnected && (wasConnected || prevState != protocol.ConnStateDisconnected)
	return snap, changed
}

// Status returns a point-in-time snapshot of the TunnelClient state machine.
func (c *TunnelClient) Status() TunnelStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.statusLocked()
}

func (c *TunnelClient) statusLocked() TunnelStatus {
	liveConn := c.connected
	if c.connCfg.TunnelAddr != "" {
		liveConn = c.connected && c.session != nil && !c.session.IsClosed()
	}
	return TunnelStatus{
		Connected:       liveConn,
		ConnectionState: c.state,
		LastError:       c.lastError,
		RelayID:         c.relayID,
		TunnelAddr:      c.connCfg.TunnelAddr,
		ControlAddr:     c.connCfg.ControlAddr,
		CertFingerprint: c.certFingerprint,
		TLSMode:         c.tlsMode,
	}
}

// OpenAppStream opens an authenticated StreamKindAppTunnel logical stream to a specific Exit node application.
func (c *TunnelClient) OpenAppStream(
	ctx context.Context,
	nodeID string,
	appID string,
	targetHost string,
	targetPort uint16,
) (net.Conn, *protocol.StreamOpenResp, error) {
	encodedHost := appcatalog.EncodeAppStreamHost(appID, targetHost)
	return c.OpenStream(ctx, nodeID, protocol.AddrTypeDomain, encodedHost, targetPort, protocol.StreamKindAppTunnel)
}

// SyncAppCatalogToRelay registers/updates the Master Console's Application Service Catalog on the Relay Server.
func (c *TunnelClient) SyncAppCatalogToRelay(ctx context.Context, apps []appcatalog.AppService) (appcatalog.CatalogSnapshot, error) {
	cfg := c.Config()
	ctrlAddr := strings.TrimSpace(cfg.ControlAddr)
	if ctrlAddr == "" {
		ctrlAddr = strings.TrimSpace(cfg.TunnelAddr)
	}
	if ctrlAddr == "" {
		return appcatalog.CatalogSnapshot{}, ErrControlNotConnected
	}
	apiURL, host, err := buildControlHTTPURL(ctrlAddr, "/api/apps")
	if err != nil {
		return appcatalog.CatalogSnapshot{}, err
	}

	bodyBytes, err := json.Marshal(map[string]any{"apps": apps})
	if err != nil {
		return appcatalog.CatalogSnapshot{}, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPut, apiURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return appcatalog.CatalogSnapshot{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.Token != "" {
		rmcrypto.SignControlHTTPHeaders(cfg.Token, http.MethodPut, "/api/apps", req.Header)
	}

	transport := &http.Transport{
		TLSClientConfig: rmcrypto.ClientTLSConfig(host, cfg.InsecureSkipVerify, cfg.PinnedSHA256),
		DialContext:     c.cfg.DialContext,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 8 * time.Second}

	resp, err := client.Do(req)
	if err != nil {
		return appcatalog.CatalogSnapshot{}, fmt.Errorf("sync app catalog to relay: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return appcatalog.CatalogSnapshot{}, fmt.Errorf("relay rejected app catalog (%d): %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}
	var snap appcatalog.CatalogSnapshot
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
		return appcatalog.CatalogSnapshot{}, fmt.Errorf("decode relay catalog response: %w", err)
	}
	return snap, nil
}

func buildControlHTTPURL(rawAddr, path string) (string, string, error) {
	wsURL, err := buildControlWSURL(rawAddr)
	if err != nil {
		return "", "", err
	}
	u, err := url.Parse(wsURL)
	if err != nil {
		return "", "", err
	}
	if u.Scheme == "ws" {
		u.Scheme = "http"
	} else {
		u.Scheme = "https"
	}
	u.Path = path
	u.RawQuery = ""
	return u.String(), u.Hostname(), nil
}

// Config returns a copy of the active RelayConnectionConfig.
func (c *TunnelClient) Config() protocol.RelayConnectionConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.connCfg
}

func (c *TunnelClient) notifyStatus(status TunnelStatus) {
	if c.callbacks.OnRelayStatusChange != nil {
		c.callbacks.OnRelayStatusChange(status)
	}
}

func (c *TunnelClient) notifySessionWaitersLocked() {
	if c.sessionWaitCh != nil {
		close(c.sessionWaitCh)
		c.sessionWaitCh = nil
	}
}

func (c *TunnelClient) waitForSession(ctx context.Context, failedSess *yamux.Session, maxWait time.Duration) (*yamux.Session, error) {
	deadline := time.Now().Add(maxWait)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}

	for {
		c.mu.Lock()
		if c.session != nil && c.session != failedSess && !c.session.IsClosed() {
			sess := c.session
			c.mu.Unlock()
			return sess, nil
		}
		if c.state == protocol.ConnStateDisconnected {
			c.mu.Unlock()
			return nil, ErrRelayNotConnected
		}
		if c.sessionWaitCh == nil {
			c.sessionWaitCh = make(chan struct{})
		}
		waitCh := c.sessionWaitCh
		c.mu.Unlock()

		rem := time.Until(deadline)
		if rem <= 0 {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, ErrRelayNotConnected
		}

		timer := time.NewTimer(rem)
		select {
		case <-waitCh:
			timer.Stop()
		case <-timer.C:
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, ErrRelayNotConnected
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		}
	}
}

// OpenStream opens a multiplexed Yamux logical stream to the Relay, performs the
// binary StreamOpenReq/StreamOpenResp handshake, and returns the ready net.Conn.
// If the underlying session is mid-reconnect or closes with EOF during open, OpenStream
// waits briefly for the reconnected session and retries once cleanly.
func (c *TunnelClient) OpenStream(
	ctx context.Context,
	nodeID string,
	addrType uint8,
	host string,
	port uint16,
	kind uint8,
) (net.Conn, *protocol.StreamOpenResp, error) {
	var failedSess *yamux.Session

	for attempt := 0; attempt < 2; attempt++ {
		c.mu.RLock()
		sess := c.session
		state := c.state
		c.mu.RUnlock()

		if sess == nil || sess.IsClosed() || sess == failedSess {
			if attempt == 0 && (state == protocol.ConnStateConnecting || state == protocol.ConnStateReconnecting) {
				var waitErr error
				sess, waitErr = c.waitForSession(ctx, failedSess, streamRetryMaxWait)
				if waitErr != nil {
					return nil, nil, waitErr
				}
			} else {
				return nil, nil, ErrRelayNotConnected
			}
		}

		stream, err := sess.OpenStream()
		if err != nil {
			if attempt == 0 && isRetryableSessionErr(err, sess) && ctx.Err() == nil {
				failedSess = sess
				nextSess, waitErr := c.waitForSession(ctx, failedSess, streamRetryMaxWait)
				if waitErr == nil && nextSess != nil {
					continue
				}
			}
			return nil, nil, fmt.Errorf("open yamux stream: %w", err)
		}

		conn, resp, openErr, transportRetryable := c.performStreamHandshake(ctx, sess, stream, nodeID, addrType, host, port, kind)
		if openErr == nil {
			return conn, resp, nil
		}
		if attempt == 0 && transportRetryable && ctx.Err() == nil {
			failedSess = sess
			nextSess, waitErr := c.waitForSession(ctx, failedSess, streamRetryMaxWait)
			if waitErr == nil && nextSess != nil {
				continue
			}
		}
		return nil, resp, openErr
	}

	return nil, nil, ErrRelayNotConnected
}

func (c *TunnelClient) performStreamHandshake(
	ctx context.Context,
	sess *yamux.Session,
	stream net.Conn,
	nodeID string,
	addrType uint8,
	host string,
	port uint16,
	kind uint8,
) (net.Conn, *protocol.StreamOpenResp, error, bool) {
	timeout := 15 * time.Second
	deadline := time.Now().Add(timeout)
	if dl, ok := ctx.Deadline(); ok {
		deadline = dl
		rem := time.Until(dl)
		if rem <= 0 {
			_ = stream.Close()
			return nil, nil, context.DeadlineExceeded, false
		}
		timeout = rem
	}
	if err := stream.SetDeadline(deadline); err != nil {
		_ = stream.Close()
		return nil, nil, fmt.Errorf("set stream deadline: %w", err), isRetryableSessionErr(err, sess)
	}

	var stopCancel func() bool
	if ctx.Done() != nil {
		stopCancel = context.AfterFunc(ctx, func() {
			_ = stream.SetDeadline(time.Now())
		})
	}

	req := &protocol.StreamOpenReq{
		Version:      protocol.WireVersion,
		Kind:         kind,
		TargetNodeID: nodeID,
		AddrType:     addrType,
		Host:         host,
		Port:         port,
		StreamID:     c.streamIDSeq.Add(1),
		TimeoutMs:    uint32(timeout.Milliseconds()),
	}

	if err := protocol.WriteStreamOpenReq(stream, req); err != nil {
		if stopCancel != nil {
			stopCancel()
		}
		_ = stream.Close()
		if ctx.Err() != nil {
			return nil, nil, ctx.Err(), false
		}
		return nil, nil, fmt.Errorf("write stream open req: %w", err), isRetryableSessionErr(err, sess)
	}

	resp, err := protocol.ReadStreamOpenResp(stream)
	if stopCancel != nil {
		if !stopCancel() && ctx.Err() != nil {
			_ = stream.Close()
			return nil, nil, ctx.Err(), false
		}
	}
	if err != nil {
		_ = stream.Close()
		if ctx.Err() != nil {
			return nil, nil, ctx.Err(), false
		}
		return nil, nil, fmt.Errorf("read stream open resp: %w", err), isRetryableSessionErr(err, sess)
	}

	// Clear handshake deadline so long-lived proxied streams run freely.
	if err := stream.SetDeadline(time.Time{}); err != nil {
		_ = stream.Close()
		return nil, nil, fmt.Errorf("clear stream deadline: %w", err), false
	}

	if resp.Status != protocol.StatusOK {
		_ = stream.Close()
		return nil, resp, &StreamOpenError{
			Status: resp.Status,
			ErrMsg: resp.ErrMsg,
		}, false
	}
	return stream, resp, nil, false
}

func isRetryableSessionErr(err error, sess *yamux.Session) bool {
	if err == nil {
		return false
	}
	if sess != nil && sess.IsClosed() {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, yamux.ErrSessionShutdown) || errors.Is(err, yamux.ErrConnectionReset) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "session shutdown") ||
		strings.Contains(msg, "eof") ||
		strings.Contains(msg, "closed")
}

// PingNode measures end-to-end tunnel RTT to a remote exit node using StreamKindPing.
func (c *TunnelClient) PingNode(ctx context.Context, nodeID string) (int64, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
	}
	start := time.Now()
	conn, resp, err := c.OpenStream(ctx, nodeID, protocol.AddrTypeDomain, "", 0, protocol.StreamKindPing)
	if err != nil {
		return 0, err
	}
	_ = conn.Close()

	rttMs := time.Since(start).Milliseconds()
	if rttMs <= 0 && resp != nil && resp.DialLatencyMs > 0 {
		rttMs = int64(resp.DialLatencyMs)
	}
	if rttMs < 1 {
		rttMs = 1
	}
	if c.store != nil {
		c.store.UpdateNodeRTT(nodeID, rttMs)
	}
	return rttMs, nil
}

// SendControlCommand sends a control command message to the Relay over the WebSocket channel.
func (c *TunnelClient) SendControlCommand(cmd string, payload map[string]any) error {
	c.wsMu.RLock()
	ws := c.wsConn
	c.wsMu.RUnlock()
	if ws == nil {
		return ErrControlNotConnected
	}

	msg := protocol.ControlMessage{
		Type:      protocol.CtrlMsgCommand,
		Timestamp: time.Now().UnixMilli(),
		Command:   cmd,
		Payload:   payload,
	}

	c.wsWriteMu.Lock()
	defer c.wsWriteMu.Unlock()
	_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := ws.WriteJSON(msg)
	_ = ws.SetWriteDeadline(time.Time{})
	return err
}

func (c *TunnelClient) dataPlaneLoop(ctx context.Context, connCfg protocol.RelayConnectionConfig) {
	defer c.wg.Done()

	backoff := c.cfg.InitialBackoff
	for {
		if ctx.Err() != nil {
			return
		}

		sess, relayID, certFP, err := c.dialDataPlane(ctx, connCfg)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			var snap TunnelStatus
			shouldNotify := false
			c.mu.Lock()
			errMsg := err.Error()
			if c.state != protocol.ConnStateReconnecting || c.lastError != errMsg || c.connected {
				c.connected = false
				c.state = protocol.ConnStateReconnecting
				c.lastError = errMsg
				snap = c.statusLocked()
				shouldNotify = true
			}
			c.mu.Unlock()
			if shouldNotify {
				c.notifyStatus(snap)
			}

			c.sleepWithBackoff(ctx, backoff)
			backoff = nextBackoff(backoff, c.cfg.MaxBackoff)
			continue
		}

		// Reset backoff upon successful v2 HMAC handshake.
		backoff = c.cfg.InitialBackoff

		c.mu.Lock()
		c.session = sess
		c.connected = true
		c.state = protocol.ConnStateConnected
		c.lastError = ""
		c.relayID = relayID
		c.certFingerprint = certFP
		c.notifySessionWaitersLocked()
		connectedSnap := c.statusLocked()
		c.mu.Unlock()

		c.notifyStatus(connectedSnap)

		// Monitor session health with active Yamux dead-peer ping watchdog.
		dropErr := c.waitForSessionDrop(ctx, sess)
		if ctx.Err() != nil {
			return
		}

		wasOwner := false
		var dropSnap TunnelStatus
		c.mu.Lock()
		if c.session == sess {
			c.session = nil
			c.connected = false
			c.state = protocol.ConnStateReconnecting
			if dropErr != nil {
				c.lastError = dropErr.Error()
			} else {
				c.lastError = "relay tunnel closed"
			}
			dropSnap = c.statusLocked()
			wasOwner = true
		}
		c.mu.Unlock()

		if wasOwner {
			if c.store != nil {
				c.store.MarkAllRelayNodesOffline()
			}
			c.notifyStatus(dropSnap)
		}

		c.sleepWithBackoff(ctx, backoff)
		backoff = nextBackoff(backoff, c.cfg.MaxBackoff)
	}
}

func (c *TunnelClient) waitForSessionDrop(ctx context.Context, sess *yamux.Session) error {
	ticker := time.NewTicker(c.cfg.PingInterval)
	defer ticker.Stop()

	failures := 0
	for {
		select {
		case <-ctx.Done():
			_ = sess.Close()
			return ctx.Err()
		case <-sess.CloseChan():
			return errors.New("relay tunnel closed")
		case <-ticker.C:
			pingErr := pingSessionWithTimeout(ctx, sess, c.cfg.PingTimeout)
			if pingErr == nil {
				failures = 0
				continue
			}
			if ctx.Err() != nil {
				_ = sess.Close()
				return ctx.Err()
			}
			if sess.IsClosed() {
				return errors.New("relay tunnel closed")
			}
			failures++
			if failures >= c.cfg.MaxPingFailures {
				_ = sess.Close()
				return fmt.Errorf("dead-peer watchdog closed zombie tunnel after %d ping failures: %w", failures, pingErr)
			}
		}
	}
}

func pingSessionWithTimeout(ctx context.Context, sess *yamux.Session, timeout time.Duration) error {
	done := make(chan error, 1)
	go func() {
		_, err := sess.Ping()
		done <- err
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case err := <-done:
		return err
	case <-timer.C:
		return fmt.Errorf("yamux ping timed out after %v", timeout)
	case <-sess.CloseChan():
		return errors.New("yamux session closed")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *TunnelClient) dialDataPlane(ctx context.Context, connCfg protocol.RelayConnectionConfig) (*yamux.Session, string, string, error) {
	dialAddr := normalizeTunnelAddr(connCfg.TunnelAddr)
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var (
		rawConn net.Conn
		err     error
	)
	if c.cfg.DialContext != nil {
		rawConn, err = c.cfg.DialContext(dialCtx, "tcp", dialAddr)
	} else {
		dialer := &net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		rawConn, err = dialer.DialContext(dialCtx, "tcp", dialAddr)
	}
	if err != nil {
		return nil, "", "", fmt.Errorf("dial relay data plane %s: %w", dialAddr, err)
	}

	if tcp, ok := rawConn.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true)
	}

	host, _, splitErr := net.SplitHostPort(dialAddr)
	if splitErr != nil {
		host = dialAddr
	}
	tlsCfg := rmcrypto.ClientTLSConfig(host, connCfg.InsecureSkipVerify, connCfg.PinnedSHA256)
	tlsConn := tls.Client(rawConn, tlsCfg)

	if err := tlsConn.HandshakeContext(dialCtx); err != nil {
		_ = rawConn.Close()
		return nil, "", "", fmt.Errorf("relay tls handshake: %w", err)
	}

	_ = tlsConn.SetDeadline(time.Now().Add(10 * time.Second))

	// Protocol v2 HMAC-SHA256 anti-replay authentication (raw token NEVER goes over the wire).
	nonce := rmcrypto.GenerateRandomToken(16)
	ts := time.Now().Unix()
	proof := rmcrypto.ComputeHandshakeProof(connCfg.Token, protocol.RoleClient, c.cfg.ClientID, ts, nonce)

	req := protocol.HandshakeReq{
		Magic:     protocol.MagicString,
		Version:   protocol.ProtocolVersion,
		Role:      protocol.RoleClient,
		Timestamp: ts,
		Nonce:     nonce,
		AuthProof: proof,
		ClientID:  c.cfg.ClientID,
		Hostname:  c.hostname,
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
	if err := protocol.WriteJSONFrame(tlsConn, req); err != nil {
		_ = tlsConn.Close()
		return nil, "", "", fmt.Errorf("write client handshake: %w", err)
	}

	var resp protocol.HandshakeResp
	if err := protocol.ReadJSONFrame(tlsConn, &resp); err != nil {
		_ = tlsConn.Close()
		return nil, "", "", fmt.Errorf("read handshake response: %w", err)
	}
	if !resp.OK {
		_ = tlsConn.Close()
		return nil, "", "", fmt.Errorf("relay rejected handshake: %s", resp.Error)
	}
	_ = tlsConn.SetDeadline(time.Time{})

	certFP := rmcrypto.NormalizeFingerprint(resp.CertFingerprint)
	if certFP == "" {
		if cs := tlsConn.ConnectionState(); len(cs.PeerCertificates) > 0 {
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			certFP = hex.EncodeToString(sum[:])
		}
	}

	ymCfg := yamux.DefaultConfig()
	ymCfg.EnableKeepAlive = true
	ymCfg.KeepAliveInterval = 15 * time.Second
	ymCfg.ConnectionWriteTimeout = 15 * time.Second
	ymCfg.MaxStreamWindowSize = 512 * 1024
	ymCfg.LogOutput = io.Discard

	session, err := yamux.Client(tlsConn, ymCfg)
	if err != nil {
		_ = tlsConn.Close()
		return nil, "", "", fmt.Errorf("init yamux client: %w", err)
	}
	return session, resp.RelayID, certFP, nil
}

func (c *TunnelClient) controlPlaneLoop(ctx context.Context, wsURL string, connCfg protocol.RelayConnectionConfig, driveState bool) {
	defer c.wg.Done()

	backoff := c.cfg.InitialBackoff
	for {
		if ctx.Err() != nil {
			return
		}

		ws, err := c.dialControlWS(ctx, wsURL, connCfg)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if driveState {
				var snap TunnelStatus
				shouldNotify := false
				c.mu.Lock()
				errMsg := err.Error()
				if c.state != protocol.ConnStateReconnecting || c.lastError != errMsg || c.connected {
					c.connected = false
					c.state = protocol.ConnStateReconnecting
					c.lastError = errMsg
					snap = c.statusLocked()
					shouldNotify = true
				}
				c.mu.Unlock()
				if shouldNotify {
					c.notifyStatus(snap)
				}
			}
			c.sleepWithBackoff(ctx, backoff)
			backoff = nextBackoff(backoff, c.cfg.MaxBackoff)
			continue
		}

		backoff = c.cfg.InitialBackoff

		c.wsMu.Lock()
		c.wsConn = ws
		c.wsMu.Unlock()

		if driveState {
			c.mu.Lock()
			c.connected = true
			c.state = protocol.ConnStateConnected
			c.lastError = ""
			snap := c.statusLocked()
			c.mu.Unlock()
			c.notifyStatus(snap)
		}

		c.readControlLoop(ctx, ws)

		c.wsMu.Lock()
		if c.wsConn == ws {
			c.wsConn = nil
		}
		c.wsMu.Unlock()
		_ = ws.Close()

		if ctx.Err() != nil {
			return
		}

		if driveState {
			c.mu.Lock()
			c.connected = false
			c.state = protocol.ConnStateReconnecting
			c.lastError = "relay control channel closed"
			snap := c.statusLocked()
			c.mu.Unlock()
			if c.store != nil {
				c.store.MarkAllRelayNodesOffline()
			}
			c.notifyStatus(snap)
		}

		c.sleepWithBackoff(ctx, backoff)
		backoff = nextBackoff(backoff, c.cfg.MaxBackoff)
	}
}

func (c *TunnelClient) dialControlWS(ctx context.Context, wsURL string, connCfg protocol.RelayConnectionConfig) (*websocket.Conn, error) {
	parsed, err := url.Parse(wsURL)
	if err != nil {
		return nil, err
	}
	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
		TLSClientConfig:  rmcrypto.ClientTLSConfig(parsed.Hostname(), connCfg.InsecureSkipVerify, connCfg.PinnedSHA256),
		NetDialContext:   c.cfg.DialContext,
	}
	// Zero-secret-on-wire anti-replay HMAC-SHA256 authentication on control-plane WebSocket.
	headers := http.Header{}
	if connCfg.Token != "" {
		wsPath := parsed.Path
		if wsPath == "" {
			wsPath = "/ws/control"
		}
		rmcrypto.SignControlHTTPHeaders(connCfg.Token, http.MethodGet, wsPath, headers)
	}
	ws, _, err := dialer.DialContext(ctx, wsURL, headers)
	if err != nil {
		return nil, err
	}
	return ws, nil
}

func (c *TunnelClient) readControlLoop(ctx context.Context, ws *websocket.Conn) {
	stopCancel := context.AfterFunc(ctx, func() {
		_ = ws.Close()
	})
	defer stopCancel()

	ws.SetReadLimit(wsReadLimitBytes)
	_ = ws.SetReadDeadline(time.Now().Add(wsPongTimeout))
	ws.SetPongHandler(func(string) error {
		_ = ws.SetReadDeadline(time.Now().Add(wsPongTimeout))
		return nil
	})

	// Lightweight keepalive ping ticker.
	pingDone := make(chan struct{})
	var pingWG sync.WaitGroup
	pingWG.Add(1)
	defer func() {
		close(pingDone)
		pingWG.Wait()
	}()
	go func() {
		defer pingWG.Done()
		ticker := time.NewTicker(wsPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-pingDone:
				return
			case <-ticker.C:
				c.wsWriteMu.Lock()
				_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
				err := ws.WriteControl(websocket.PingMessage, []byte("rmsh"), time.Now().Add(5*time.Second))
				_ = ws.SetWriteDeadline(time.Time{})
				c.wsWriteMu.Unlock()
				if err != nil {
					_ = ws.Close()
					return
				}
			}
		}
	}()

	for {
		var msg protocol.ControlMessage
		if err := ws.ReadJSON(&msg); err != nil {
			return
		}
		_ = ws.SetReadDeadline(time.Now().Add(wsPongTimeout))
		c.handleControlMessage(ws, &msg)
	}
}

func (c *TunnelClient) handleControlMessage(ws *websocket.Conn, msg *protocol.ControlMessage) {
	switch msg.Type {
	case protocol.CtrlMsgSnapshot:
		var updated []protocol.NodeInfo
		if c.store != nil {
			updated = c.store.ReplaceRelaySnapshot(msg.Nodes)
		} else {
			updated = msg.Nodes
		}
		if c.callbacks.OnSnapshot != nil {
			c.callbacks.OnSnapshot(updated)
		}
		if msg.Catalog != nil && c.callbacks.OnCatalogSync != nil {
			c.callbacks.OnCatalogSync(*msg.Catalog)
		}

	case protocol.CtrlMsgCatalogSync:
		if msg.Catalog != nil && c.callbacks.OnCatalogSync != nil {
			c.callbacks.OnCatalogSync(*msg.Catalog)
		}

	case protocol.CtrlMsgNodeUpsert:
		if msg.Node == nil {
			return
		}
		n := *msg.Node
		if c.store != nil {
			n = c.store.UpsertNode(n)
		}
		if c.callbacks.OnNodeUpsert != nil {
			c.callbacks.OnNodeUpsert(n)
		}

	case protocol.CtrlMsgNodeRemove:
		nodeID := msg.NodeID
		if nodeID == "" && msg.Node != nil {
			nodeID = msg.Node.ID
		}
		if nodeID == "" {
			return
		}
		if c.store != nil {
			c.store.RemoveNode(nodeID)
		}
		if c.callbacks.OnNodeRemove != nil {
			c.callbacks.OnNodeRemove(nodeID)
		}

	case protocol.CtrlMsgMetricsBatch:
		if len(msg.Metrics) == 0 {
			return
		}
		if c.store != nil {
			c.store.ApplyMetricsBatch(msg.Metrics)
		}
		if c.callbacks.OnMetricsBatch != nil {
			c.callbacks.OnMetricsBatch(msg.Metrics)
		}

	case protocol.CtrlMsgPing:
		pong := protocol.ControlMessage{
			Type:      protocol.CtrlMsgPong,
			Timestamp: time.Now().UnixMilli(),
		}
		c.wsWriteMu.Lock()
		_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = ws.WriteJSON(pong)
		_ = ws.SetWriteDeadline(time.Time{})
		c.wsWriteMu.Unlock()
	}
}

func (c *TunnelClient) sleepWithBackoff(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	// Add up to 20% random jitter to prevent thundering-herd reconnects.
	jitter := time.Duration(rand.Int64N(int64(d/5) + 1))
	timer := time.NewTimer(d + jitter)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func nextBackoff(current, max time.Duration) time.Duration {
	next := current * 2
	if next > max {
		return max
	}
	return next
}

func normalizeTunnelAddr(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Host != "" {
			return u.Host
		}
	}
	return s
}

// buildControlWSURL converts a relay control address into a clean WebSocket URL.
// Bare host:port addresses default to TLS 1.3 encrypted wss://<host:port>/ws/control.
// Authentication tokens are NEVER embedded into the URL query string.
func buildControlWSURL(rawAddr string) (string, error) {
	rawAddr = strings.TrimSpace(rawAddr)
	if rawAddr == "" {
		return "", errors.New("empty control address")
	}
	if !strings.Contains(rawAddr, "://") {
		rawAddr = "wss://" + rawAddr
	}
	u, err := url.Parse(rawAddr)
	if err != nil {
		return "", fmt.Errorf("invalid control address %q: %w", rawAddr, err)
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	case "ws", "wss":
	default:
		return "", fmt.Errorf("unsupported control scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return "", fmt.Errorf("invalid control address %q: missing host", rawAddr)
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/ws/control"
	}
	if q := u.Query(); q.Has("token") {
		q.Del("token")
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}
