package protocol

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
)

// HandshakeReq is sent immediately after TLS 1.3 connection establishment before Yamux begins.
// v2 uses HMAC-SHA256 anti-replay authentication (Timestamp + Nonce + AuthProof) so the raw
// cluster secret is never transmitted over the wire.
type HandshakeReq struct {
	Magic        string          `json:"magic"`
	Version      string          `json:"version"`
	Role         string          `json:"role"`                // "agent" or "client"
	Timestamp    int64           `json:"timestamp"`           // Unix seconds
	Nonce        string          `json:"nonce"`               // >= 16-char cryptographic nonce
	AuthProof    string          `json:"authProof"`           // HMAC-SHA256 hex proof
	NodeID       string          `json:"nodeId,omitempty"`    // unique agent ID
	NodeName     string          `json:"nodeName,omitempty"`  // display name
	Region       string          `json:"region,omitempty"`    // region / group tag
	Tags         []string        `json:"tags,omitempty"`
	OS           string          `json:"os,omitempty"`
	Arch         string          `json:"arch,omitempty"`
	AgentVersion string          `json:"agentVersion,omitempty"`
	Hostname     string          `json:"hostname,omitempty"`
	ExitIP       string          `json:"exitIp,omitempty"`
	DeviceCode   string          `json:"deviceCode,omitempty"`
	ClientID     string          `json:"clientId,omitempty"`
	AllowedApps  []string        `json:"allowedApps,omitempty"`
	AppPolicies  map[string]bool `json:"appPolicies,omitempty"`
}

// Identity returns the stable identity bound into the HMAC authentication proof.
func (r *HandshakeReq) Identity() string {
	if r.Role == RoleAgent {
		return r.NodeID
	}
	return r.ClientID
}

// HandshakeResp confirms tunnel registration.
type HandshakeResp struct {
	OK              bool                        `json:"ok"`
	Error           string                      `json:"error,omitempty"`
	AssignedID      string                      `json:"assignedId,omitempty"`
	RelayID         string                      `json:"relayId,omitempty"`
	CertFingerprint string                      `json:"certFingerprint,omitempty"`
	ServerTime      int64                       `json:"serverTime"`
	AppCatalog      *appcatalog.CatalogSnapshot `json:"appCatalog,omitempty"`
}

// AgentMetaUpdate is sent over a StreamKindMetaUpdate stream when a remote PC's exit IP or app consent changes.
type AgentMetaUpdate struct {
	ExitIP      string          `json:"exitIp,omitempty"`
	Country     string          `json:"country,omitempty"`
	City        string          `json:"city,omitempty"`
	ISP         string          `json:"isp,omitempty"`
	DeviceCode  string          `json:"deviceCode,omitempty"`
	AllowedApps []string        `json:"allowedApps,omitempty"`
	AppPolicies map[string]bool `json:"appPolicies,omitempty"`
}

// StreamOpenReq is written at the beginning of every Yamux logical stream.
type StreamOpenReq struct {
	Version      uint8
	Kind         uint8
	TargetNodeID string
	AddrType     uint8
	Host         string
	Port         uint16
	StreamID     uint64
	TimeoutMs    uint32
}

// StreamOpenResp is returned by Relay/Agent before raw payload passthrough starts.
type StreamOpenResp struct {
	Status        uint8
	DialLatencyMs uint32
	BoundAddr     string
	ErrMsg        string
}

// WriteJSONFrame writes a length-prefixed JSON frame.
func WriteJSONFrame(w io.Writer, v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshal frame: %w", err)
	}
	if len(payload) > MaxHandshakeBytes {
		return errors.New("frame exceeds maximum size")
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(payload)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err = w.Write(payload)
	return err
}

