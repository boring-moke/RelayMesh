package agent

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	"github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/netguard"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

const (
	initialBackoff             = 300 * time.Millisecond
	maxBackoff                 = 15 * time.Second
	agentDialTimeout           = 10 * time.Second
	agentHandshakeLimit        = 15 * time.Second
	defaultWatchdogInterval    = 15 * time.Second
	defaultWatchdogTimeout     = 8 * time.Second
	defaultWatchdogMaxFailures = 2
	defaultIPRefreshInterval   = 10 * time.Minute
	metaUpdateStreamTimeout    = 5 * time.Second
)

// Config defines connection, identity, and egress security settings for an Exit Agent.
type Config struct {
	RelayAddr            string
	AuthToken            string
	NodeID               string
	NodeName             string
	Region               string
	Tags                 []string
	AllowPrivate         bool
	InsecureSkipVerify   bool
	PinnedSHA256         string
	MaxConcurrentStreams int
	BandwidthLimitKbps   int64
	ExitIPOverride       string
	DisableIPProbe       bool
	OSOverride           string
	ArchOverride         string
	HostnameOverride     string
	DeviceCode           string
	RemotePasscodePolicy string
	RemotePasscode       string
	AppPolicies          map[string]bool
	OnLog                func(LogEntry)
}

// Agent establishes an outbound TLS 1.3 reverse tunnel to a Relay Server and
// accepts multiplexed Yamux egress streams for remote DNS resolution and TCP forwarding.
type Agent struct {
	cfg      Config
	sysInfo  SystemInfo
	nodeName string
	ipProbe  *exitIPResolver
	limiter  *netguard.TokenBucket
	sem      chan struct{}

	// Unexported timing/dial seams initialized to production defaults (overridable in package tests).
	watchdogInterval    time.Duration
	watchdogTimeout     time.Duration
	watchdogMaxFailures int
	ipRefreshInterval   time.Duration
	dialFn              func(ctx context.Context, network, addr string) (net.Conn, error)

	nodeID    atomic.Value // stores string
	connected atomic.Bool
	telemetry *agentTelemetry

	policyMu    sync.RWMutex
	appCatalog  appcatalog.CatalogSnapshot
	appPolicies map[string]bool

	creds         *remoteCredentialManager
	sessions      *activeSessionRegistry
	remoteCtrlSem chan struct{}

	extMediaMu        sync.RWMutex
	extScreenProvider ExternalScreenProvider
	extInputHandler   ExternalInputHandler

	mu         sync.Mutex
	metaMu     sync.Mutex
	stopped    bool
	cancel     context.CancelFunc
	activeSess *yamux.Session

	streamWg sync.WaitGroup
}

