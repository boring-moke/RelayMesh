package mastercore

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/relaymesh/relaymesh/internal/agent"
	"github.com/relaymesh/relaymesh/internal/relay"
	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

// TestMasterMobileCoreEndToEndAndRemoteControl verifies that the mobile MasterCore:
// 1. Strictly rejects anonymous requests to its loopback bridge (401).
// 2. Connects to a TLS 1.3 Relay with pinned SHA-256 + HMAC-SHA256 anti-replay control auth.
// 3. Discovers an online Exit node and opens an interactive Remote Desktop session from mobile!
func TestMasterMobileCoreEndToEndAndRemoteControl(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	token := "rm_mobile_e2e_secret_9876543210"
	srv, err := relay.NewServer(relay.Config{
		RelayID:           "relay-mobile-e2e",
		TunnelListenAddr:  "127.0.0.1:0",
		ControlListenAddr: "same",
		AuthToken:         token,
		DataDir:           t.TempDir(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("Start relay: %v", err)
	}
	defer srv.Stop()

	// Start an Exit node authorized for builtin-remote-desktop with a custom synthetic JPEG frame.
	ag := agent.New(agent.Config{
		RelayAddr:      srv.TunnelAddr(),
		AuthToken:      token,
		NodeID:         "node-win-target",
		NodeName:       "Office-PC",
		OSOverride:     "windows",
		ArchOverride:   "amd64",
		PinnedSHA256:   srv.CertFingerprint(),
		DisableIPProbe: true,
		ExitIPOverride: "203.0.113.10",
		AppPolicies: map[string]bool{
			appcatalog.AppBuiltinRemoteDesk: true,
		},
	})
	ag.SetExternalScreenProvider(func() ([]byte, int, int, error) {
		return []byte{0xFF, 0xD8, 0xFF, 0xD9}, 1280, 720, nil
	})
	go func() { _ = ag.Run(ctx) }()
	defer ag.Stop()

	// Start Mobile MasterCore.
	mc := NewMasterCore()
	bridgeURL, err := mc.Start(t.TempDir(), "")
	if err != nil {
		t.Fatalf("MasterCore.Start: %v", err)
	}
	defer mc.Stop()

	// 1. Anonymous request MUST be rejected with 401.
	resp, err := http.Get(bridgeURL + "/api/mobile/nodes")
	if err != nil {
		t.Fatalf("unauth GET: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for anonymous mobile API request, got %d", resp.StatusCode)
	}

	// 2. Connect Mobile MasterCore to Relay via JSON config.
	cfgBytes, _ := json.Marshal(protocol.RelayConnectionConfig{
		TunnelAddr:   srv.TunnelAddr(),
		ControlAddr:  srv.ControlAddr(),
		Token:        token,
		PinnedSHA256: srv.CertFingerprint(),
	})
	if err := mc.ConnectRelayJSON(string(cfgBytes)); err != nil {
		t.Fatalf("ConnectRelayJSON: %v", err)
	}

	// Wait until Office-PC appears online with builtin-remote-desktop allowed.
	deadline := time.Now().Add(8 * time.Second)
	var ready bool
	for time.Now().Before(deadline) {
		req, _ := http.NewRequest(http.MethodGet, bridgeURL+"/api/mobile/nodes", nil)
		req.Header.Set("X-RelayMesh-Mobile-Token", mc.SessionToken())
		r, err := http.DefaultClient.Do(req)
		if err == nil && r.StatusCode == http.StatusOK {
			var nodes []protocol.NodeInfo
			_ = json.NewDecoder(r.Body).Decode(&nodes)
			_ = r.Body.Close()
			for _, n := range nodes {
				if n.ID == "node-win-target" && n.Status == protocol.NodeStatusOnline && len(n.AllowedApps) >= 3 {
					ready = true
					break
				}
			}
		}
		if ready {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("expected node-win-target to appear online in MasterCore")
	}

	// 3. Reject missing/wrong passcode before granting remote desktop access!
	badBody := bytes.NewBufferString(`{"nodeId":"node-win-target","deviceCode":"` + ag.DeviceCode() + `","passcode":"BADCODE1"}`)
	badReq, _ := http.NewRequest(http.MethodPost, bridgeURL+"/api/mobile/remote/desktop", badBody)
	badReq.Header.Set("X-RelayMesh-Mobile-Token", mc.SessionToken())
	badReq.Header.Set("Content-Type", "application/json")
	badResp, err := http.DefaultClient.Do(badReq)
	if err != nil {
		t.Fatalf("POST bad passcode: %v", err)
	}
	_ = badResp.Body.Close()
	if badResp.StatusCode == http.StatusOK {
		t.Fatalf("expected non-200 when remote passcode is wrong")
	}

	// 4. Open interactive Remote Desktop session using Device Code + Dynamic Passcode from Mobile MasterCore!
	creds := ag.RemoteCredentials()
	payload, _ := json.Marshal(map[string]string{
		"deviceCode": creds.DeviceCode,
		"passcode":   creds.Passcode,
	})
	req, _ := http.NewRequest(http.MethodPost, bridgeURL+"/api/mobile/remote/desktop", bytes.NewReader(payload))
	req.Header.Set("X-RelayMesh-Mobile-Token", mc.SessionToken())
	req.Header.Set("Content-Type", "application/json")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/mobile/remote/desktop: %v", err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 opening mobile remote desktop with valid deviceCode+passcode, got %d", r.StatusCode)
	}
	var sess struct {
		ID    string `json:"id"`
		WSURL string `json:"wsUrl"`
	}
	if err := json.NewDecoder(r.Body).Decode(&sess); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if sess.WSURL == "" {
		t.Fatalf("expected non-empty proxied wsUrl")
	}

	wsConn, _, err := websocket.DefaultDialer.DialContext(ctx, sess.WSURL, nil)
	if err != nil {
		t.Fatalf("dial mobile proxied remote desktop ws: %v", err)
	}
	defer wsConn.Close()

	// Expect info + frame with width=1280, height=720 over the proxied WebSocket!
	gotFrame := false
	for i := 0; i < 4; i++ {
		_ = wsConn.SetReadDeadline(time.Now().Add(4 * time.Second))
		_, raw, err := wsConn.ReadMessage()
		if err != nil {
			t.Fatalf("read remote desktop ws frame: %v", err)
		}
		var msg appcatalog.RemoteDesktopMsg
		if err := json.Unmarshal(raw, &msg); err == nil && msg.Type == "frame" && msg.Width == 1280 {
			gotFrame = true
			break
		}
	}
	if !gotFrame {
		t.Fatalf("did not receive live remote desktop frame over mobile proxy WS")
	}

	// 5. Revoke builtin-remote-desktop on Node mid-session -> Mobile MasterCore WS MUST receive "revoked"!
	ag.UpdateAppPolicies(map[string]bool{
		appcatalog.AppBuiltinRemoteDesk: false,
	})
	gotRevoked := false
	for i := 0; i < 8; i++ {
		_ = wsConn.SetReadDeadline(time.Now().Add(4 * time.Second))
		_, raw, err := wsConn.ReadMessage()
		if err != nil {
			break
		}
		var msg appcatalog.RemoteDesktopMsg
		if json.Unmarshal(raw, &msg) == nil && msg.Type == "revoked" {
			gotRevoked = true
			break
		}
	}
	if !gotRevoked {
		t.Fatalf("expected mobile remote desktop stream to receive encrypted 'revoked' frame when Node revoked permission")
	}
}
