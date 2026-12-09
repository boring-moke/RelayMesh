package localcore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

const (
	// MaxSparklinePoints is the fixed rolling history length for Rx/Tx sparklines.
	MaxSparklinePoints = 20

	// MaxGlobalStreamLogs is the ring buffer capacity for global stream logs.
	MaxGlobalStreamLogs = 500

	// MaxNodeStreamLogs is the ring buffer capacity for per-node stream logs.
	MaxNodeStreamLogs = 100

	channelsFileName = "channels.json"
)

var (
	// ErrNodeNotFound is returned when a requested exit node ID does not exist in the store.
	ErrNodeNotFound = errors.New("node not found")
)

// ChannelOverride stores persistent user-configured overrides for a node channel.
type ChannelOverride struct {
	NodeID             string   `json:"nodeId"`
	Alias              string   `json:"alias,omitempty"`
	Group              string   `json:"group,omitempty"`
	Tags               []string `json:"tags,omitempty"`
	HasTagsOverride    bool     `json:"hasTagsOverride,omitempty"`
	Notes              string   `json:"notes,omitempty"`
	KillSwitch         bool     `json:"killSwitch,omitempty"`
	BandwidthLimitKbps int64    `json:"bandwidthLimitKbps,omitempty"`
	LocalPort          int      `json:"localPort,omitempty"`
}

type persistedChannels struct {
	Version   int                         `json:"version"`
	UpdatedAt int64                       `json:"updatedAt"`
	Overrides map[string]*ChannelOverride `json:"overrides"`
}

type nodeRecord struct {
	info               protocol.NodeInfo
	localActiveStreams int32
	localTotalStreams  int64
	localTxBytes       int64
	localRxBytes       int64
	logs               *streamLogRing
}

type streamLogRing struct {
	entries []protocol.StreamLogEntry
	cap     int
	head    int // next write slot
	count   int
}

func newStreamLogRing(capacity int) *streamLogRing {
	return &streamLogRing{
		entries: make([]protocol.StreamLogEntry, capacity),
		cap:     capacity,
	}
}

func (r *streamLogRing) push(entry protocol.StreamLogEntry) {
	if r.cap <= 0 {
		return
	}
	r.entries[r.head] = entry
	r.head = (r.head + 1) % r.cap
	if r.count < r.cap {
		r.count++
	}
}

func (r *streamLogRing) updateByStreamID(entry protocol.StreamLogEntry) bool {
	if r.count == 0 {
		return false
	}
	for i := 0; i < r.count; i++ {
		idx := (r.head - 1 - i + r.cap) % r.cap
		if r.entries[idx].StreamID == entry.StreamID {
			r.entries[idx] = entry
			return true
		}
	}
	return false
}

// recent returns entries newest-first up to limit (all entries if limit <= 0).
func (r *streamLogRing) recent(limit int) []protocol.StreamLogEntry {
	if r.count == 0 {
		return []protocol.StreamLogEntry{}
	}
	n := r.count
	if limit > 0 && limit < n {
		n = limit
	}
	out := make([]protocol.StreamLogEntry, n)
	for i := 0; i < n; i++ {
		idx := (r.head - 1 - i + r.cap) % r.cap
		out[i] = r.entries[idx]
	}
	return out
}

// ChannelStore manages live NodeInfo state, sparklines, stream log ring buffers,
// and persistent per-node user overrides for 1,000+ concurrent nodes.
type ChannelStore struct {
	mu         sync.RWMutex
	saveMu     sync.Mutex
	dataDir    string
	nodes      map[string]*nodeRecord
	overrides  map[string]*ChannelOverride
	globalLogs *streamLogRing
}

