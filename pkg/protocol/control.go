package protocol

import "github.com/relaymesh/relaymesh/pkg/appcatalog"

// NodeStatus enumerates remote exit node availability states.
const (
	NodeStatusOnline   = "online"
	NodeStatusOffline  = "offline"
	NodeStatusDegraded = "degraded"
)

// Relay connection lifecycle states surfaced cleanly to the UI.
const (
	ConnStateDisconnected = "disconnected"
	ConnStateConnecting   = "connecting"
	ConnStateConnected    = "connected"
	ConnStateReconnecting = "reconnecting"
)

// Control message types exchanged over Relay <-> Local Control WebSocket (TLS 1.3 WSS).
const (
	CtrlMsgSnapshot     = "snapshot"
	CtrlMsgNodeUpsert   = "node_upsert"
	CtrlMsgNodeRemove   = "node_remove"
	CtrlMsgMetricsBatch = "node_metrics_batch"
	CtrlMsgPing         = "ping"
	CtrlMsgPong         = "pong"
	CtrlMsgCommand      = "command"
	CtrlMsgCommandAck   = "command_ack"
	CtrlMsgCatalogSync  = "catalog_sync"
)

// RelayConnectionConfig stores production Relay connection and TLS pinning parameters.
type RelayConnectionConfig struct {
	TunnelAddr         string `json:"tunnelAddr"`
	ControlAddr        string `json:"controlAddr"`
	Token              string `json:"token"`
	PinnedSHA256       string `json:"pinnedSha256,omitempty"`
	InsecureSkipVerify bool   `json:"insecureSkipVerify,omitempty"`
}

// NodeInfo represents the live state of a real remote exit computer and its local channel binding.
type NodeInfo struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Alias              string   `json:"alias"`
	Group              string   `json:"group"`
	Tags               []string `json:"tags"`
	Status             string   `json:"status"`
	ExitIP             string   `json:"exitIp"`
	Country            string   `json:"country"`
	City               string   `json:"city"`
	ISP                string   `json:"isp"`
	OS                 string   `json:"os"`
	Arch               string   `json:"arch"`
	AgentVersion       string   `json:"agentVersion,omitempty"`
	Hostname           string          `json:"hostname"`
	DeviceCode         string          `json:"deviceCode,omitempty"`
	RelayID            string          `json:"relayId"`
	RTTMs              int64    `json:"rttMs"`
	TxBytes            int64    `json:"txBytes"`
	RxBytes            int64    `json:"rxBytes"`
	TxBps              int64    `json:"txBps"`
	RxBps              int64    `json:"rxBps"`
	ActiveStreams      int32    `json:"activeStreams"`
	TotalStreams       int64    `json:"totalStreams"`
	ConnectedAt        int64    `json:"connectedAt"`
	LastHeartbeat      int64    `json:"lastHeartbeat"`
	LocalPort          int      `json:"localPort"`
	KillSwitch         bool     `json:"killSwitch"`
	BandwidthLimitKbps int64    `json:"bandwidthLimitKbps"`
	Notes              string   `json:"notes"`
	BoundInstances     int             `json:"boundInstances"`
	AllowedApps        []string        `json:"allowedApps,omitempty"`
	AppPolicies        map[string]bool `json:"appPolicies,omitempty"`
	HistoryRx          []int64         `json:"historyRx,omitempty"`
	HistoryTx          []int64         `json:"historyTx,omitempty"`
}

// NodeMetricsDelta carries compact periodic telemetry for up to 1,000+ nodes.
type NodeMetricsDelta struct {
	ID            string `json:"id"`
	Status        string `json:"status,omitempty"`
	ExitIP        string `json:"exitIp,omitempty"`
	RTTMs         int64  `json:"rttMs"`
	TxBytes       int64  `json:"txBytes"`
	RxBytes       int64  `json:"rxBytes"`
	TxBps         int64  `json:"txBps"`
	RxBps         int64  `json:"rxBps"`
	ActiveStreams int32  `json:"activeStreams"`
	TotalStreams  int64  `json:"totalStreams"`
	LastHeartbeat int64  `json:"lastHeartbeat"`
}

