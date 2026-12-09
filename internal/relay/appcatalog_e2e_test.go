package relay_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/relaymesh/relaymesh/internal/agent"
	"github.com/relaymesh/relaymesh/internal/localcore"
	"github.com/relaymesh/relaymesh/internal/relay"
	"github.com/relaymesh/relaymesh/pkg/appcatalog"
)

// TestAppCatalogPluginSyncAndExitConsentE2E verifies the full Master -> Relay -> Exit -> Master loop:
//  1. Master registers built-in apps (remote-desktop & remote-shell separate!) + a custom TCP plugin to Relay.
//  2. Exit receives live catalog sync over Yamux.
//  3. Exit strictly DENIES remote-desktop, remote-shell, and custom plugin by default.
//  4. Exit hot-reloads AppPolicies enabling ONLY custom plugin + remote-desktop (keeping remote-shell denied!).
//  5. Master opens TCP AppTunnel to custom plugin and verifies real bidirectional echo data.
//  6. Master confirms remote-shell is STILL denied independently, then enables it and receives "ready".
func TestAppCatalogPluginSyncAndExitConsentE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// 1. Start a local loopback TCP echo server simulating a custom local service on the Exit PC.
	echoLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen echo: %v", err)
	}
	defer echoLn.Close()
	echoPort := echoLn.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			c, err := echoLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()

	// 2. Start Cloud Relay Server (single-port full TLS 1.3 multiplexing).
	token := "e2e_catalog_secret_token_2026"
	srv, err := relay.NewServer(relay.Config{
		RelayID:           "relay-e2e-catalog",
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

	relayAddr := srv.TunnelAddr()
	fp := srv.CertFingerprint()

	// 3. Start Node Service Agent (default safe policy: remote-desktop=OFF, remote-shell=OFF).
	ag := agent.New(agent.Config{
		RelayAddr:      relayAddr,
		AuthToken:      token,
		NodeID:         "node-e2e-exit-01",
		NodeName:       "E2E-Exit-PC",
		PinnedSHA256:   fp,
		DisableIPProbe: true,
		ExitIPOverride: "203.0.113.88",
	})
	agDone := make(chan struct{})
	go func() {
		defer close(agDone)
		_ = ag.Run(ctx)
	}()
	defer func() {
		ag.Stop()
		<-agDone
	}()

	// 4. Start Master LocalCore Engine connected to Relay.
	eng, err := localcore.NewEngine(localcore.Config{
		DataDir:          t.TempDir(),
		UnifiedProxyPort: 0,
		RelayTunnelAddr:  relayAddr,
		RelayControlAddr: relayAddr,
		AuthToken:        token,
		PinnedCertSHA256: fp,
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	if err := eng.Start(ctx); err != nil {
		t.Fatalf("Start engine: %v", err)
	}
	defer eng.Stop()

	// Wait until Master sees the online Exit node.
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if n, err := eng.GetNode("node-e2e-exit-01"); err == nil && n.Status == "online" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if n, err := eng.GetNode("node-e2e-exit-01"); err != nil || n.Status != "online" {
		t.Fatalf("exit node did not come online on master: err=%v node=%+v", err, n)
	}

	// 5. Master registers a custom Plugin App targeting the Exit PC's loopback echoPort and syncs to Relay!
	catState, err := eng.UpsertCatalogApp(appcatalog.AppService{
		ID:             "plugin-local-echo",
		Name:           "测试本地回环插件",
		Description:    "E2E plugin tunnel verification",
		Category:       "custom",
		Icon:           "plug",
		Version:        "1.0.0",
		Enabled:        true,
		DefaultAllowed: false,
		RiskLevel:      appcatalog.RiskHigh,
		AccessMode:     appcatalog.AccessModeLoopbackTunnel,
		TargetHost:     "127.0.0.1",
		TargetPort:     echoPort,
		AllowedPorts:   []int{echoPort},
		ProtocolHint:   "tcp",
	})
	if err != nil {
		t.Fatalf("UpsertCatalogApp failed: %v", err)
	}
	if !catState.RelaySynced {
		if _, err := eng.SyncCatalogToRelay(); err != nil {
			t.Fatalf("SyncCatalogToRelay failed: %v", err)
		}
	}

	// Wait for Exit Agent to receive the live StreamKindCatalogSync with "plugin-local-echo".
	hasPlugin := false
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, a := range ag.AppCatalogSnapshot().Apps {
			if a.ID == "plugin-local-echo" {
				hasPlugin = true
				break
			}
		}
		if hasPlugin {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !hasPlugin {
		t.Fatal("exit agent did not receive live StreamKindCatalogSync for plugin-local-echo")
	}

	// 6. Verify ZERO-TRUST default deny: plugin, remote-desktop, and remote-shell MUST all be denied!
	creds := ag.RemoteCredentials()
	if len(creds.DeviceCode) != 9 || len(creds.Passcode) < 8 {
		t.Fatalf("expected 9-digit deviceCode and 8-char passcode, got %+v", creds)
	}
	if _, err := eng.OpenAppTunnel("node-e2e-exit-01", "plugin-local-echo", echoPort); err == nil {
		t.Fatal("expected unauthorized plugin-local-echo to be denied")
	}
	if _, err := eng.OpenRemoteDesktopSession("node-e2e-exit-01", creds.DeviceCode, creds.Passcode); err == nil {
		t.Fatal("expected unauthorized builtin-remote-desktop to be denied")
	}
	if _, err := eng.OpenRemoteShellSession("node-e2e-exit-01", creds.DeviceCode, creds.Passcode); err == nil {
		t.Fatal("expected unauthorized builtin-remote-shell to be denied")
	}

	// 7. Node hot-reloads consent: allow ONLY plugin-local-echo and builtin-remote-desktop (keep remote-shell DENIED!).
	ag.UpdateAppPolicies(map[string]bool{
		"plugin-local-echo":             true,
		appcatalog.AppBuiltinRemoteDesk: true,
		appcatalog.AppBuiltinRemoteCmd:  false,
	})

	// Wait for Master to see updated consent via Relay MetaUpdate -> WS node_upsert!
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		n, err := eng.GetNode("node-e2e-exit-01")
		if err == nil && n.AppPolicies != nil && n.AppPolicies["plugin-local-echo"] && n.AppPolicies[appcatalog.AppBuiltinRemoteDesk] {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	// 8. Verify Remote Shell STILL stays denied independently, and wrong passcode is rejected on Remote Desktop!
	if _, err := eng.OpenRemoteShellSession("node-e2e-exit-01", creds.DeviceCode, creds.Passcode); err == nil {
		t.Fatal("expected builtin-remote-shell to remain denied when only remote-desktop & plugin were enabled")
	}
	if _, err := eng.OpenRemoteDesktopSession(creds.DeviceCode, creds.DeviceCode, "WRONG999"); err == nil {
		t.Fatal("expected wrong dynamic passcode to be rejected by Node challenge-response")
	}

	// 9. Master opens AppTunnel for plugin-local-echo and verifies REAL end-to-end TCP echo data!
	tun, err := eng.OpenAppTunnel("node-e2e-exit-01", "plugin-local-echo", echoPort)
	if err != nil {
		t.Fatalf("OpenAppTunnel(plugin-local-echo) failed: %v", err)
	}
	defer eng.CloseAppTunnel(tun.ID)

	conn, err := net.DialTimeout("tcp", tun.LocalAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial local app tunnel %s: %v", tun.LocalAddr, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	msg := "RelayMesh-Plugin-AppTunnel-OK!"
	if _, err := conn.Write([]byte(msg)); err != nil {
		t.Fatalf("write tunnel: %v", err)
	}
	buf := make([]byte, len(msg))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read echoed tunnel bytes: %v", err)
	}
	if string(buf) != msg {
		t.Fatalf("echo mismatch: got %q want %q", string(buf), msg)
	}

	// 10. Authorize Remote Shell + set mandatory after_session passcode policy, connect BY DEVICE CODE,
	//     verify live session works, then REVOKE permission mid-session and confirm encrypted "revoked" teardown + passcode rotation!
	ag.UpdatePasscodePolicy(appcatalog.PasscodePolicyAfterSession)
	ag.UpdateAppPolicies(map[string]bool{
		"plugin-local-echo":             true,
		appcatalog.AppBuiltinRemoteDesk: true,
		appcatalog.AppBuiltinRemoteCmd:  true,
	})
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		n, err := eng.GetNode("node-e2e-exit-01")
		if err == nil && n.AppPolicies != nil && n.AppPolicies[appcatalog.AppBuiltinRemoteCmd] && n.DeviceCode == creds.DeviceCode {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	beforePass := ag.RemoteCredentials().Passcode
	shellSess, err := eng.OpenRemoteShellSession(creds.DeviceCode, creds.DeviceCode, beforePass)
	if err != nil {
		t.Fatalf("OpenRemoteShellSession by device code failed: %v", err)
	}
	if shellSess.WSURL == "" {
		t.Fatal("expected non-empty WSURL for remote shell session")
	}

	wsConn, _, err := websocket.DefaultDialer.DialContext(ctx, shellSess.WSURL, nil)
	if err != nil {
		t.Fatalf("dial remote shell WS: %v", err)
	}
	defer wsConn.Close()

	// Wait for "ready" frame from Node shell.
	_ = wsConn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, rawReady, err := wsConn.ReadMessage()
	if err != nil {
		t.Fatalf("read shell ready frame: %v", err)
	}
	var readyMsg appcatalog.RemoteShellMsg
	if err := json.Unmarshal(rawReady, &readyMsg); err != nil || readyMsg.Type != "ready" {
		t.Fatalf("expected shell ready frame, got %s (err=%v)", string(rawReady), err)
	}

	// Revoke remote-shell mid-session on Node -> MUST receive encrypted "revoked" frame immediately!
	ag.UpdateAppPolicies(map[string]bool{
		"plugin-local-echo":             true,
		appcatalog.AppBuiltinRemoteDesk: true,
		appcatalog.AppBuiltinRemoteCmd:  false,
	})

	gotRevoked := false
	for i := 0; i < 6; i++ {
		_ = wsConn.SetReadDeadline(time.Now().Add(4 * time.Second))
		_, raw, rErr := wsConn.ReadMessage()
		if rErr != nil {
			break
		}
		var m appcatalog.RemoteShellMsg
		if json.Unmarshal(raw, &m) == nil && m.Type == "revoked" {
			gotRevoked = true
			break
		}
	}
	if !gotRevoked {
		t.Fatal("expected live remote shell session to receive encrypted 'revoked' frame on permission revocation")
	}
	eng.CloseRemoteSession(shellSess.ID)

	// Confirm mandatory after_session policy automatically rotated the passcode!
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ag.RemoteCredentials().Passcode != beforePass {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if ag.RemoteCredentials().Passcode == beforePass {
		t.Fatalf("expected after_session policy to force automatic passcode rotation after disconnect")
	}

	// Confirm manual permanent Device Code reset propagates to Master via MetaUpdate!
	newCode := ag.UpdateDeviceCode("")
	if newCode == creds.DeviceCode || len(newCode) != 9 {
		t.Fatalf("expected new 9-digit device code, got %q", newCode)
	}
	foundNew := false
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if n, err := eng.FindNodeByDeviceCode(newCode); err == nil && n.ID == "node-e2e-exit-01" {
			foundNew = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !foundNew {
		n, gErr := eng.GetNode("node-e2e-exit-01")
		t.Fatalf("master did not receive updated manual DeviceCode %s (agConnected=%v agCode=%s masterNode=%+v err=%v logs=%+v)",
			newCode, ag.IsConnected(), ag.DeviceCode(), n, gErr, ag.RecentLogs(10))
	}
}