// NewChannelStore initializes a ChannelStore and loads existing channel overrides if present.
func NewChannelStore(dataDir string) (*ChannelStore, error) {
	s := &ChannelStore{
		dataDir:    dataDir,
		nodes:      make(map[string]*nodeRecord, 64),
		overrides:  make(map[string]*ChannelOverride, 64),
		globalLogs: newStreamLogRing(MaxGlobalStreamLogs),
	}
	if dataDir != "" {
		if err := s.loadOverrides(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *ChannelStore) channelsFilePath() string {
	return filepath.Join(s.dataDir, channelsFileName)
}

func (s *ChannelStore) loadOverrides() error {
	path := s.channelsFilePath()
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read channels store %q: %w", path, err)
	}
	if len(raw) == 0 {
		return nil
	}
	var persisted persistedChannels
	if err := json.Unmarshal(raw, &persisted); err != nil {
		return fmt.Errorf("parse channels store %q: %w", path, err)
	}
	if persisted.Overrides != nil {
		for id, ov := range persisted.Overrides {
			if ov == nil {
				continue
			}
			if ov.NodeID == "" {
				ov.NodeID = id
			}
			s.overrides[id] = cloneOverride(ov)
		}
	}
	return nil
}

// saveOverridesLocked snapshots overrides and persists them atomically to channels.json.
func (s *ChannelStore) saveOverridesSnapshot(snapshot map[string]*ChannelOverride) error {
	if s.dataDir == "" {
		return nil
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir %q: %w", s.dataDir, err)
	}
	payload := persistedChannels{
		Version:   1,
		UpdatedAt: time.Now().UnixMilli(),
		Overrides: snapshot,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal channels store: %w", err)
	}

	targetPath := s.channelsFilePath()
	tmpFile, err := os.CreateTemp(s.dataDir, "channels-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp channels file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write temp channels file: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("sync temp channels file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp channels file: %w", err)
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("atomic rename channels store: %w", err)
	}
	cleanupTmp = false
	return nil
}

func (s *ChannelStore) snapshotOverridesLocked() map[string]*ChannelOverride {
	snap := make(map[string]*ChannelOverride, len(s.overrides))
	for id, ov := range s.overrides {
		snap[id] = cloneOverride(ov)
	}
	return snap
}

func cloneOverride(ov *ChannelOverride) *ChannelOverride {
	if ov == nil {
		return nil
	}
	cp := *ov
	if ov.Tags != nil {
		cp.Tags = append([]string(nil), ov.Tags...)
	}
	return &cp
}

func cloneNodeInfo(n *protocol.NodeInfo) protocol.NodeInfo {
	cp := *n
	if n.Tags != nil {
		cp.Tags = append([]string(nil), n.Tags...)
	} else {
		cp.Tags = []string{}
	}
	if len(n.HistoryRx) > 0 {
		cp.HistoryRx = append([]int64(nil), n.HistoryRx...)
	} else {
		cp.HistoryRx = []int64{}
	}
	if len(n.HistoryTx) > 0 {
		cp.HistoryTx = append([]int64(nil), n.HistoryTx...)
	} else {
		cp.HistoryTx = []int64{}
	}
	if len(n.AllowedApps) > 0 {
		cp.AllowedApps = append([]string(nil), n.AllowedApps...)
	} else {
		cp.AllowedApps = []string{}
	}
	if len(n.AppPolicies) > 0 {
		cp.AppPolicies = make(map[string]bool, len(n.AppPolicies))
		for k, v := range n.AppPolicies {
			cp.AppPolicies[k] = v
		}
	}
	return cp
}

func applyOverrideLocked(info *protocol.NodeInfo, ov *ChannelOverride) {
	if ov == nil {
		return
	}
	info.Alias = ov.Alias
	info.Group = ov.Group
	if ov.HasTagsOverride {
		info.Tags = append([]string(nil), ov.Tags...)
	}
	info.Notes = ov.Notes
	info.KillSwitch = ov.KillSwitch
	info.BandwidthLimitKbps = ov.BandwidthLimitKbps
	info.LocalPort = ov.LocalPort
}

func appendSparkline(buf []int64, val int64) []int64 {
	if len(buf) < MaxSparklinePoints {
		return append(buf, val)
	}
	copy(buf, buf[1:])
	buf[MaxSparklinePoints-1] = val
	return buf
}

func (s *ChannelStore) upsertLocked(info protocol.NodeInfo) *nodeRecord {
	rec, exists := s.nodes[info.ID]
	if !exists {
		rec = &nodeRecord{
			logs: newStreamLogRing(MaxNodeStreamLogs),
		}
		info.HistoryRx = make([]int64, 0, MaxSparklinePoints)
		info.HistoryTx = make([]int64, 0, MaxSparklinePoints)
		if info.RxBps > 0 || info.TxBps > 0 {
			info.HistoryRx = append(info.HistoryRx, info.RxBps)
			info.HistoryTx = append(info.HistoryTx, info.TxBps)
		}
		rec.info = info
		if info.Tags != nil {
			rec.info.Tags = append([]string(nil), info.Tags...)
		} else {
			rec.info.Tags = []string{}
		}
		s.nodes[info.ID] = rec
	} else {
		prevRx := rec.info.HistoryRx
		prevTx := rec.info.HistoryTx
		prevBound := rec.info.BoundInstances
		prevLocalPort := rec.info.LocalPort

		rec.info = info
		if info.Tags != nil {
			rec.info.Tags = append([]string(nil), info.Tags...)
		} else {
			rec.info.Tags = []string{}
		}
		if len(info.HistoryRx) > 0 {
			rec.info.HistoryRx = make([]int64, 0, MaxSparklinePoints)
			start := 0
			if len(info.HistoryRx) > MaxSparklinePoints {
				start = len(info.HistoryRx) - MaxSparklinePoints
			}
			rec.info.HistoryRx = append(rec.info.HistoryRx, info.HistoryRx[start:]...)
		} else {
			rec.info.HistoryRx = prevRx
		}
		if len(info.HistoryTx) > 0 {
			rec.info.HistoryTx = make([]int64, 0, MaxSparklinePoints)
			start := 0
			if len(info.HistoryTx) > MaxSparklinePoints {
				start = len(info.HistoryTx) - MaxSparklinePoints
			}
			rec.info.HistoryTx = append(rec.info.HistoryTx, info.HistoryTx[start:]...)
		} else {
			rec.info.HistoryTx = prevTx
		}
		if rec.info.BoundInstances == 0 {
			rec.info.BoundInstances = prevBound
		}
		if rec.info.LocalPort == 0 {
			rec.info.LocalPort = prevLocalPort
		}
		if rec.localActiveStreams > rec.info.ActiveStreams {
			rec.info.ActiveStreams = rec.localActiveStreams
		}
		if rec.localTotalStreams > rec.info.TotalStreams {
			rec.info.TotalStreams = rec.localTotalStreams
		}
		if rec.localTxBytes > rec.info.TxBytes {
			rec.info.TxBytes = rec.localTxBytes
		}
		if rec.localRxBytes > rec.info.RxBytes {
			rec.info.RxBytes = rec.localRxBytes
		}
	}

	if ov, ok := s.overrides[info.ID]; ok {
		applyOverrideLocked(&rec.info, ov)
	}
	return rec
}

// UpsertNode inserts or updates a single node while preserving user overrides and sparklines.
func (s *ChannelStore) UpsertNode(info protocol.NodeInfo) protocol.NodeInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.upsertLocked(info)
	return cloneNodeInfo(&rec.info)
}