// ReadJSONFrame reads a length-prefixed JSON frame.
func ReadJSONFrame(r io.Reader, out any) error {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 || n > MaxHandshakeBytes {
		return fmt.Errorf("invalid frame length: %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return err
	}
	return json.Unmarshal(buf, out)
}

// WriteStreamOpenReq serializes a compact binary stream header for minimal overhead.
func WriteStreamOpenReq(w io.Writer, req *StreamOpenReq) error {
	nodeBytes := []byte(req.TargetNodeID)
	hostBytes := []byte(req.Host)
	if len(nodeBytes) > 255 || len(hostBytes) > 512 {
		return errors.New("stream open field too long")
	}
	totalLen := 1 + 1 + 1 + len(nodeBytes) + 1 + 2 + len(hostBytes) + 2 + 8 + 4
	buf := make([]byte, 0, totalLen)
	v := req.Version
	if v == 0 {
		v = WireVersion
	}
	buf = append(buf, v, req.Kind, uint8(len(nodeBytes)))
	buf = append(buf, nodeBytes...)
	buf = append(buf, req.AddrType)
	buf = binary.BigEndian.AppendUint16(buf, uint16(len(hostBytes)))
	buf = append(buf, hostBytes...)
	buf = binary.BigEndian.AppendUint16(buf, req.Port)
	buf = binary.BigEndian.AppendUint64(buf, req.StreamID)
	buf = binary.BigEndian.AppendUint32(buf, req.TimeoutMs)
	_, err := w.Write(buf)
	return err
}

// ReadStreamOpenReq parses a compact binary stream header.
func ReadStreamOpenReq(r io.Reader) (*StreamOpenReq, error) {
	var head [3]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	if head[0] != WireVersion {
		return nil, fmt.Errorf("unsupported wire version %d", head[0])
	}
	nodeLen := int(head[2])
	nodeBuf := make([]byte, nodeLen)
	if nodeLen > 0 {
		if _, err := io.ReadFull(r, nodeBuf); err != nil {
			return nil, err
		}
	}
	var hostMeta [3]byte
	if _, err := io.ReadFull(r, hostMeta[:]); err != nil {
		return nil, err
	}
	addrType := hostMeta[0]
	hostLen := int(binary.BigEndian.Uint16(hostMeta[1:3]))
	if hostLen > 512 {
		return nil, fmt.Errorf("host length %d exceeds limit", hostLen)
	}
	hostBuf := make([]byte, hostLen)
	if hostLen > 0 {
		if _, err := io.ReadFull(r, hostBuf); err != nil {
			return nil, err
		}
	}
	var tail [14]byte
	if _, err := io.ReadFull(r, tail[:]); err != nil {
		return nil, err
	}
	return &StreamOpenReq{
		Version:      head[0],
		Kind:         head[1],
		TargetNodeID: string(nodeBuf),
		AddrType:     addrType,
		Host:         string(hostBuf),
		Port:         binary.BigEndian.Uint16(tail[0:2]),
		StreamID:     binary.BigEndian.Uint64(tail[2:10]),
		TimeoutMs:    binary.BigEndian.Uint32(tail[10:14]),
	}, nil
}

// WriteStreamOpenResp writes a compact binary stream response.
func WriteStreamOpenResp(w io.Writer, resp *StreamOpenResp) error {
	boundBytes := []byte(resp.BoundAddr)
	errBytes := []byte(resp.ErrMsg)
	if len(boundBytes) > 255 {
		boundBytes = boundBytes[:255]
	}
	if len(errBytes) > 512 {
		errBytes = errBytes[:512]
	}
	buf := make([]byte, 0, 1+4+1+len(boundBytes)+2+len(errBytes))
	buf = append(buf, resp.Status)
	buf = binary.BigEndian.AppendUint32(buf, resp.DialLatencyMs)
	buf = append(buf, uint8(len(boundBytes)))
	buf = append(buf, boundBytes...)
	buf = binary.BigEndian.AppendUint16(buf, uint16(len(errBytes)))
	buf = append(buf, errBytes...)
	_, err := w.Write(buf)
	return err
}

// ReadStreamOpenResp reads a compact binary stream response.
func ReadStreamOpenResp(r io.Reader) (*StreamOpenResp, error) {
	var head [6]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	status := head[0]
	dialMs := binary.BigEndian.Uint32(head[1:5])
	boundLen := int(head[5])
	boundBuf := make([]byte, boundLen)
	if boundLen > 0 {
		if _, err := io.ReadFull(r, boundBuf); err != nil {
			return nil, err
		}
	}
	var errLenBuf [2]byte
	if _, err := io.ReadFull(r, errLenBuf[:]); err != nil {
		return nil, err
	}
	errLen := int(binary.BigEndian.Uint16(errLenBuf[:]))
	if errLen > 1024 {
		return nil, fmt.Errorf("error message too long: %d", errLen)
	}
	errBuf := make([]byte, errLen)
	if errLen > 0 {
		if _, err := io.ReadFull(r, errBuf); err != nil {
			return nil, err
		}
	}
	return &StreamOpenResp{
		Status:        status,
		DialLatencyMs: dialMs,
		BoundAddr:     string(boundBuf),
		ErrMsg:        string(errBuf),
	}, nil
}