// New constructs a new Exit Agent instance from cfg.
func New(cfg Config) *Agent {
	sysInfo := CollectSystemInfo()
	if strings.TrimSpace(cfg.OSOverride) != "" {
		sysInfo.OS = strings.ToLower(strings.TrimSpace(cfg.OSOverride))
	}
	if strings.TrimSpace(cfg.ArchOverride) != "" {
		sysInfo.Arch = strings.ToLower(strings.TrimSpace(cfg.ArchOverride))
	}
	if strings.TrimSpace(cfg.HostnameOverride) != "" {
		sysInfo.Hostname = strings.TrimSpace(cfg.HostnameOverride)
	}

	nodeID := strings.TrimSpace(cfg.NodeID)
	if nodeID == "" {
		nodeID = "node-" + uuid.NewString()[:8]
	}

	nodeName := strings.TrimSpace(cfg.NodeName)
	if nodeName == "" {
		nodeName = sysInfo.Hostname
	}

	if len(cfg.Tags) > 0 {
		tagsCopy := make([]string, len(cfg.Tags))
		copy(tagsCopy, cfg.Tags)
		cfg.Tags = tagsCopy
	}
	cfg.PinnedSHA256 = crypto.NormalizeFingerprint(cfg.PinnedSHA256)

	var sem chan struct{}
	if cfg.MaxConcurrentStreams > 0 {
		sem = make(chan struct{}, cfg.MaxConcurrentStreams)
	}

	policies := make(map[string]bool, len(cfg.AppPolicies))
	for k, v := range cfg.AppPolicies {
		policies[strings.ToLower(strings.TrimSpace(k))] = v
	}

	a := &Agent{
		cfg:                 cfg,
		sysInfo:             sysInfo,
		nodeName:            nodeName,
		ipProbe:             newExitIPResolver(cfg.ExitIPOverride, cfg.DisableIPProbe),
		limiter:             netguard.NewTokenBucket(cfg.BandwidthLimitKbps),
		sem:                 sem,
		telemetry:           newAgentTelemetry(cfg.OnLog),
		appCatalog:          appcatalog.DefaultSnapshot(),
		appPolicies:         policies,
		creds:               newRemoteCredentialManager(cfg.DeviceCode, cfg.RemotePasscodePolicy, cfg.RemotePasscode),
		sessions:            newActiveSessionRegistry(),
		remoteCtrlSem:       make(chan struct{}, 2),
		watchdogInterval:    defaultWatchdogInterval,
		watchdogTimeout:     defaultWatchdogTimeout,
		watchdogMaxFailures: defaultWatchdogMaxFailures,
		ipRefreshInterval:   defaultIPRefreshInterval,
	}
	a.nodeID.Store(nodeID)
	return a
}

// AppCatalogSnapshot returns a copy of the latest Relay-synced Application Service Catalog.
func (a *Agent) AppCatalogSnapshot() appcatalog.CatalogSnapshot {
	a.policyMu.RLock()
	defer a.policyMu.RUnlock()
	apps := make([]appcatalog.AppService, len(a.appCatalog.Apps))
	copy(apps, a.appCatalog.Apps)
	return appcatalog.CatalogSnapshot{
		Version:   a.appCatalog.Version,
		UpdatedAt: a.appCatalog.UpdatedAt,
		Apps:      apps,
	}
}

// SnapshotAppPolicies returns a copy of the Exit node's explicit per-application authorization overrides.
func (a *Agent) SnapshotAppPolicies() map[string]bool {
	a.policyMu.RLock()
	defer a.policyMu.RUnlock()
	out := make(map[string]bool, len(a.appPolicies))
	for k, v := range a.appPolicies {
		out[k] = v
	}
	return out
}

// AllowedAppIDs returns the sorted list of app IDs currently permitted by this Exit node.
func (a *Agent) AllowedAppIDs() []string {
	a.policyMu.RLock()
	defer a.policyMu.RUnlock()
	return appcatalog.AllowedAppIDs(a.appCatalog.Apps, a.appPolicies)
}

func (a *Agent) setAppCatalog(snap appcatalog.CatalogSnapshot) {
	if len(snap.Apps) == 0 {
		return
	}
	apps := make([]appcatalog.AppService, len(snap.Apps))
	copy(apps, snap.Apps)
	a.policyMu.Lock()
	a.appCatalog = appcatalog.CatalogSnapshot{
		Version:   snap.Version,
		UpdatedAt: snap.UpdatedAt,
		Apps:      apps,
	}
	a.policyMu.Unlock()
}

