package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	"github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

const (
	numRegistryShards = 32
	wsSendBufferSize  = 2048
	wsWriteTimeout    = 10 * time.Second
	wsPongTimeout     = 60 * time.Second
	wsPingPeriod      = 25 * time.Second
	wsMaxReadBytes    = 256 * 1024
)

// ErrNodeNotFound is returned when an operation targets an offline or unknown node.
var ErrNodeNotFound = errors.New("node not found")

// ErrMaxNodesReached is returned when the relay hits its configured MaxNodes limit.
var ErrMaxNodesReached = errors.New("relay max node capacity reached")

// AgentRecord tracks a single connected remote exit agent and its lock-free telemetry.
type AgentRecord struct {
	ID           string
	Name         string
	Region       string
	Tags         []string
	OS           string
	Arch         string
	AgentVersion string
	Hostname     string
	RelayID      string
	RemoteAddr   string
	ConnectedAt  int64
	Session      *yamux.Session

	connID        uint64
	deviceCode    atomic.Value // stores string
	exitIP        atomic.Value // stores string
	country       atomic.Value // stores string
	city          atomic.Value // stores string
	isp           atomic.Value // stores string
	txBytes       atomic.Int64
	rxBytes       atomic.Int64
	activeStreams atomic.Int32
	totalStreams  atomic.Int64
	rttMs         atomic.Int64
	lastHeartbeat atomic.Int64
	rates         *RateCalculator

	policyMu    sync.RWMutex
	allowedApps []string
	appPolicies map[string]bool
}

// NewAgentRecord creates an initialized AgentRecord.
func NewAgentRecord(id string, req *protocol.HandshakeReq, relayID, remoteAddr, exitIP string, sess *yamux.Session) *AgentRecord {
	now := time.Now()
	nowMs := now.UnixMilli()

	name := strings.TrimSpace(req.NodeName)
	if name == "" {
		if req.Hostname != "" {
			name = req.Hostname
		} else {
			name = id
		}
	}

	var tags []string
	if len(req.Tags) > 0 {
		tags = make([]string, len(req.Tags))
		copy(tags, req.Tags)
	}

	region := strings.TrimSpace(req.Region)
	rec := &AgentRecord{
		ID:           id,
		Name:         name,
		Region:       region,
		Tags:         tags,
		OS:           req.OS,
		Arch:         req.Arch,
		AgentVersion: strings.TrimSpace(req.AgentVersion),
		Hostname:     req.Hostname,
		RelayID:      relayID,
		RemoteAddr:   remoteAddr,
		ConnectedAt:  nowMs,
		Session:      sess,
		rates:        NewRateCalculator(now),
	}
	rec.deviceCode.Store(appcatalog.NormalizeDeviceCode(req.DeviceCode))
	rec.exitIP.Store(exitIP)
	rec.country.Store(region)
	rec.city.Store("")
	rec.isp.Store("")
	rec.lastHeartbeat.Store(nowMs)
	if len(req.AllowedApps) > 0 {
		rec.allowedApps = append([]string(nil), req.AllowedApps...)
	}
	if len(req.AppPolicies) > 0 {
		rec.appPolicies = make(map[string]bool, len(req.AppPolicies))
		for k, v := range req.AppPolicies {
			rec.appPolicies[k] = v
		}
	}
	return rec
}

// DeviceCode returns the node's permanent exclusive 9-digit device code.
func (a *AgentRecord) DeviceCode() string {
	v, _ := a.deviceCode.Load().(string)
	return v
}

// SetDeviceCode atomically updates the node's exclusive device code.
func (a *AgentRecord) SetDeviceCode(code string) {
	norm := appcatalog.NormalizeDeviceCode(code)
	if norm != "" {
		a.deviceCode.Store(norm)
	}
}

// ExitIP returns the agent's current reported exit IP.
func (a *AgentRecord) ExitIP() string {
	v, _ := a.exitIP.Load().(string)
	return v
}

// SetExitIP atomically updates the agent's exit IP.
func (a *AgentRecord) SetExitIP(ip string) {
	ip = strings.TrimSpace(ip)
	if ip != "" {
		a.exitIP.Store(ip)
	}
}

func (a *AgentRecord) Country() string {
	v, _ := a.country.Load().(string)
	return v
}

func (a *AgentRecord) City() string {
	v, _ := a.city.Load().(string)
	return v
}

func (a *AgentRecord) ISP() string {
	v, _ := a.isp.Load().(string)
	return v
}