// ClusterStats summarizes the global health of the relay network and local gateway.
type ClusterStats struct {
	TotalNodes         int    `json:"totalNodes"`
	OnlineNodes        int    `json:"onlineNodes"`
	OfflineNodes       int    `json:"offlineNodes"`
	TotalActiveStreams int64  `json:"totalActiveStreams"`
	TotalTxBps         int64  `json:"totalTxBps"`
	TotalRxBps         int64  `json:"totalRxBps"`
	TotalTxBytes       int64  `json:"totalTxBytes"`
	TotalRxBytes       int64  `json:"totalRxBytes"`
	AvgRTTMs           int64  `json:"avgRttMs"`
	RelayConnected     bool   `json:"relayConnected"`
	ConnectionState    string `json:"connectionState"`
	LastError          string `json:"lastError,omitempty"`
	RelayAddr          string `json:"relayAddr"`
	RelayControlAddr   string `json:"relayControlAddr"`
	RelayID            string `json:"relayId"`
	CertFingerprint    string `json:"certFingerprint,omitempty"`
	TLSMode            string `json:"tlsMode,omitempty"` // "pinned" | "system-ca" | "insecure"
	UnifiedProxyPort   int    `json:"unifiedProxyPort"`
	ExtensionAPIPort   int    `json:"extensionApiPort"`
	GlobalKillSwitch   bool   `json:"globalKillSwitch"`
	RunningApps        int    `json:"runningApps"`
	UptimeSec          int64  `json:"uptimeSec"`
	Version            string `json:"version,omitempty"`
}

// ControlMessage is the WebSocket envelope for control-plane updates.
type ControlMessage struct {
	Type         string             `json:"type"`
	Timestamp    int64              `json:"timestamp"`
	Nodes        []NodeInfo         `json:"nodes,omitempty"`
	Node         *NodeInfo          `json:"node,omitempty"`
	NodeID       string             `json:"nodeId,omitempty"`
	Metrics      []NodeMetricsDelta `json:"metrics,omitempty"`
	ClusterStats *ClusterStats               `json:"clusterStats,omitempty"`
	Catalog      *appcatalog.CatalogSnapshot `json:"catalog,omitempty"`
	Command      string                      `json:"command,omitempty"`
	Payload      map[string]any     `json:"payload,omitempty"`
	Error        string             `json:"error,omitempty"`
}

// StreamLogEntry records a proxied connection traversing a specific remote channel.
type StreamLogEntry struct {
	StreamID   uint64 `json:"streamId"`
	NodeID     string `json:"nodeId"`
	TargetHost string `json:"targetHost"`
	TargetPort uint16 `json:"targetPort"`
	Protocol   string `json:"protocol"` // "SOCKS5h", "HTTP-CONNECT", "HTTP"
	Status     string `json:"status"`   // "active", "closed", "blocked", "error"
	DialMs     int64  `json:"dialMs"`
	TxBytes    int64  `json:"txBytes"`
	RxBytes    int64  `json:"rxBytes"`
	StartedAt  int64  `json:"startedAt"`
	DurationMs int64  `json:"durationMs"`
	Error      string `json:"error,omitempty"`
}

// ChannelConfigUpdate updates mutable local properties of a remote node's channel.
type ChannelConfigUpdate struct {
	NodeID             string   `json:"nodeId"`
	Alias              *string  `json:"alias,omitempty"`
	Group              *string  `json:"group,omitempty"`
	Tags               []string `json:"tags,omitempty"`
	Notes              *string  `json:"notes,omitempty"`
	KillSwitch         *bool    `json:"killSwitch,omitempty"`
	BandwidthLimitKbps *int64   `json:"bandwidthLimitKbps,omitempty"`
	LocalPort          *int     `json:"localPort,omitempty"`
}
