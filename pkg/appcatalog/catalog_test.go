package appcatalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuiltinCatalogAndExitConsentACL(t *testing.T) {
	snap := DefaultSnapshot()
	if len(snap.Apps) < 4 {
		t.Fatalf("expected at least 4 built-in apps, got %d", len(snap.Apps))
	}

	// Default policy: proxy & browser allowed; high-risk remote desktop & SSH MUST be denied by default!
	defaultAllowed := AllowedAppIDs(snap.Apps, nil)
	has := func(list []string, target string) bool {
		for _, v := range list {
			if v == target {
				return true
			}
		}
		return false
	}
	if !has(defaultAllowed, AppExitProxy) || !has(defaultAllowed, AppBuiltinBrowser) {
		t.Fatalf("expected proxy & browser allowed by default, got %v", defaultAllowed)
	}
	if has(defaultAllowed, AppBuiltinRemoteDesk) || has(defaultAllowed, AppBuiltinRemoteCmd) {
		t.Fatalf("expected remote-desktop & remote-shell denied by default, got %v", defaultAllowed)
	}

	// Built-in Remote Desktop (port=0) and RDP (port=3389) MUST both be denied when not authorized.
	if _, _, _, err := ResolveAppTunnelTarget(snap.Apps, nil, AppBuiltinRemoteDesk, "", 0); err == nil {
		t.Fatal("expected built-in remote desktop to be denied when not authorized")
	}
	if _, _, _, err := ResolveAppTunnelTarget(snap.Apps, nil, AppBuiltinRemoteDesk, "127.0.0.1", 3389); err == nil {
		t.Fatal("expected remote desktop RDP to be denied when not authorized")
	}

	// Explicitly authorize Remote Desktop ONLY (keep remote-shell denied!).
	policies := map[string]bool{
		AppBuiltinRemoteDesk: true,
		AppExitProxy:         false,
	}
	// Built-in screen/input protocol (port=0) resolves cleanly when authorized.
	bHost, bPort, _, err := ResolveAppTunnelTarget(snap.Apps, policies, AppBuiltinRemoteDesk, "", 0)
	if err != nil || bHost != "builtin" || bPort != 0 {
		t.Fatalf("expected built-in remote desktop to resolve to builtin:0, got %s:%d err=%v", bHost, bPort, err)
	}
	// Remote shell MUST remain strictly denied independently!
	if _, _, _, err := ResolveAppTunnelTarget(snap.Apps, policies, AppBuiltinRemoteCmd, "", 0); err == nil {
		t.Fatal("expected remote shell to remain denied when only remote desktop is authorized")
	}
	host, port, app, err := ResolveAppTunnelTarget(snap.Apps, policies, AppBuiltinRemoteDesk, "192.168.1.99", 3389)
	if err != nil {
		t.Fatalf("expected authorized remote desktop to resolve, got err: %v", err)
	}
	// Loopback tunnel MUST force 127.0.0.1 even if caller passes a LAN IP!
	if host != "127.0.0.1" || port != 3389 || app.ID != AppBuiltinRemoteDesk {
		t.Fatalf("unexpected resolved target: host=%s port=%d app=%s", host, port, app.ID)
	}

	// Unauthorized port (e.g. 445 SMB) MUST be blocked even when remote desktop is allowed!
	if _, _, _, err := ResolveAppTunnelTarget(snap.Apps, policies, AppBuiltinRemoteDesk, "127.0.0.1", 445); err == nil {
		t.Fatal("expected disallowed port 445 to be blocked for remote desktop")
	}

	// Proxy explicitly disabled by Exit user -> MUST report denied.
	if IsAppAllowed(snap.Apps[0], policies) {
		t.Fatal("expected exit-proxy to be denied when explicitly set false")
	}
}

func TestPluginManifestLoaderAndSnapshotPersistence(t *testing.T) {
	dir := t.TempDir()
	pluginJSON := `{
		"id": "plugin-ollama-api",
		"name": "远端本地 Ollama 模型接口",
		"description": "安全访问远端工作站的本地大模型 HTTP 接口",
		"category": "web",
		"icon": "cpu",
		"riskLevel": "medium",
		"accessMode": "loopback_tunnel",
		"targetPort": 11434,
		"allowedPorts": [11434],
		"protocolHint": "http",
		"enabled": true
	}`
	if err := os.WriteFile(filepath.Join(dir, "ollama.json"), []byte(pluginJSON), 0o644); err != nil {
		t.Fatalf("write plugin: %v", err)
	}
	loaded, err := LoadPluginsDir(dir)
	if err != nil {
		t.Fatalf("LoadPluginsDir failed: %v", err)
	}
	if len(loaded) != 1 || loaded[0].ID != "plugin-ollama-api" || loaded[0].Source != SourcePlugin || loaded[0].TargetHost != "127.0.0.1" {
		t.Fatalf("unexpected loaded plugin: %+v", loaded)
	}

	snapPath := filepath.Join(dir, "catalog.json")
	snap := DefaultSnapshot()
	snap.Apps = append(snap.Apps, loaded...)
	if err := SaveSnapshot(snapPath, snap); err != nil {
		t.Fatalf("SaveSnapshot failed: %v", err)
	}
	got, err := LoadSnapshot(snapPath)
	if err != nil || len(got.Apps) != len(snap.Apps) {
		t.Fatalf("LoadSnapshot mismatch: err=%v len=%d", err, len(got.Apps))
	}
}