// ApplyMetaUpdate applies an in-band AgentMetaUpdate and reports whether any field changed.
func (a *AgentRecord) ApplyMetaUpdate(meta protocol.AgentMetaUpdate) bool {
	changed := false
	if dc := appcatalog.NormalizeDeviceCode(meta.DeviceCode); dc != "" && dc != a.DeviceCode() {
		a.SetDeviceCode(dc)
		changed = true
	}
	if ip := strings.TrimSpace(meta.ExitIP); ip != "" && ip != a.ExitIP() {
		a.SetExitIP(ip)
		changed = true
	}
	if country := strings.TrimSpace(meta.Country); country != "" && country != a.Country() {
		a.country.Store(country)
		changed = true
	}
	if city := strings.TrimSpace(meta.City); city != "" && city != a.City() {
		a.city.Store(city)
		changed = true
	}
	if isp := strings.TrimSpace(meta.ISP); isp != "" && isp != a.ISP() {
		a.isp.Store(isp)
		changed = true
	}
	if meta.AllowedApps != nil || meta.AppPolicies != nil {
		a.policyMu.Lock()
		if meta.AllowedApps != nil {
			a.allowedApps = append([]string(nil), meta.AllowedApps...)
			changed = true
		}
		if meta.AppPolicies != nil {
			cp := make(map[string]bool, len(meta.AppPolicies))
			for k, v := range meta.AppPolicies {
				cp[k] = v
			}
			a.appPolicies = cp
			changed = true
		}
		a.policyMu.Unlock()
	}
	return changed
}

// ToNodeInfo constructs a point-in-time protocol.NodeInfo snapshot.
func (a *AgentRecord) ToNodeInfo() protocol.NodeInfo {
	txBps, rxBps := a.rates.Current()
	var tags []string
	if len(a.Tags) > 0 {
		tags = make([]string, len(a.Tags))
		copy(tags, a.Tags)
	}
	a.policyMu.RLock()
	var allowedApps []string
	if len(a.allowedApps) > 0 {
		allowedApps = append([]string(nil), a.allowedApps...)
	}
	var appPolicies map[string]bool
	if len(a.appPolicies) > 0 {
		appPolicies = make(map[string]bool, len(a.appPolicies))
		for k, v := range a.appPolicies {
			appPolicies[k] = v
		}
	}
	a.policyMu.RUnlock()
	return protocol.NodeInfo{
		ID:            a.ID,
		Name:          a.Name,
		DeviceCode:    a.DeviceCode(),
		Group:         a.Region,
		Tags:          tags,
		Status:        protocol.NodeStatusOnline,
		ExitIP:        a.ExitIP(),
		Country:       a.Country(),
		City:          a.City(),
		ISP:           a.ISP(),
		OS:            a.OS,
		Arch:          a.Arch,
		AgentVersion:  a.AgentVersion,
		Hostname:      a.Hostname,
		RelayID:       a.RelayID,
		RTTMs:         a.rttMs.Load(),
		TxBytes:       a.txBytes.Load(),
		RxBytes:       a.rxBytes.Load(),
		TxBps:         txBps,
		RxBps:         rxBps,
		ActiveStreams: a.activeStreams.Load(),
		TotalStreams:  a.totalStreams.Load(),
		ConnectedAt:   a.ConnectedAt,
		LastHeartbeat: a.lastHeartbeat.Load(),
		AllowedApps:   allowedApps,
		AppPolicies:   appPolicies,
	}
}

// SampleMetricsDelta advances the rate calculator and returns a compact NodeMetricsDelta.
func (a *AgentRecord) SampleMetricsDelta(now time.Time) protocol.NodeMetricsDelta {
	tx := a.txBytes.Load()
	rx := a.rxBytes.Load()
	txBps, rxBps := a.rates.Sample(now, tx, rx)
	return protocol.NodeMetricsDelta{
		ID:            a.ID,
		Status:        protocol.NodeStatusOnline,
		ExitIP:        a.ExitIP(),
		RTTMs:         a.rttMs.Load(),
		TxBytes:       tx,
		RxBytes:       rx,
		TxBps:         txBps,
		RxBps:         rxBps,
		ActiveStreams: a.activeStreams.Load(),
		TotalStreams:  a.totalStreams.Load(),
		LastHeartbeat: a.lastHeartbeat.Load(),
	}
}

type agentShard struct {
	mu    sync.RWMutex
	nodes map[string]*AgentRecord
}

type wsSubscriber struct {
	conn         *websocket.Conn
	out          chan []byte
	resyncNotify chan struct{}
	needsResync  atomic.Bool
	done         chan struct{}
	closeOnce    sync.Once
}

func newWSSubscriber(conn *websocket.Conn) *wsSubscriber {
	return &wsSubscriber{
		conn:         conn,
		out:          make(chan []byte, wsSendBufferSize),
		resyncNotify: make(chan struct{}, 1),
		done:         make(chan struct{}),
	}
}

