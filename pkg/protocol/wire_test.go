package protocol

import (
	"bytes"
	"testing"
)

func TestStreamOpenRoundTrip(t *testing.T) {
	req := &StreamOpenReq{
		Version:      WireVersion,
		Kind:         StreamKindTCP,
		TargetNodeID: "node-tokyo-042",
		AddrType:     AddrTypeDomain,
		Host:         "api.example.com",
		Port:         443,
		StreamID:     987654321,
		TimeoutMs:    15000,
	}
	var buf bytes.Buffer
	if err := WriteStreamOpenReq(&buf, req); err != nil {
		t.Fatalf("WriteStreamOpenReq: %v", err)
	}
	got, err := ReadStreamOpenReq(&buf)
	if err != nil {
		t.Fatalf("ReadStreamOpenReq: %v", err)
	}
	if *got != *req {
		t.Fatalf("mismatch: got %+v want %+v", *got, *req)
	}

	resp := &StreamOpenResp{
		Status:        StatusOK,
		DialLatencyMs: 37,
		BoundAddr:     "203.0.113.10:54321",
		ErrMsg:        "",
	}
	buf.Reset()
	if err := WriteStreamOpenResp(&buf, resp); err != nil {
		t.Fatalf("WriteStreamOpenResp: %v", err)
	}
	gotResp, err := ReadStreamOpenResp(&buf)
	if err != nil {
		t.Fatalf("ReadStreamOpenResp: %v", err)
	}
	if *gotResp != *resp {
		t.Fatalf("resp mismatch: got %+v want %+v", *gotResp, *resp)
	}
}

func TestJSONFrameRoundTrip(t *testing.T) {
	in := HandshakeReq{
		Magic:        MagicString,
		Version:      ProtocolVersion,
		Role:         RoleAgent,
		Timestamp:    1796650000,
		Nonce:        "0123456789abcdef0123456789abcdef",
		AuthProof:    "deadbeef",
		NodeID:       "node-001",
		NodeName:     "Tokyo Node #1",
		AgentVersion: "2.0.0",
		Tags:         []string{"jp", "prod"},
	}
	var buf bytes.Buffer
	if err := WriteJSONFrame(&buf, in); err != nil {
		t.Fatalf("WriteJSONFrame: %v", err)
	}
	var out HandshakeReq
	if err := ReadJSONFrame(&buf, &out); err != nil {
		t.Fatalf("ReadJSONFrame: %v", err)
	}
	if out.NodeID != in.NodeID || out.AuthProof != in.AuthProof || out.Nonce != in.Nonce || len(out.Tags) != 2 {
		t.Fatalf("frame mismatch: %+v", out)
	}
}