// ReplaceRelaySnapshot replaces the live node set with the provided Relay snapshot
// while preserving persistent user overrides and rolling sparklines.
func (s *ChannelStore) ReplaceRelaySnapshot(nodes []protocol.NodeInfo) []protocol.NodeInfo {
	s.mu.Lock()
	defer s.mu.Unlock()

	present := make(map[string]struct{}, len(nodes))
	for i := range nodes {
		n := nodes[i]
		present[n.ID] = struct{}{}
		s.upsertLocked(n)
	}
	for id := range s.nodes {
		if _, ok := present[id]; !ok {
			delete(s.nodes, id)
		}
	}
	return s.listNodesLocked()
}

// RemoveNode removes a node from live state while retaining its persistent user override.
func (s *ChannelStore) RemoveNode(nodeID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.nodes[nodeID]; !ok {
		return false
	}
	delete(s.nodes, nodeID)
	return true
}

// MarkAllRelayNodesOffline marks all tracked exit nodes offline (e.g., when Relay disconnects).
func (s *ChannelStore) MarkAllRelayNodesOffline() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	affected := make([]string, 0, len(s.nodes))
	for id, rec := range s.nodes {
		rec.info.Status = protocol.NodeStatusOffline
		rec.info.ActiveStreams = 0
		rec.info.TxBps = 0
		rec.info.RxBps = 0
		affected = append(affected, id)
	}
	return affected
}