func (s *wsSubscriber) send(payload []byte) bool {
	select {
	case <-s.done:
		return false
	default:
	}
	select {
	case s.out <- payload:
		return true
	case <-s.done:
		return false
	default:
		// Buffer overflow under thundering-herd burst: schedule automatic full snapshot resync.
		s.needsResync.Store(true)
		select {
		case s.resyncNotify <- struct{}{}:
		default:
		}
		return false
	}
}

func (s *wsSubscriber) close() {
	s.closeOnce.Do(func() {
		close(s.done)
		_ = s.conn.Close()
	})
}

// Controller manages the sharded remote-agent registry, control-plane WebSocket fan-out,
// periodic metrics batching, and HTTP health/inspection endpoints.
type Controller struct {
	shards      [numRegistryShards]agentShard
	onlineCount atomic.Int64
	nextConnID  atomic.Uint64

	relayID     string
	authToken   string
	maxNodes    int
	dataDir     string
	startedAt   time.Time
	authGuard   *AuthGuard
	replayGuard *crypto.ReplayGuard

	catalogMu          sync.RWMutex
	catalog            appcatalog.CatalogSnapshot
	onCatalogUpdatedFn func(appcatalog.CatalogSnapshot)

	tunnelAddrFn      func() string
	controlAddrFn     func() string
	certFingerprintFn func() string
	probeNodeFn       func(ctx context.Context, nodeID string) (int64, error)

	subMu     sync.RWMutex
	subs      map[*wsSubscriber]struct{}
	subClosed bool
	subWg     sync.WaitGroup

	upgrader websocket.Upgrader
}

// ControllerOptions configures a Controller instance.
type ControllerOptions struct {
	RelayID            string
	AuthToken          string
	MaxNodes           int
	DataDir            string
	AuthGuard          *AuthGuard
	ReplayGuard        *crypto.ReplayGuard
	TunnelAddrFn       func() string
	ControlAddrFn      func() string
	CertFingerprintFn  func() string
	ProbeNodeFn        func(ctx context.Context, nodeID string) (int64, error)
	OnCatalogUpdatedFn func(appcatalog.CatalogSnapshot)
}

// NewController constructs a sharded Controller ready for 1,000+ concurrent agents.
func NewController(opts ControllerOptions) *Controller {
	initialCatalog := appcatalog.DefaultSnapshot()
	if strings.TrimSpace(opts.DataDir) != "" {
		if loaded, err := appcatalog.LoadSnapshot(filepath.Join(opts.DataDir, "app-catalog.json")); err == nil && len(loaded.Apps) > 0 {
			initialCatalog = loaded
		}
	}
	c := &Controller{
		relayID:            opts.RelayID,
		authToken:          opts.AuthToken,
		maxNodes:           opts.MaxNodes,
		dataDir:            strings.TrimSpace(opts.DataDir),
		startedAt:          time.Now(),
		authGuard:          opts.AuthGuard,
		replayGuard:        opts.ReplayGuard,
		catalog:            initialCatalog,
		onCatalogUpdatedFn: opts.OnCatalogUpdatedFn,
		tunnelAddrFn:       opts.TunnelAddrFn,
		controlAddrFn:      opts.ControlAddrFn,
		certFingerprintFn:  opts.CertFingerprintFn,
		probeNodeFn:        opts.ProbeNodeFn,
		subs:               make(map[*wsSubscriber]struct{}),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 16384,
			CheckOrigin: func(r *http.Request) bool {
				origin := strings.TrimSpace(r.Header.Get("Origin"))
				// Native desktop/mobile/CLI clients do not send browser Origin headers.
				if origin == "" {
					return true
				}
				u, err := url.Parse(origin)
				if err != nil {
					return false
				}
				return strings.EqualFold(u.Host, r.Host)
			},
		},
	}
	for i := range c.shards {
		c.shards[i].nodes = make(map[string]*AgentRecord)
	}
	return c
}

func shardIndex(nodeID string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(nodeID))
	return h.Sum32() & (numRegistryShards - 1)
}

func (c *Controller) shardFor(nodeID string) *agentShard {
	return &c.shards[shardIndex(nodeID)]
}

// CanAccept checks whether nodeID can be registered under MaxNodes capacity.
func (c *Controller) CanAccept(nodeID string) bool {
	if c.maxNodes <= 0 {
		return true
	}
	sh := c.shardFor(nodeID)
	sh.mu.RLock()
	_, exists := sh.nodes[nodeID]
	sh.mu.RUnlock()
	if exists {
		return true
	}
	return c.onlineCount.Load() < int64(c.maxNodes)
}

func (c *Controller) tryReserveNodeSlot() bool {
	if c.maxNodes <= 0 {
		c.onlineCount.Add(1)
		return true
	}
	for {
		cur := c.onlineCount.Load()
		if cur >= int64(c.maxNodes) {
			return false
		}
		if c.onlineCount.CompareAndSwap(cur, cur+1) {
			return true
		}
	}
}