// UpdateAppPolicies hot-reloads the Exit node's per-app consent policies without dropping the tunnel,
// and pushes the updated AllowedApps + AppPolicies to the Relay Server immediately.
func (a *Agent) UpdateAppPolicies(next map[string]bool) {
	clean := make(map[string]bool, len(next))
	for k, v := range next {
		id := strings.ToLower(strings.TrimSpace(k))
		if id != "" {
			clean[id] = v
		}
	}

	a.policyMu.Lock()
	changed := len(clean) != len(a.appPolicies)
	if !changed {
		for k, v := range clean {
			if prev, ok := a.appPolicies[k]; !ok || prev != v {
				changed = true
				break
			}
		}
	}
	if !changed {
		a.policyMu.Unlock()
		return
	}
	a.appPolicies = clean
	allowed := appcatalog.AllowedAppIDs(a.appCatalog.Apps, a.appPolicies)

	// Immediately determine which apps are now denied so any active remote sessions are securely severed!
	var revokedIDs []string
	for _, app := range a.appCatalog.Apps {
		if !appcatalog.IsAppAllowed(app, a.appPolicies) {
			revokedIDs = append(revokedIDs, app.ID)
		}
	}
	for id, v := range a.appPolicies {
		if !v {
			revokedIDs = append(revokedIDs, id)
		}
	}
	a.policyMu.Unlock()

	revokedTotal := 0
	for _, id := range revokedIDs {
		revokedTotal += a.sessions.RevokeApp(id, "节点端已关闭该应用远程接入授权，链路已安全切断")
	}
	if revokedTotal > 0 {
		a.telemetry.addLog("warn", fmt.Sprintf("权限已回收：安全切断 %d 路正在进行的远程会话", revokedTotal))
		if a.creds.ShouldRotateAfterSession() {
			a.creds.RotatePasscode()
			a.telemetry.addLog("info", "按强制刷新策略，远程连接密钥已自动更新")
		}
	}

	a.telemetry.addLog("info", fmt.Sprintf("应用连接授权策略已热更新，当前允许接入 %d 项应用: %v", len(allowed), allowed))
	a.pushLiveMetaAsync()
}

func (a *Agent) pushLiveMetaAsync() {
	go func() {
		a.metaMu.Lock()
		defer a.metaMu.Unlock()

		a.mu.Lock()
		sess := a.activeSess
		a.mu.Unlock()
		if sess == nil || sess.IsClosed() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), metaUpdateStreamTimeout)
		defer cancel()
		_ = a.sendMetaUpdate(ctx, sess, protocol.AgentMetaUpdate{
			DeviceCode:  a.creds.DeviceCode(),
			AllowedApps: a.AllowedAppIDs(),
			AppPolicies: a.SnapshotAppPolicies(),
		})
	}()
}

// DeviceCode returns the Node's exclusive permanent (manually rotatable) 9-digit Device Code.
func (a *Agent) DeviceCode() string {
	return a.creds.DeviceCode()
}

// RemoteCredentials returns the live Device Code and rotating ephemeral passcode snapshot.
func (a *Agent) RemoteCredentials() RemoteCredentialsSnapshot {
	snap, rotated := a.creds.Snapshot()
	if rotated {
		a.telemetry.addLog("info", "动态连接密钥已到达刷新周期，已自动生成新密钥")
	}
	return snap
}

// UpdateDeviceCode sets or regenerates the Node's exclusive Device Code and pushes it live to Relay.
func (a *Agent) UpdateDeviceCode(newCode string) string {
	code := a.creds.SetDeviceCode(newCode)
	a.telemetry.addLog("info", fmt.Sprintf("专属设备码已手动更新为 %s", appcatalog.FormatDeviceCode(code)))
	a.pushLiveMetaAsync()
	return code
}

// RotateRemotePasscode manually forces an immediate random passcode rotation.
func (a *Agent) RotateRemotePasscode(reason string) RemoteCredentialsSnapshot {
	snap := a.creds.RotatePasscode()
	if reason == "" {
		reason = "手动刷新"
	}
	a.telemetry.addLog("info", fmt.Sprintf("远程连接密钥已刷新（%s）", reason))
	return snap
}

// UpdatePasscodePolicy updates the mandatory auto-rotation interval for ephemeral passcodes.
func (a *Agent) UpdatePasscodePolicy(policy string) RemoteCredentialsSnapshot {
	snap := a.creds.SetPolicy(policy)
	a.telemetry.addLog("info", fmt.Sprintf("远程密钥强制刷新策略已更新为: %s", snap.Policy))
	return snap
}