// SetNodeStatus sets a node's availability status directly.
func (s *ChannelStore) SetNodeStatus(nodeID string, status string) (protocol.NodeInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.nodes[nodeID]
	if !ok {
		return protocol.NodeInfo{}, ErrNodeNotFound
	}
	rec.info.Status = status
	if status == protocol.NodeStatusOffline {
		rec.info.TxBps = 0
		rec.info.RxBps = 0
		rec.info.ActiveStreams = 0
	}
	return cloneNodeInfo(&rec.info), nil
}

// ApplyMetricsBatch applies periodic telemetry deltas in-place with minimal allocations.
func (s *ChannelStore) ApplyMetricsBatch(deltas []protocol.NodeMetricsDelta) {
	if len(deltas) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range deltas {
		d := &deltas[i]
		rec, ok := s.nodes[d.ID]
		if !ok {
			continue
		}
		info := &rec.info
		if d.Status != "" {
			info.Status = d.Status
		}
		if d.ExitIP != "" {
			info.ExitIP = d.ExitIP
		}
		info.RTTMs = d.RTTMs
		info.TxBps = d.TxBps
		info.RxBps = d.RxBps
		if d.TxBytes >= rec.localTxBytes {
			info.TxBytes = d.TxBytes
		} else {
			info.TxBytes = rec.localTxBytes
		}
		if d.RxBytes >= rec.localRxBytes {
			info.RxBytes = d.RxBytes
		} else {
			info.RxBytes = rec.localRxBytes
		}
		if d.ActiveStreams >= rec.localActiveStreams {
			info.ActiveStreams = d.ActiveStreams
		} else {
			info.ActiveStreams = rec.localActiveStreams
		}
		if d.TotalStreams >= rec.localTotalStreams {
			info.TotalStreams = d.TotalStreams
		} else {
			info.TotalStreams = rec.localTotalStreams
		}
		if d.LastHeartbeat > 0 {
			info.LastHeartbeat = d.LastHeartbeat
		}
		info.HistoryRx = appendSparkline(info.HistoryRx, d.RxBps)
		info.HistoryTx = appendSparkline(info.HistoryTx, d.TxBps)
	}
}

// UpdateNodeRTT updates a node's measured RTT and last heartbeat timestamp.
func (s *ChannelStore) UpdateNodeRTT(nodeID string, rttMs int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec, ok := s.nodes[nodeID]; ok {
		rec.info.RTTMs = rttMs
		rec.info.LastHeartbeat = time.Now().UnixMilli()
	}
}

// UpdateChannelConfig applies mutable local overrides and persists them atomically.
func (s *ChannelStore) UpdateChannelConfig(update protocol.ChannelConfigUpdate) (*protocol.NodeInfo, error) {
	s.mu.Lock()
	rec, exists := s.nodes[update.NodeID]
	if !exists {
		s.mu.Unlock()
		return nil, ErrNodeNotFound
	}
	ov, ok := s.overrides[update.NodeID]
	if !ok {
		ov = &ChannelOverride{
			NodeID:             update.NodeID,
			Alias:              rec.info.Alias,
			Group:              rec.info.Group,
			Notes:              rec.info.Notes,
			KillSwitch:         rec.info.KillSwitch,
			BandwidthLimitKbps: rec.info.BandwidthLimitKbps,
			LocalPort:          rec.info.LocalPort,
		}
		s.overrides[update.NodeID] = ov
	}

	if update.Alias != nil {
		ov.Alias = *update.Alias
	}
	if update.Group != nil {
		ov.Group = *update.Group
	}
	if update.Tags != nil {
		ov.Tags = append([]string(nil), update.Tags...)
		ov.HasTagsOverride = true
	}
	if update.Notes != nil {
		ov.Notes = *update.Notes
	}
	if update.KillSwitch != nil {
		ov.KillSwitch = *update.KillSwitch
	}
	if update.BandwidthLimitKbps != nil {
		limit := *update.BandwidthLimitKbps
		if limit < 0 {
			limit = 0
		}
		ov.BandwidthLimitKbps = limit
	}
	if update.LocalPort != nil {
		port := *update.LocalPort
		if port < 0 {
			port = 0
		}
		ov.LocalPort = port
	}

	applyOverrideLocked(&rec.info, ov)
	out := cloneNodeInfo(&rec.info)
	snap := s.snapshotOverridesLocked()
	s.mu.Unlock()

	if err := s.saveOverridesSnapshot(snap); err != nil {
		return &out, err
	}
	return &out, nil
}