// Register adds or replaces an agent record in the sharded registry and notifies subscribers.
// If an older session with the same NodeID existed, it is returned for closure outside the lock.
func (c *Controller) Register(rec *AgentRecord) (*yamux.Session, error) {
	rec.connID = c.nextConnID.Add(1)
	sh := c.shardFor(rec.ID)

	sh.mu.Lock()
	existing, exists := sh.nodes[rec.ID]
	if !exists {
		if !c.tryReserveNodeSlot() {
			sh.mu.Unlock()
			return nil, ErrMaxNodesReached
		}
	}
	sh.nodes[rec.ID] = rec
	sh.mu.Unlock()

	var replaced *yamux.Session
	if exists && existing != nil && existing.Session != rec.Session {
		replaced = existing.Session
	}

	c.NotifyNodeUpsert(rec)
	return replaced, nil
}

// NotifyNodeUpsert broadcasts a CtrlMsgNodeUpsert frame for an agent record to all WS subscribers.
func (c *Controller) NotifyNodeUpsert(rec *AgentRecord) {
	if rec == nil {
		return
	}
	info := rec.ToNodeInfo()
	c.broadcastControlMessage(&protocol.ControlMessage{
		Type:      protocol.CtrlMsgNodeUpsert,
		Timestamp: time.Now().UnixMilli(),
		Node:      &info,
	})
}

// Unregister removes nodeID only if the stored record matches connID.
// Returns true if the node was removed and subscribers were notified.
func (c *Controller) Unregister(nodeID string, connID uint64) bool {
	sh := c.shardFor(nodeID)
	sh.mu.Lock()
	existing, exists := sh.nodes[nodeID]
	if !exists || (connID != 0 && existing.connID != connID) {
		sh.mu.Unlock()
		return false
	}
	delete(sh.nodes, nodeID)
	c.onlineCount.Add(-1)
	sh.mu.Unlock()

	c.broadcastControlMessage(&protocol.ControlMessage{
		Type:      protocol.CtrlMsgNodeRemove,
		Timestamp: time.Now().UnixMilli(),
		NodeID:    nodeID,
	})
	return true
}

// Get retrieves an online AgentRecord by NodeID.
func (c *Controller) Get(nodeID string) (*AgentRecord, bool) {
	sh := c.shardFor(nodeID)
	sh.mu.RLock()
	rec, ok := sh.nodes[nodeID]
	sh.mu.RUnlock()
	return rec, ok
}

// OnlineCount returns the current number of registered online agents.
func (c *Controller) OnlineCount() int {
	n := c.onlineCount.Load()
	if n < 0 {
		return 0
	}
	return int(n)
}

// DisconnectNode forcibly disconnects a registered agent and emits CtrlMsgNodeRemove.
func (c *Controller) DisconnectNode(nodeID string) error {
	sh := c.shardFor(nodeID)
	sh.mu.Lock()
	rec, ok := sh.nodes[nodeID]
	if !ok {
		sh.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNodeNotFound, nodeID)
	}
	delete(sh.nodes, nodeID)
	c.onlineCount.Add(-1)
	sh.mu.Unlock()

	if rec.Session != nil {
		_ = rec.Session.Close()
	}

	c.broadcastControlMessage(&protocol.ControlMessage{
		Type:      protocol.CtrlMsgNodeRemove,
		Timestamp: time.Now().UnixMilli(),
		NodeID:    nodeID,
	})
	return nil
}

// CloseAllAgents closes every active agent Yamux session during server shutdown.
func (c *Controller) CloseAllAgents() {
	var sessions []*yamux.Session
	for i := range c.shards {
		sh := &c.shards[i]
		sh.mu.Lock()
		for id, rec := range sh.nodes {
			if rec.Session != nil {
				sessions = append(sessions, rec.Session)
			}
			delete(sh.nodes, id)
		}
		sh.mu.Unlock()
	}
	c.onlineCount.Store(0)
	for _, sess := range sessions {
		_ = sess.Close()
	}
}

// SnapshotNodes returns a deterministically sorted snapshot of all online agents.
func (c *Controller) SnapshotNodes() []protocol.NodeInfo {
	count := c.OnlineCount()
	nodes := make([]protocol.NodeInfo, 0, count)
	for i := range c.shards {
		sh := &c.shards[i]
		sh.mu.RLock()
		for _, rec := range sh.nodes {
			nodes = append(nodes, rec.ToNodeInfo())
		}
		sh.mu.RUnlock()
	}
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].ID < nodes[j].ID
	})
	return nodes
}