// DisconnectAllRemoteSessions immediately severs all active remote desktop & shell sessions safely.
func (a *Agent) DisconnectAllRemoteSessions(reason string) int {
	if reason == "" {
		reason = "节点端已手动切断所有远程控制会话"
	}
	n := a.sessions.RevokeAllRemote(reason)
	if n > 0 {
		a.telemetry.addLog("warn", fmt.Sprintf("已安全切断 %d 路活跃远程控制会话（%s）", n, reason))
		if a.creds.ShouldRotateAfterSession() {
			a.creds.RotatePasscode()
			a.telemetry.addLog("info", "远程会话结束后已按策略自动刷新连接密钥")
		}
	}
	return n
}

func (a *Agent) isProxyAccessAllowed() bool {
	a.policyMu.RLock()
	defer a.policyMu.RUnlock()
	for _, app := range a.appCatalog.Apps {
		if app.ID == appcatalog.AppExitProxy {
			return appcatalog.IsAppAllowed(app, a.appPolicies)
		}
	}
	if v, exists := a.appPolicies[appcatalog.AppExitProxy]; exists {
		return v
	}
	return true
}

// NodeID returns the agent's current node identifier (updated if Relay assigns one).
func (a *Agent) NodeID() string {
	v, _ := a.nodeID.Load().(string)
	return v
}

// IsConnected reports whether the agent currently holds an active authenticated Yamux session.
func (a *Agent) IsConnected() bool {
	return a.connected.Load()
}

// Stop signals the agent to close its active tunnel and terminate Run().
func (a *Agent) Stop() {
	a.mu.Lock()
	a.stopped = true
	cancel := a.cancel
	sess := a.activeSess
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if sess != nil {
		_ = sess.Close()
	}
}