// SetNodeLocalPort updates a node's LocalPort override and persists atomically.
func (s *ChannelStore) SetNodeLocalPort(nodeID string, port int) error {
	if port < 0 {
		port = 0
	}
	s.mu.Lock()
	ov, ok := s.overrides[nodeID]
	if !ok {
		ov = &ChannelOverride{NodeID: nodeID}
		if rec, exists := s.nodes[nodeID]; exists {
			ov.Alias = rec.info.Alias
			ov.Group = rec.info.Group
			ov.Notes = rec.info.Notes
			ov.KillSwitch = rec.info.KillSwitch
			ov.BandwidthLimitKbps = rec.info.BandwidthLimitKbps
		}
		s.overrides[nodeID] = ov
	}
	ov.LocalPort = port
	if rec, exists := s.nodes[nodeID]; exists {
		rec.info.LocalPort = port
	}
	snap := s.snapshotOverridesLocked()
	s.mu.Unlock()

	return s.saveOverridesSnapshot(snap)
}

// SetBoundInstances updates the number of locally bound app/browser instances on a node.
func (s *ChannelStore) SetBoundInstances(nodeID string, count int) {
	if count < 0 {
		count = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec, ok := s.nodes[nodeID]; ok {
		rec.info.BoundInstances = count
	}
}

// GetOverride returns a copy of a node's persisted override if one exists.
func (s *ChannelStore) GetOverride(nodeID string) (ChannelOverride, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ov, ok := s.overrides[nodeID]
	if !ok {
		return ChannelOverride{}, false
	}
	return *cloneOverride(ov), true
}

// GetNode returns a cloned copy of the requested NodeInfo.
func (s *ChannelStore) GetNode(nodeID string) (*protocol.NodeInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.nodes[nodeID]
	if !ok {
		return nil, ErrNodeNotFound
	}
	cp := cloneNodeInfo(&rec.info)
	return &cp, nil
}

// FindNodeByDeviceCode locates a node by its permanent exclusive Device Code (spaces/dashes ignored).
func (s *ChannelStore) FindNodeByDeviceCode(code string) (*protocol.NodeInfo, error) {
	want := appcatalog.NormalizeDeviceCode(code)
	if len(want) < 6 {
		return nil, ErrNodeNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	var fallback *protocol.NodeInfo
	for _, rec := range s.nodes {
		if appcatalog.NormalizeDeviceCode(rec.info.DeviceCode) == want {
			cp := cloneNodeInfo(&rec.info)
			if cp.Status == protocol.NodeStatusOnline {
				return &cp, nil
			}
			fallback = &cp
		}
	}
	if fallback != nil {
		return fallback, nil
	}
	return nil, ErrNodeNotFound
}

func (s *ChannelStore) listNodesLocked() []protocol.NodeInfo {
	out := make([]protocol.NodeInfo, 0, len(s.nodes))
	for _, rec := range s.nodes {
		out = append(out, cloneNodeInfo(&rec.info))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// ListNodes returns a deterministically sorted slice of cloned NodeInfo entries.
func (s *ChannelStore) ListNodes() []protocol.NodeInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listNodesLocked()
}

// NodeCount returns the current number of tracked nodes.
func (s *ChannelStore) NodeCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.nodes)
}

// AddStreamLog records a new StreamLogEntry in global and per-node ring buffers.
func (s *ChannelStore) AddStreamLog(entry protocol.StreamLogEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.globalLogs.push(entry)
	if rec, ok := s.nodes[entry.NodeID]; ok {
		rec.logs.push(entry)
	}
}

// UpdateStreamLog updates an existing StreamLogEntry by StreamID (or inserts if rolled out).
func (s *ChannelStore) UpdateStreamLog(entry protocol.StreamLogEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.globalLogs.updateByStreamID(entry) {
		s.globalLogs.push(entry)
	}
	if rec, ok := s.nodes[entry.NodeID]; ok {
		if !rec.logs.updateByStreamID(entry) {
			rec.logs.push(entry)
		}
	}
}

// OnLocalStreamOpen increments active and total stream counters for a node.
func (s *ChannelStore) OnLocalStreamOpen(nodeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec, ok := s.nodes[nodeID]; ok {
		rec.localActiveStreams++
		rec.localTotalStreams++
		if rec.localActiveStreams > rec.info.ActiveStreams {
			rec.info.ActiveStreams = rec.localActiveStreams
		}
		if rec.localTotalStreams > rec.info.TotalStreams {
			rec.info.TotalStreams = rec.localTotalStreams
		}
	}
}

// OnLocalStreamClose decrements active stream counters for a node.
func (s *ChannelStore) OnLocalStreamClose(nodeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec, ok := s.nodes[nodeID]; ok {
		if rec.localActiveStreams > 0 {
			rec.localActiveStreams--
		}
		if rec.info.ActiveStreams > 0 {
			rec.info.ActiveStreams--
		}
	}
}

// RecordStreamBytes adds transferred local proxy bytes to a node's counters.
func (s *ChannelStore) RecordStreamBytes(nodeID string, txDelta, rxDelta int64) {
	if txDelta <= 0 && rxDelta <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec, ok := s.nodes[nodeID]; ok {
		rec.localTxBytes += txDelta
		rec.localRxBytes += rxDelta
		rec.info.TxBytes += txDelta
		rec.info.RxBytes += rxDelta
	}
}

// GetAllStreamLogs returns recent global stream logs (newest first).
func (s *ChannelStore) GetAllStreamLogs(limit int) []protocol.StreamLogEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.globalLogs.recent(limit)
}