// ClusterStats computes aggregate cluster telemetry across all online nodes.
func (c *Controller) ClusterStats() protocol.ClusterStats {
	var (
		onlineNodes   int
		activeStreams int64
		totalTxBps    int64
		totalRxBps    int64
		totalTxBytes  int64
		totalRxBytes  int64
		sumRTT        int64
		rttSamples    int64
	)

	for i := range c.shards {
		sh := &c.shards[i]
		sh.mu.RLock()
		for _, rec := range sh.nodes {
			onlineNodes++
			activeStreams += int64(rec.activeStreams.Load())
			txBps, rxBps := rec.rates.Current()
			totalTxBps += txBps
			totalRxBps += rxBps
			totalTxBytes += rec.txBytes.Load()
			totalRxBytes += rec.rxBytes.Load()
			rtt := rec.rttMs.Load()
			if rtt >= 0 {
				sumRTT += rtt
				rttSamples++
			}
		}
		sh.mu.RUnlock()
	}

	var avgRTT int64
	if rttSamples > 0 {
		avgRTT = sumRTT / rttSamples
	}

	return c.buildClusterStats(onlineNodes, activeStreams, totalTxBps, totalRxBps, totalTxBytes, totalRxBytes, avgRTT)
}

func (c *Controller) buildClusterStats(onlineNodes int, activeStreams, totalTxBps, totalRxBps, totalTxBytes, totalRxBytes, avgRTT int64) protocol.ClusterStats {
	var tunnelAddr, controlAddr, fp string
	if c.tunnelAddrFn != nil {
		tunnelAddr = c.tunnelAddrFn()
	}
	if c.controlAddrFn != nil {
		controlAddr = c.controlAddrFn()
	}
	if c.certFingerprintFn != nil {
		fp = c.certFingerprintFn()
	}
	return protocol.ClusterStats{
		TotalNodes:         onlineNodes,
		OnlineNodes:        onlineNodes,
		OfflineNodes:       0,
		TotalActiveStreams: activeStreams,
		TotalTxBps:         totalTxBps,
		TotalRxBps:         totalRxBps,
		TotalTxBytes:       totalTxBytes,
		TotalRxBytes:       totalRxBytes,
		AvgRTTMs:           avgRTT,
		RelayConnected:     true,
		ConnectionState:    protocol.ConnStateConnected,
		RelayAddr:          tunnelAddr,
		RelayControlAddr:   controlAddr,
		RelayID:            c.relayID,
		CertFingerprint:    fp,
		UptimeSec:          int64(time.Since(c.startedAt).Seconds()),
		Version:            buildinfo.Version,
	}
}

// RunMetricsLoop periodically computes per-node txBps/rxBps delta rates and broadcasts
// CtrlMsgMetricsBatch frames to all connected WebSocket control-plane clients.
func (c *Controller) RunMetricsLoop(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			c.sampleAndBroadcastMetrics(now)
		}
	}
}

func (c *Controller) sampleAndBroadcastMetrics(now time.Time) {
	count := c.OnlineCount()
	deltas := make([]protocol.NodeMetricsDelta, 0, count)

	var (
		onlineNodes   int
		activeStreams int64
		totalTxBps    int64
		totalRxBps    int64
		totalTxBytes  int64
		totalRxBytes  int64
		sumRTT        int64
		rttSamples    int64
	)

	for i := range c.shards {
		sh := &c.shards[i]
		sh.mu.RLock()
		for _, rec := range sh.nodes {
			d := rec.SampleMetricsDelta(now)
			deltas = append(deltas, d)
			onlineNodes++
			activeStreams += int64(d.ActiveStreams)
			totalTxBps += d.TxBps
			totalRxBps += d.RxBps
			totalTxBytes += d.TxBytes
			totalRxBytes += d.RxBytes
			if d.RTTMs >= 0 {
				sumRTT += d.RTTMs
				rttSamples++
			}
		}
		sh.mu.RUnlock()
	}

	c.subMu.RLock()
	hasSubs := len(c.subs) > 0
	c.subMu.RUnlock()
	if !hasSubs {
		return
	}

	sort.Slice(deltas, func(i, j int) bool {
		return deltas[i].ID < deltas[j].ID
	})

	var avgRTT int64
	if rttSamples > 0 {
		avgRTT = sumRTT / rttSamples
	}
	stats := c.buildClusterStats(onlineNodes, activeStreams, totalTxBps, totalRxBps, totalTxBytes, totalRxBytes, avgRTT)

	c.broadcastControlMessage(&protocol.ControlMessage{
		Type:         protocol.CtrlMsgMetricsBatch,
		Timestamp:    now.UnixMilli(),
		Metrics:      deltas,
		ClusterStats: &stats,
	})
}