// Run connects to the Relay Server and serves incoming streams, automatically reconnecting
// with jittered exponential backoff (300ms -> 15s) until ctx is cancelled or Stop() is called.
func (a *Agent) Run(ctx context.Context) error {
	if strings.TrimSpace(a.cfg.RelayAddr) == "" {
		return errors.New("agent relay address is required")
	}

	runCtx, cancel := context.WithCancel(ctx)
	a.mu.Lock()
	if a.stopped {
		a.mu.Unlock()
		cancel()
		return nil
	}
	a.cancel = cancel
	a.mu.Unlock()

	defer func() {
		cancel()
		a.connected.Store(false)
		a.telemetry.connectedAt.Store(0)
		a.telemetry.setState(StateStopped, "")
		a.telemetry.addLog("info", "RelayMesh Node 节点已停止")
		a.streamWg.Wait()
	}()

	a.ipProbe.StartAsyncProbe(runCtx)
	a.telemetry.setState(StateConnecting, "")
	a.telemetry.addLog("info", fmt.Sprintf("正在连接中继 %s (TLS 模式: %s)", a.cfg.RelayAddr, a.cfg.TLSMode()))

	backoff := initialBackoff
	firstAttempt := true
	for {
		if runCtx.Err() != nil {
			return a.exitErr(ctx)
		}
		if !firstAttempt {
			a.telemetry.reconnects.Add(1)
			a.telemetry.setState(StateReconnecting, "")
		}
		firstAttempt = false

		established, connErr := a.connectAndServe(runCtx)
		if runCtx.Err() != nil {
			return a.exitErr(ctx)
		}

		if established {
			backoff = initialBackoff
		}

		wait := jitteredBackoff(backoff)
		errText := ""
		if connErr != nil {
			errText = connErr.Error()
		}
		a.telemetry.setState(StateReconnecting, errText)
		if errText != "" {
			a.telemetry.addLog("warn", fmt.Sprintf("连接中断: %s；将在 %v 后自动重连", errText, wait.Round(100*time.Millisecond)))
		}
		timer := time.NewTimer(wait)
		select {
		case <-runCtx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return a.exitErr(ctx)
		case <-timer.C:
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (a *Agent) exitErr(parentCtx context.Context) error {
	a.mu.Lock()
	stopped := a.stopped
	a.mu.Unlock()
	if stopped {
		return nil
	}
	return parentCtx.Err()
}

func (a *Agent) dialRelayTCP(ctx context.Context) (net.Conn, error) {
	if a.dialFn != nil {
		return a.dialFn(ctx, "tcp", a.cfg.RelayAddr)
	}
	dialer := &net.Dialer{
		Timeout:   agentDialTimeout,
		KeepAlive: 30 * time.Second,
	}
	return dialer.DialContext(ctx, "tcp", a.cfg.RelayAddr)
}

func (a *Agent) connectAndServe(ctx context.Context) (bool, error) {
	serverName := a.cfg.RelayAddr
	if host, _, err := net.SplitHostPort(a.cfg.RelayAddr); err == nil {
		serverName = host
	}
	// Strict TLS 1.3 by default: if PinnedSHA256 == "" and !InsecureSkipVerify,
	// ClientTLSConfig enforces standard OS root CA verification.
	tlsCfg := crypto.ClientTLSConfig(serverName, a.cfg.InsecureSkipVerify, a.cfg.PinnedSHA256)

	rawConn, err := a.dialRelayTCP(ctx)
	if err != nil {
		return false, fmt.Errorf("dial relay %s: %w", a.cfg.RelayAddr, err)
	}
	if tcpConn, ok := rawConn.(*net.TCPConn); ok {
		_ = tcpConn.SetNoDelay(true)
	}

	tlsConn := tls.Client(rawConn, tlsCfg)
	hsCtx, hsCancel := context.WithTimeout(ctx, agentHandshakeLimit)
	err = tlsConn.HandshakeContext(hsCtx)
	hsCancel()
	if err != nil {
		_ = tlsConn.Close()
		return false, fmt.Errorf("tls handshake: %w", err)
	}

	_ = tlsConn.SetDeadline(time.Now().Add(agentHandshakeLimit))

	// Protocol v2 HMAC-SHA256 anti-replay handshake: raw AuthToken is NEVER sent on the wire.
	nodeID := a.NodeID()
	ts := time.Now().Unix()
	nonce := crypto.GenerateRandomToken(16)
	proof := crypto.ComputeHandshakeProof(a.cfg.AuthToken, protocol.RoleAgent, nodeID, ts, nonce)
	initialExitIP := a.ipProbe.Current()

	req := protocol.HandshakeReq{
		Magic:        protocol.MagicString,
		Version:      protocol.ProtocolVersion,
		Role:         protocol.RoleAgent,
		Timestamp:    ts,
		Nonce:        nonce,
		AuthProof:    proof,
		NodeID:       nodeID,
		NodeName:     a.nodeName,
		Region:       a.cfg.Region,
		Tags:         a.cfg.Tags,
		OS:           a.sysInfo.OS,
		Arch:         a.sysInfo.Arch,
		AgentVersion: buildinfo.Version,
		Hostname:     a.sysInfo.Hostname,
		ExitIP:       initialExitIP,
		DeviceCode:   a.creds.DeviceCode(),
		AllowedApps:  a.AllowedAppIDs(),
		AppPolicies:  a.SnapshotAppPolicies(),
	}
	if err := protocol.WriteJSONFrame(tlsConn, &req); err != nil {
		_ = tlsConn.Close()
		return false, fmt.Errorf("write handshake: %w", err)
	}

	var resp protocol.HandshakeResp
	if err := protocol.ReadJSONFrame(tlsConn, &resp); err != nil {
		_ = tlsConn.Close()
		return false, fmt.Errorf("read handshake resp: %w", err)
	}
	if !resp.OK {
		_ = tlsConn.Close()
		return false, fmt.Errorf("relay rejected handshake: %s", resp.Error)
	}
	if resp.AssignedID != "" {
		a.nodeID.Store(resp.AssignedID)
	}
	if resp.AppCatalog != nil && len(resp.AppCatalog.Apps) > 0 {
		a.setAppCatalog(*resp.AppCatalog)
		a.telemetry.addLog("info", fmt.Sprintf("已同步服务端应用服务列表（版本 v%d，共 %d 项应用）", resp.AppCatalog.Version, len(resp.AppCatalog.Apps)))
	}
	a.telemetry.setRelayMeta(resp.RelayID, resp.CertFingerprint)

	_ = tlsConn.SetDeadline(time.Time{})

	// Agent runs yamux.Server over the outbound TLS connection so Relay (yamux.Client)
	// can open incoming logical streams across NAT/firewalls.
	sess, err := yamux.Server(tlsConn, agentYamuxConfig())
	if err != nil {
		_ = tlsConn.Close()
		return false, fmt.Errorf("init yamux server: %w", err)
	}

	a.mu.Lock()
	if a.stopped || ctx.Err() != nil {
		a.mu.Unlock()
		_ = sess.Close()
		return false, ctx.Err()
	}
	a.activeSess = sess
	a.mu.Unlock()
	a.connected.Store(true)
	a.telemetry.connectedAt.Store(time.Now().UnixMilli())
	a.telemetry.setState(StateConnected, "")
	a.telemetry.addLog("info", fmt.Sprintf("已接入中继 %s (%s) · 节点 ID: %s · 出口 IP: %s", a.cfg.RelayAddr, resp.RelayID, a.NodeID(), initialExitIP))

	sessDone := make(chan struct{})
	var sessWg sync.WaitGroup

	// Close session promptly when context cancels so AcceptStream unblocks immediately.
	sessWg.Add(1)
	go func() {
		defer sessWg.Done()
		select {
		case <-ctx.Done():
			_ = sess.Close()
		case <-sessDone:
		}
	}()

	// Fast Dead-Peer Watchdog: proactively detect half-open residential NAT sockets.
	sessWg.Add(1)
	go func() {
		defer sessWg.Done()
		a.runSessionWatchdog(ctx, sess, sessDone)
	}()

	// Live Exit IP Refresh: push in-band StreamKindMetaUpdate whenever public IP changes.
	sessWg.Add(1)
	go func() {
		defer sessWg.Done()
		a.runIPRefreshLoop(ctx, sess, sessDone, initialExitIP)
	}()

	defer func() {
		close(sessDone)
		_ = sess.Close()
		a.connected.Store(false)
		a.mu.Lock()
		if a.activeSess == sess {
			a.activeSess = nil
		}
		a.mu.Unlock()
		sessWg.Wait()
	}()

	for {
		stream, err := sess.AcceptStream()
		if err != nil {
			return true, err
		}
		a.streamWg.Add(1)
		go func(st *yamux.Stream) {
			defer a.streamWg.Done()
			a.handleStream(ctx, st)
		}(stream)
	}
}

func (a *Agent) runSessionWatchdog(ctx context.Context, sess *yamux.Session, sessDone <-chan struct{}) {
	interval := a.watchdogInterval
	if interval <= 0 {
		interval = defaultWatchdogInterval
	}
	timeout := a.watchdogTimeout
	if timeout <= 0 {
		timeout = defaultWatchdogTimeout
	}
	maxFailures := a.watchdogMaxFailures
	if maxFailures <= 0 {
		maxFailures = defaultWatchdogMaxFailures
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	consecutiveFailures := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-sessDone:
			return
		case <-sess.CloseChan():
			return
		case <-ticker.C:
			rtt, err := pingSessionWithTimeout(ctx, sess, sessDone, timeout)
			if err != nil {
				if ctx.Err() != nil || sess.IsClosed() {
					return
				}
				consecutiveFailures++
				a.telemetry.addLog("warn", fmt.Sprintf("心跳超时 (%d/%d): %v", consecutiveFailures, maxFailures, err))
				if consecutiveFailures >= maxFailures {
					_ = sess.Close()
					return
				}
				continue
			}
			a.telemetry.rttMs.Store(rtt.Milliseconds())
			consecutiveFailures = 0
		}
	}
}

func pingSessionWithTimeout(ctx context.Context, sess *yamux.Session, sessDone <-chan struct{}, timeout time.Duration) (time.Duration, error) {
	type pingRes struct {
		rtt time.Duration
		err error
	}
	resCh := make(chan pingRes, 1)
	go func() {
		rtt, err := sess.Ping()
		resCh <- pingRes{rtt: rtt, err: err}
	}()

	timer := time.NewTimer(timeout)
	defer func() {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
	}()

	select {
	case r := <-resCh:
		return r.rtt, r.err
	case <-timer.C:
		return 0, context.DeadlineExceeded
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-sessDone:
		return 0, io.EOF
	case <-sess.CloseChan():
		return 0, io.EOF
	}
}

func (a *Agent) runIPRefreshLoop(ctx context.Context, sess *yamux.Session, sessDone <-chan struct{}, lastReportedIP string) {
	if !a.ipProbe.Enabled() {
		return
	}

	refreshInterval := a.ipRefreshInterval
	if refreshInterval <= 0 {
		refreshInterval = defaultIPRefreshInterval
	}

	reportIfChanged := func(candidate string) {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" || candidate == lastReportedIP {
			return
		}
		if err := a.sendMetaUpdate(ctx, sess, protocol.AgentMetaUpdate{ExitIP: candidate}); err == nil {
			lastReportedIP = candidate
		}
	}

	// If initial async probe already discovered a different public IP during handshake, push immediately.
	reportIfChanged(a.ipProbe.Current())

	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-sessDone:
			return
		case <-sess.CloseChan():
			return
		case <-a.ipProbe.Changed():
			reportIfChanged(a.ipProbe.Current())
		case <-ticker.C:
			if newIP, _ := a.ipProbe.ProbeNow(ctx); newIP != "" {
				reportIfChanged(newIP)
			}
		}
	}
}

