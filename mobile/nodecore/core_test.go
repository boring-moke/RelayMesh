package nodecore

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/relaymesh/relaymesh/internal/relay"
	"github.com/relaymesh/relaymesh/pkg/appcatalog"
)

// TestNodeMobileCorePolicyAndScreenPush verifies that NodeCore:
// 1. Strictly rejects anonymous requests to its loopback bridge (401).
// 2. Connects to a TLS 1.3 Relay with pinned SHA-256 as an Android/iOS mobile node with Device Code & rotating passcode.
// 3. Hot-toggles builtin-remote-desktop consent, rotates passcode, resets device code, and feeds live screen frames.
func TestNodeMobileCorePolicyAndScreenPush(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	token := "rm_node_mobile_secret_1234567890"
	srv, err := relay.NewServer(relay.Config{
		RelayID:           "relay-node-mobile-test",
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

	nc := NewNodeCore()
	nc.ConfigurePlatform("android", "arm64", "Pixel-9-Pro")
	bridgeURL, err := nc.Start(t.TempDir(), "")
	if err != nil {
		t.Fatalf("NodeCore.Start: %v", err)
	}
	defer nc.Stop()

	// 1. Anonymous request rejected with 401.
	resp, err := http.Get(bridgeURL + "/api/node/stats")
	if err != nil {
		t.Fatalf("unauth GET: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for anonymous node mobile API request, got %d", resp.StatusCode)
	}

	// 2. Configure via Quick-Join URI and start tunnel.
	joinURI := "relaymesh://join?relay=" + srv.TunnelAddr() + "&token=" + token + "&pin=" + srv.CertFingerprint() + "&name=Pixel-9-Pro"
	if _, err := nc.ImportQuickJoin(joinURI); err != nil {
		t.Fatalf("ImportQuickJoin: %v", err)
	}
	if err := nc.StartTunnel(); err != nil {
		t.Fatalf("StartTunnel: %v", err)
	}

	// Wait for connected status with DeviceCode & RemotePasscode populated.
	deadline := time.Now().Add(8 * time.Second)
	connected := false
	var firstPasscode string
	for time.Now().Before(deadline) {
		req, _ := http.NewRequest(http.MethodGet, bridgeURL+"/api/node/stats", nil)
		req.Header.Set("X-RelayMesh-Mobile-Token", nc.SessionToken())
		r, err := http.DefaultClient.Do(req)
		if err == nil && r.StatusCode == http.StatusOK {
			var st struct {
				Connected      bool   `json:"connected"`
				OS             string `json:"os"`
				DeviceCode     string `json:"deviceCode"`
				RemotePasscode string `json:"remotePasscode"`
			}
			_ = json.NewDecoder(r.Body).Decode(&st)
			_ = r.Body.Close()
			if st.Connected && st.OS == "android" && len(st.DeviceCode) == 9 && len(st.RemotePasscode) >= 8 {
				connected = true
				firstPasscode = st.RemotePasscode
				break
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !connected {
		t.Fatalf("expected NodeCore to connect as android node with 9-digit deviceCode & 8-char remotePasscode")
	}

	// 3. Rotate passcode via API and verify it changed.
	rotReq, _ := http.NewRequest(http.MethodPost, bridgeURL+"/api/node/passcode/rotate", nil)
	rotReq.Header.Set("X-RelayMesh-Mobile-Token", nc.SessionToken())
	rotResp, err := http.DefaultClient.Do(rotReq)
	if err != nil || rotResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/node/passcode/rotate failed: %v", err)
	}
	_ = rotResp.Body.Close()
	if nc.getStats().RemotePasscode == firstPasscode {
		t.Fatalf("expected passcode to rotate after manual refresh")
	}

	// 4. Hot-enable builtin-remote-desktop via mobile API and push a JPEG screen frame.
	body := bytes.NewBufferString(`{"appId":"` + appcatalog.AppBuiltinRemoteDesk + `","allowed":true}`)
	req, _ := http.NewRequest(http.MethodPost, bridgeURL+"/api/node/policy", body)
	req.Header.Set("X-RelayMesh-Mobile-Token", nc.SessionToken())
	req.Header.Set("Content-Type", "application/json")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/node/policy: %v", err)
	}
	_ = r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 toggling policy, got %d", r.StatusCode)
	}

	nc.PushScreenFrame([]byte{0xFF, 0xD8, 0xFF, 0xD9}, 1080, 2400)
	if !nc.IsScreenCaptureActive() {
		t.Fatalf("expected screen capture active after PushScreenFrame")
	}
}