func (c *Controller) broadcastControlMessage(msg *protocol.ControlMessage) {
	c.subMu.RLock()
	if len(c.subs) == 0 {
		c.subMu.RUnlock()
		return
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		c.subMu.RUnlock()
		return
	}
	subs := make([]*wsSubscriber, 0, len(c.subs))
	for sub := range c.subs {
		subs = append(subs, sub)
	}
	c.subMu.RUnlock()

	for _, sub := range subs {
		sub.send(payload)
	}
}

func (c *Controller) addSubscriber(sub *wsSubscriber) bool {
	c.subMu.Lock()
	defer c.subMu.Unlock()
	if c.subClosed {
		return false
	}
	c.subs[sub] = struct{}{}
	return true
}

func (c *Controller) removeSubscriber(sub *wsSubscriber) {
	c.subMu.Lock()
	delete(c.subs, sub)
	c.subMu.Unlock()
	sub.close()
}

// Close closes all active WebSocket control-plane subscribers and waits for their goroutines to finish.
func (c *Controller) Close() {
	c.subMu.Lock()
	c.subClosed = true
	subs := make([]*wsSubscriber, 0, len(c.subs))
	for sub := range c.subs {
		subs = append(subs, sub)
		delete(c.subs, sub)
	}
	c.subMu.Unlock()

	for _, sub := range subs {
		sub.close()
	}
	c.subWg.Wait()
}

// Handler builds the hardened HTTP mux serving /healthz, /api/nodes, /api/apps, and /ws/control.
func (c *Controller) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", c.handleHealthz)
	mux.HandleFunc("/api/nodes", c.handleAPINodes)
	mux.HandleFunc("/api/apps", c.handleAPIApps)
	mux.HandleFunc("/api/v1/apps", c.handleAPIApps)
	mux.HandleFunc("/ws/control", c.handleWSControl)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		mux.ServeHTTP(w, r)
	})
}

// GetCatalog returns a deep-copied snapshot of the Relay's registered Application Service Catalog.
func (c *Controller) GetCatalog() appcatalog.CatalogSnapshot {
	c.catalogMu.RLock()
	defer c.catalogMu.RUnlock()
	apps := make([]appcatalog.AppService, len(c.catalog.Apps))
	copy(apps, c.catalog.Apps)
	return appcatalog.CatalogSnapshot{
		Version:   c.catalog.Version,
		UpdatedAt: c.catalog.UpdatedAt,
		Apps:      apps,
	}
}

// SetCatalog validates, persists, and broadcasts a new Master-registered Application Service Catalog
// to all connected Master control clients and all online Exit nodes.
func (c *Controller) SetCatalog(apps []appcatalog.AppService) (appcatalog.CatalogSnapshot, error) {
	seen := make(map[string]struct{}, len(apps))
	clean := make([]appcatalog.AppService, 0, len(apps))
	now := time.Now().UnixMilli()
	for _, raw := range apps {
		norm, err := raw.Normalize()
		if err != nil {
			return appcatalog.CatalogSnapshot{}, err
		}
		if _, dup := seen[norm.ID]; dup {
			continue
		}
		seen[norm.ID] = struct{}{}
		norm.UpdatedAt = now
		clean = append(clean, norm)
	}

	c.catalogMu.Lock()
	nextVer := c.catalog.Version + 1
	if nextVer <= 0 {
		nextVer = 1
	}
	snap := appcatalog.CatalogSnapshot{
		Version:   nextVer,
		UpdatedAt: now,
		Apps:      clean,
	}
	c.catalog = snap
	dataDir := c.dataDir
	onUpdated := c.onCatalogUpdatedFn
	c.catalogMu.Unlock()

	if dataDir != "" {
		_ = appcatalog.SaveSnapshot(filepath.Join(dataDir, "app-catalog.json"), snap)
	}

	// Broadcast to all Master WS control clients.
	c.broadcastControlMessage(&protocol.ControlMessage{
		Type:      protocol.CtrlMsgCatalogSync,
		Timestamp: now,
		Catalog:   &snap,
	})

	// Push asynchronously to all online Exit agents over in-band Yamux streams.
	if onUpdated != nil {
		go onUpdated(snap)
	}
	return snap, nil
}

// SnapshotAgentRecords returns a slice of currently connected AgentRecord pointers.
func (c *Controller) SnapshotAgentRecords() []*AgentRecord {
	out := make([]*AgentRecord, 0, c.onlineCount.Load())
	for i := range c.shards {
		sh := &c.shards[i]
		sh.mu.RLock()
		for _, rec := range sh.nodes {
			out = append(out, rec)
		}
		sh.mu.RUnlock()
	}
	return out
}

