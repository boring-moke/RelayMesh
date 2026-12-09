package agent

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
)

// Connection states reported by Agent.Stats().
const (
	StateStopped      = "stopped"
	StateConnecting   = "connecting"
	StateConnected    = "connected"
	StateReconnecting = "reconnecting"
)

// LogEntry captures a structured operational event emitted by the Exit Agent.
type LogEntry struct {
	Timestamp int64  `json:"timestamp"`
	Level     string `json:"level"` // "info" | "warn" | "error"
	Message   string `json:"message"`
}

// AgentStats summarizes real-time telemetry for the Exit Agent Desktop UI and status probes.
type AgentStats struct {
	State           string  `json:"state"`
	Connected       bool    `json:"connected"`
	NodeID          string  `json:"nodeId"`
	NodeName        string  `json:"nodeName"`
	Region          string  `json:"region"`
	RelayAddr       string  `json:"relayAddr"`
	RelayID         string  `json:"relayId"`
	CertFingerprint string  `json:"certFingerprint"`
	TLSMode         string  `json:"tlsMode"` // "pinned" | "system-ca" | "insecure"
	ExitIP          string  `json:"exitIp"`
	OS              string  `json:"os"`
	Arch            string  `json:"arch"`
	Hostname        string  `json:"hostname"`
	Version         string  `json:"version"`
	RTTMs           int64   `json:"rttMs"`
	TxBytes         int64   `json:"txBytes"`
	RxBytes         int64   `json:"rxBytes"`
	TxBps           int64   `json:"txBps"`
	RxBps           int64   `json:"rxBps"`
	ActiveStreams   int32   `json:"activeStreams"`
	TotalStreams    int64   `json:"totalStreams"`
	BlockedStreams  int64   `json:"blockedStreams"`
	Reconnects      int64   `json:"reconnects"`
	ConnectedAt     int64   `json:"connectedAt"`
	UptimeSec       int64   `json:"uptimeSec"`
	LastError       string                  `json:"lastError,omitempty"`
	HistoryRx       []int64                 `json:"historyRx,omitempty"`
	HistoryTx       []int64                 `json:"historyTx,omitempty"`
	CatalogVersion         int64                   `json:"catalogVersion,omitempty"`
	AppCatalog             []appcatalog.AppService `json:"appCatalog,omitempty"`
	AppPolicies            map[string]bool         `json:"appPolicies,omitempty"`
	AllowedApps            []string                `json:"allowedApps,omitempty"`
	DeviceCode             string                  `json:"deviceCode,omitempty"`
	RemotePasscode         string                  `json:"remotePasscode,omitempty"`
	RemotePasscodePolicy   string                  `json:"remotePasscodePolicy,omitempty"`
	PasscodeExpiresAt      int64                   `json:"passcodeExpiresAt,omitempty"`
	ActiveRemoteSessions   int                     `json:"activeRemoteSessions"`
	ClipboardSyncSupported bool                    `json:"clipboardSyncSupported"`
	AudioSyncSupported     bool                    `json:"audioSyncSupported"`
}

const maxAgentLogEntries = 150

type agentTelemetry struct {
	txBytes        atomic.Int64
	rxBytes        atomic.Int64
	activeStreams  atomic.Int32
	totalStreams   atomic.Int64
	blockedStreams atomic.Int64
	reconnects     atomic.Int64
	rttMs          atomic.Int64
	connectedAt    atomic.Int64

	stateMu         sync.RWMutex
	state           string
	relayID         string
	certFingerprint string
	lastError       string

	rateMu    sync.Mutex
	lastSample time.Time
	lastTx    int64
	lastRx    int64
	txBps     int64
	rxBps     int64
	histRx    []int64
	histTx    []int64

	logMu sync.RWMutex
	logs  []LogEntry
	onLog func(LogEntry)
}

func newAgentTelemetry(onLog func(LogEntry)) *agentTelemetry {
	return &agentTelemetry{
		state:      StateStopped,
		lastSample: time.Now(),
		histRx:     make([]int64, 0, 24),
		histTx:     make([]int64, 0, 24),
		logs:       make([]LogEntry, 0, maxAgentLogEntries),
		onLog:      onLog,
	}
}

func (t *agentTelemetry) setState(state, lastErr string) {
	t.stateMu.Lock()
	t.state = state
	if lastErr != "" || state == StateConnected || state == StateStopped {
		t.lastError = lastErr
	}
	t.stateMu.Unlock()
}

func (t *agentTelemetry) setRelayMeta(relayID, certFP string) {
	t.stateMu.Lock()
	if relayID != "" {
		t.relayID = relayID
	}
	if certFP != "" {
		t.certFingerprint = certFP
	}
	t.stateMu.Unlock()
}

func (t *agentTelemetry) addLog(level, msg string) {
	entry := LogEntry{
		Timestamp: time.Now().UnixMilli(),
		Level:     level,
		Message:   msg,
	}
	t.logMu.Lock()
	if len(t.logs) >= maxAgentLogEntries {
		copy(t.logs, t.logs[1:])
		t.logs[len(t.logs)-1] = entry
	} else {
		t.logs = append(t.logs, entry)
	}
	cb := t.onLog
	t.logMu.Unlock()
	if cb != nil {
		cb(entry)
	}
}