// GetNodeStreamLogs returns recent stream logs for a single node (newest first).
func (s *ChannelStore) GetNodeStreamLogs(nodeID string, limit int) []protocol.StreamLogEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.nodes[nodeID]
	if !ok {
		return []protocol.StreamLogEntry{}
	}
	return rec.logs.recent(limit)
}

// FillClusterStats aggregates node metrics into ClusterStats under a single read lock.
func (s *ChannelStore) FillClusterStats(stats *protocol.ClusterStats) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var (
		totalNodes    int
		onlineNodes   int
		offlineNodes  int
		activeStreams int64
		totalTxBps    int64
		totalRxBps    int64
		totalTxBytes  int64
		totalRxBytes  int64
		rttSum        int64
		rttCount      int64
	)

	for _, rec := range s.nodes {
		n := &rec.info
		totalNodes++
		switch n.Status {
		case protocol.NodeStatusOnline, protocol.NodeStatusDegraded:
			onlineNodes++
			if n.RTTMs > 0 {
				rttSum += n.RTTMs
				rttCount++
			}
		default:
			offlineNodes++
		}
		activeStreams += int64(n.ActiveStreams)
		totalTxBps += n.TxBps
		totalRxBps += n.RxBps
		totalTxBytes += n.TxBytes
		totalRxBytes += n.RxBytes
	}

	stats.TotalNodes = totalNodes
	stats.OnlineNodes = onlineNodes
	stats.OfflineNodes = offlineNodes
	stats.TotalActiveStreams = activeStreams
	stats.TotalTxBps = totalTxBps
	stats.TotalRxBps = totalRxBps
	stats.TotalTxBytes = totalTxBytes
	stats.TotalRxBytes = totalRxBytes
	if rttCount > 0 {
		stats.AvgRTTMs = rttSum / rttCount
	} else {
		stats.AvgRTTMs = 0
	}
}