func (c *Controller) handleAPIApps(w http.ResponseWriter, r *http.Request) {
	if !c.enforceHTTPAuth(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, c.GetCatalog())
	case http.MethodPut, http.MethodPost:
		defer r.Body.Close()
		var raw json.RawMessage
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512*1024)).Decode(&raw); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload: " + err.Error()})
			return
		}
		var apps []appcatalog.AppService
		var wrapped struct {
			Apps []appcatalog.AppService `json:"apps"`
		}
		if err := json.Unmarshal(raw, &wrapped); err == nil && wrapped.Apps != nil {
			apps = wrapped.Apps
		} else if err := json.Unmarshal(raw, &apps); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expected {apps:[...]} or array of AppService"})
			return
		}
		snap, err := c.SetCatalog(apps)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, snap)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (c *Controller) authenticateHTTP(r *http.Request) bool {
	// Never allow anonymous control access or query-string secret leakage (?token=).
	if strings.TrimSpace(c.authToken) == "" {
		return false
	}
	if r.URL.Query().Has("token") {
		return false
	}
	// Primary zero-secret-on-wire mode: anti-replay HMAC-SHA256 signed headers.
	if strings.TrimSpace(r.Header.Get(crypto.HeaderAuthProof)) != "" {
		return crypto.VerifyControlHTTPHeaders(c.authToken, r.Method, r.URL.Path, r.Header, c.replayGuard, crypto.DefaultMaxClockSkew) == nil
	}
	// Secondary strict header-only Bearer mode (for admin CLI/health probes over TLS 1.3).
	authHdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(authHdr) > 7 && strings.EqualFold(authHdr[:7], "Bearer ") {
		token := strings.TrimSpace(authHdr[7:])
		return crypto.ConstantTimeTokenMatch(token, c.authToken)
	}
	return false
}

func writeJSON(w http.ResponseWriter, statusCode int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(v)
}

func (c *Controller) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	// Zero-reconnaissance hardening: anonymous callers receive minimal liveness status only.
	if !c.authenticateHTTP(r) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
		})
		return
	}
	stats := c.ClusterStats()
	var fp string
	if c.certFingerprintFn != nil {
		fp = c.certFingerprintFn()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":             "ok",
		"version":            buildinfo.Version,
		"relayId":            c.relayID,
		"uptimeSec":          stats.UptimeSec,
		"onlineNodes":        stats.OnlineNodes,
		"totalActiveStreams": stats.TotalActiveStreams,
		"certFingerprint":    fp,
		"tunnelAddr":         stats.RelayAddr,
		"controlAddr":        stats.RelayControlAddr,
	})
}

func (c *Controller) enforceHTTPAuth(w http.ResponseWriter, r *http.Request) bool {
	if c.authGuard != nil && c.authGuard.IsBlocked(r.RemoteAddr) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": "too many authentication failures; please retry later",
		})
		return false
	}
	if !c.authenticateHTTP(r) {
		if c.authGuard != nil {
			c.authGuard.RecordFailure(r.RemoteAddr)
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return false
	}
	return true
}

func (c *Controller) handleAPINodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !c.enforceHTTPAuth(w, r) {
		return
	}
	nodes := c.SnapshotNodes()
	stats := c.ClusterStats()
	writeJSON(w, http.StatusOK, protocol.ControlMessage{
		Type:         protocol.CtrlMsgSnapshot,
		Timestamp:    time.Now().UnixMilli(),
		Nodes:        nodes,
		ClusterStats: &stats,
	})
}

func (c *Controller) handleWSControl(w http.ResponseWriter, r *http.Request) {
	if !c.enforceHTTPAuth(w, r) {
		return
	}

	conn, err := c.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	sub := newWSSubscriber(conn)

	// Queue the initial snapshot BEFORE subscribing so frame #1 is always a snapshot,
	// then subscribe and take a reconciliation snapshot if any nodes arrived in the tiny window.
	initialCount := c.onlineCount.Load()
	nodes := c.SnapshotNodes()
	stats := c.ClusterStats()
	cat := c.GetCatalog()
	snapMsg := protocol.ControlMessage{
		Type:         protocol.CtrlMsgSnapshot,
		Timestamp:    time.Now().UnixMilli(),
		Nodes:        nodes,
		ClusterStats: &stats,
		Catalog:      &cat,
	}
	if snapBytes, err := json.Marshal(&snapMsg); err == nil {
		sub.send(snapBytes)
	}

	if !c.addSubscriber(sub) {
		sub.close()
		return
	}
	if c.onlineCount.Load() != initialCount {
		sub.needsResync.Store(true)
		select {
		case sub.resyncNotify <- struct{}{}:
		default:
		}
	}

	c.subWg.Add(1)
	go c.wsWriteLoop(sub)

	c.subWg.Add(1)
	defer c.subWg.Done()
	defer c.removeSubscriber(sub)
	c.wsReadLoop(r.Context(), sub)
}

