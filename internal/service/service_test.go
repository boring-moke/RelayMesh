package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/relaymesh/relaymesh/internal/agent"
)

func TestConfigSaveLoadAndQuickJoin(t *testing.T) {
	dir := t.TempDir()
	cfgPath := DefaultConfigPath(dir)

	base := DefaultConfig()
	if base.NodeID == "" {
		t.Fatal("expected generated default NodeID")
	}

	// 1. Parse pasted CLI command from Master Console
	cliCmd := `./relaymesh-node-service \
	  --relay relay.example.com:33000 \
	  --token "rm_secret_123" \
	  --pin-sha256 "SHA256:AABBCCDD00112233445566778899AABBCCDD00112233445566778899AABBCCDD" \
	  --name "Tokyo-Desktop-01" \
	  --region "亚太核心" \
	  --tags "desktop,jp"`
	parsed, err := ParseQuickJoin(cliCmd, base)
	if err != nil {
		t.Fatalf("ParseQuickJoin CLI failed: %v", err)
	}
	if parsed.RelayAddr != "relay.example.com:33000" || parsed.AuthToken != "rm_secret_123" || parsed.NodeName != "Tokyo-Desktop-01" || parsed.Region != "亚太核心" {
		t.Fatalf("unexpected CLI parse result: %+v", parsed)
	}
	if parsed.PinnedSHA256 != "aabbccdd00112233445566778899aabbccdd00112233445566778899aabbccdd" {
		t.Fatalf("expected normalized lowercase sha256 pin, got %q", parsed.PinnedSHA256)
	}

	// 2. Parse relaymesh:// URI
	uriParsed, err := ParseQuickJoin("relaymesh://connect?relay=relay.example.com:33000&token=tok99&pin=deadbeef&region=EU", base)
	if err != nil {
		t.Fatalf("ParseQuickJoin URI failed: %v", err)
	}
	if uriParsed.RelayAddr != "relay.example.com:33000" || uriParsed.AuthToken != "tok99" || uriParsed.PinnedSHA256 != "deadbeef" || uriParsed.Region != "EU" {
		t.Fatalf("unexpected URI parse result: %+v", uriParsed)
	}

	// 3. Persist & reload
	saved, err := SaveConfig(cfgPath, parsed)
	if err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	loaded, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if loaded.RelayAddr != saved.RelayAddr || loaded.AuthToken != saved.AuthToken || loaded.PinnedSHA256 != saved.PinnedSHA256 {
		t.Fatalf("round-trip mismatch: got %+v want %+v", loaded, saved)
	}

	// 4. Tail log helper
	logPath := filepath.Join(dir, "service.log")
	_ = os.WriteFile(logPath, []byte("line1\nline2\nline3\nline4\n"), 0o644)
	tail := ReadTailLines(logPath, 2)
	if tail == "" {
		t.Fatal("expected non-empty tail log")
	}
}

func TestRuntimeStateSnapshot(t *testing.T) {
	dir := t.TempDir()
	statePath := DefaultStatePath(dir)

	snap := RuntimeState{
		UpdatedAt: time.Now().UnixMilli(),
		PID:       12345,
		Stats: agent.AgentStats{
			State:     agent.StateConnected,
			Connected: true,
			NodeID:    "node-test-01",
			ExitIP:    "203.0.113.42",
		},
		Logs: []agent.LogEntry{
			{Timestamp: time.Now().UnixMilli(), Level: "info", Message: "connected"},
		},
	}
	if err := SaveRuntimeState(statePath, snap); err != nil {
		t.Fatalf("SaveRuntimeState failed: %v", err)
	}
	got, ok := LoadRuntimeState(statePath, 5*time.Second)
	if !ok {
		t.Fatal("expected fresh runtime state to load")
	}
	if !got.Stats.Connected || got.Stats.ExitIP != "203.0.113.42" || len(got.Logs) != 1 {
		t.Fatalf("unexpected runtime state: %+v", got)
	}

	// Expired snapshot should be rejected.
	snap.UpdatedAt = time.Now().Add(-30 * time.Second).UnixMilli()
	_ = SaveRuntimeState(statePath, snap)
	if _, ok := LoadRuntimeState(statePath, 5*time.Second); ok {
		t.Fatal("expected stale runtime state to be rejected")
	}

	RemoveRuntimeState(statePath)
	if _, ok := LoadRuntimeState(statePath, 0); ok {
		t.Fatal("expected removed runtime state not to load")
	}
}