func (a *Agent) sendMetaUpdate(ctx context.Context, sess *yamux.Session, meta protocol.AgentMetaUpdate) error {
	if sess == nil || sess.IsClosed() {
		return io.EOF
	}
	stream, err := sess.OpenStream()
	if err != nil {
		return err
	}
	defer stream.Close()

	_ = stream.SetDeadline(time.Now().Add(metaUpdateStreamTimeout))
	stopCancel := context.AfterFunc(ctx, func() {
		_ = stream.SetDeadline(time.Now())
		_ = stream.Close()
	})
	defer stopCancel()

	if err := protocol.WriteStreamOpenReq(stream, &protocol.StreamOpenReq{
		Version:      protocol.WireVersion,
		Kind:         protocol.StreamKindMetaUpdate,
		TargetNodeID: a.NodeID(),
		TimeoutMs:    uint32(metaUpdateStreamTimeout.Milliseconds()),
	}); err != nil {
		return err
	}
	if err := protocol.WriteJSONFrame(stream, &meta); err != nil {
		return err
	}
	resp, err := protocol.ReadStreamOpenResp(stream)
	if err != nil {
		return err
	}
	if resp.Status != protocol.StatusOK {
		return fmt.Errorf("meta update rejected: %s (%s)", protocol.StatusText(resp.Status), resp.ErrMsg)
	}
	return nil
}

func agentYamuxConfig() *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.AcceptBacklog = 256
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = 20 * time.Second
	cfg.ConnectionWriteTimeout = 10 * time.Second
	cfg.MaxStreamWindowSize = 512 * 1024
	cfg.StreamOpenTimeout = 15 * time.Second
	cfg.StreamCloseTimeout = 30 * time.Second
	cfg.LogOutput = io.Discard
	return cfg
}

// jitteredBackoff applies ±20% jitter to avoid thundering-herd reconnect storms across 1,000+ agents.
func jitteredBackoff(base time.Duration) time.Duration {
	if base <= 0 {
		return initialBackoff
	}
	// factor in [0.8, 1.2)
	factor := 0.8 + rand.Float64()*0.4
	return time.Duration(float64(base) * factor)
}