func (t *agentTelemetry) recentLogs(limit int) []LogEntry {
	t.logMu.RLock()
	defer t.logMu.RUnlock()
	if len(t.logs) == 0 {
		return []LogEntry{}
	}
	if limit <= 0 || limit > len(t.logs) {
		limit = len(t.logs)
	}
	out := make([]LogEntry, limit)
	// Return newest first for clean UI display.
	for i := 0; i < limit; i++ {
		out[i] = t.logs[len(t.logs)-1-i]
	}
	return out
}

func (t *agentTelemetry) sampleRates() (txBps, rxBps int64, histTx, histRx []int64) {
	now := time.Now()
	curTx := t.txBytes.Load()
	curRx := t.rxBytes.Load()

	t.rateMu.Lock()
	defer t.rateMu.Unlock()

	elapsed := now.Sub(t.lastSample).Seconds()
	if elapsed >= 0.4 {
		dt := curTx - t.lastTx
		dr := curRx - t.lastRx
		if dt < 0 {
			dt = 0
		}
		if dr < 0 {
			dr = 0
		}
		t.txBps = int64(float64(dt) / elapsed)
		t.rxBps = int64(float64(dr) / elapsed)
		t.lastTx = curTx
		t.lastRx = curRx
		t.lastSample = now

		if len(t.histRx) >= 24 {
			copy(t.histRx, t.histRx[1:])
			t.histRx[len(t.histRx)-1] = t.rxBps
		} else {
			t.histRx = append(t.histRx, t.rxBps)
		}
		if len(t.histTx) >= 24 {
			copy(t.histTx, t.histTx[1:])
			t.histTx[len(t.histTx)-1] = t.txBps
		} else {
			t.histTx = append(t.histTx, t.txBps)
		}
	}

	histTx = append([]int64(nil), t.histTx...)
	histRx = append([]int64(nil), t.histRx...)
	return t.txBps, t.rxBps, histTx, histRx
}

// TLSMode returns "pinned", "insecure", or "system-ca" for a given Agent Config.
func (c Config) TLSMode() string {
	if c.PinnedSHA256 != "" {
		return "pinned"
	}
	if c.InsecureSkipVerify {
		return "insecure"
	}
	return "system-ca"
}

// Stats returns a thread-safe live telemetry snapshot of the Exit Agent.
func (a *Agent) Stats() AgentStats {
	a.telemetry.stateMu.RLock()
	state := a.telemetry.state
	relayID := a.telemetry.relayID
	certFP := a.telemetry.certFingerprint
	lastErr := a.telemetry.lastError
	a.telemetry.stateMu.RUnlock()

	txBps, rxBps, histTx, histRx := a.telemetry.sampleRates()
	connAt := a.telemetry.connectedAt.Load()
	var uptimeSec int64
	if a.connected.Load() && connAt > 0 {
		uptimeSec = (time.Now().UnixMilli() - connAt) / 1000
		if uptimeSec < 0 {
			uptimeSec = 0
		}
	}

	catSnap := a.AppCatalogSnapshot()
	policies := a.SnapshotAppPolicies()
	allowedApps := a.AllowedAppIDs()

	credsSnap, _ := a.creds.Snapshot()
	return AgentStats{
		State:                  state,
		Connected:              a.connected.Load(),
		NodeID:                 a.NodeID(),
		NodeName:               a.nodeName,
		Region:                 a.cfg.Region,
		RelayAddr:              a.cfg.RelayAddr,
		RelayID:                relayID,
		CertFingerprint:        certFP,
		TLSMode:                a.cfg.TLSMode(),
		ExitIP:                 a.ipProbe.Current(),
		OS:                     a.sysInfo.OS,
		Arch:                   a.sysInfo.Arch,
		Hostname:               a.sysInfo.Hostname,
		Version:                buildinfo.Version,
		RTTMs:                  a.telemetry.rttMs.Load(),
		TxBytes:                a.telemetry.txBytes.Load(),
		RxBytes:                a.telemetry.rxBytes.Load(),
		TxBps:                  txBps,
		RxBps:                  rxBps,
		ActiveStreams:          a.telemetry.activeStreams.Load(),
		TotalStreams:           a.telemetry.totalStreams.Load(),
		BlockedStreams:         a.telemetry.blockedStreams.Load(),
		Reconnects:             a.telemetry.reconnects.Load(),
		ConnectedAt:            connAt,
		UptimeSec:              uptimeSec,
		LastError:              lastErr,
		HistoryRx:              histRx,
		HistoryTx:              histTx,
		CatalogVersion:         catSnap.Version,
		AppCatalog:             catSnap.Apps,
		AppPolicies:            policies,
		AllowedApps:            allowedApps,
		DeviceCode:             credsSnap.DeviceCode,
		RemotePasscode:         credsSnap.Passcode,
		RemotePasscodePolicy:   credsSnap.Policy,
		PasscodeExpiresAt:      credsSnap.PasscodeExpiresAt,
		ActiveRemoteSessions:   a.sessions.ActiveRemoteCount(),
		ClipboardSyncSupported: clipboardSyncSupported(),
		AudioSyncSupported:     audioSyncSupported(),
	}
}

// RecentLogs returns up to limit recent operational logs (newest first).
func (a *Agent) RecentLogs(limit int) []LogEntry {
	return a.telemetry.recentLogs(limit)
}