func (c *Controller) wsWriteLoop(sub *wsSubscriber) {
	defer c.subWg.Done()
	defer c.removeSubscriber(sub)

	pingTicker := time.NewTicker(wsPingPeriod)
	defer pingTicker.Stop()

	for {
		select {
		case <-sub.done:
			return
		case payload := <-sub.out:
			_ = sub.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
			if err := sub.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}
		case <-sub.resyncNotify:
			if sub.needsResync.Swap(false) {
				nodes := c.SnapshotNodes()
				stats := c.ClusterStats()
				resyncMsg := protocol.ControlMessage{
					Type:         protocol.CtrlMsgSnapshot,
					Timestamp:    time.Now().UnixMilli(),
					Nodes:        nodes,
					ClusterStats: &stats,
				}
				if data, err := json.Marshal(&resyncMsg); err == nil {
					_ = sub.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
					if err := sub.conn.WriteMessage(websocket.TextMessage, data); err != nil {
						return
					}
				}
			}
		case <-pingTicker.C:
			_ = sub.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
			if err := sub.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Controller) wsReadLoop(ctx context.Context, sub *wsSubscriber) {
	sub.conn.SetReadLimit(wsMaxReadBytes)
	_ = sub.conn.SetReadDeadline(time.Now().Add(wsPongTimeout))
	sub.conn.SetPongHandler(func(string) error {
		return sub.conn.SetReadDeadline(time.Now().Add(wsPongTimeout))
	})

	for {
		_, data, err := sub.conn.ReadMessage()
		if err != nil {
			return
		}
		_ = sub.conn.SetReadDeadline(time.Now().Add(wsPongTimeout))

		var msg protocol.ControlMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			c.sendSubMessage(sub, &protocol.ControlMessage{
				Type:      protocol.CtrlMsgCommandAck,
				Timestamp: time.Now().UnixMilli(),
				Error:     "invalid json message",
			})
			continue
		}

		c.handleWSCommand(ctx, sub, &msg)
	}
}

func (c *Controller) sendSubMessage(sub *wsSubscriber, msg *protocol.ControlMessage) {
	payload, err := json.Marshal(msg)
	if err != nil {
		return
	}
	sub.send(payload)
}

func (c *Controller) handleWSCommand(ctx context.Context, sub *wsSubscriber, msg *protocol.ControlMessage) {
	nowMs := time.Now().UnixMilli()

	// Normalize command name whether sent via Type=="ping" or Type=="command" + Command.
	cmd := strings.TrimSpace(msg.Command)
	if cmd == "" {
		cmd = strings.TrimSpace(msg.Type)
	}

	nodeID := strings.TrimSpace(msg.NodeID)
	if nodeID == "" && msg.Payload != nil {
		if raw, ok := msg.Payload["nodeId"].(string); ok {
			nodeID = strings.TrimSpace(raw)
		}
	}

	switch cmd {
	case protocol.CtrlMsgPing:
		c.sendSubMessage(sub, &protocol.ControlMessage{
			Type:      protocol.CtrlMsgPong,
			Timestamp: nowMs,
		})

	case "disconnect_node":
		ack := &protocol.ControlMessage{
			Type:      protocol.CtrlMsgCommandAck,
			Timestamp: nowMs,
			Command:   "disconnect_node",
			NodeID:    nodeID,
		}
		if nodeID == "" {
			ack.Error = "missing nodeId"
		} else if err := c.DisconnectNode(nodeID); err != nil {
			ack.Error = err.Error()
		}
		c.sendSubMessage(sub, ack)

	case "probe_node":
		if nodeID == "" {
			c.sendSubMessage(sub, &protocol.ControlMessage{
				Type:      protocol.CtrlMsgCommandAck,
				Timestamp: nowMs,
				Command:   "probe_node",
				Error:     "missing nodeId",
			})
			return
		}
		c.subWg.Add(1)
		go func() {
			defer c.subWg.Done()
			probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			go func() {
				select {
				case <-sub.done:
					cancel()
				case <-probeCtx.Done():
				}
			}()

			ack := &protocol.ControlMessage{
				Type:      protocol.CtrlMsgCommandAck,
				Timestamp: time.Now().UnixMilli(),
				Command:   "probe_node",
				NodeID:    nodeID,
			}
			if c.probeNodeFn == nil {
				ack.Error = "probe handler unavailable"
			} else if rttMs, err := c.probeNodeFn(probeCtx, nodeID); err != nil {
				ack.Error = err.Error()
			} else {
				ack.Payload = map[string]any{"rttMs": rttMs}
			}
			c.sendSubMessage(sub, ack)
		}()

	default:
		c.sendSubMessage(sub, &protocol.ControlMessage{
			Type:      protocol.CtrlMsgCommandAck,
			Timestamp: nowMs,
			Command:   cmd,
			NodeID:    nodeID,
			Error:     fmt.Sprintf("unknown command: %s", cmd),
		})
	}
}
