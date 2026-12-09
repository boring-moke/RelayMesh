package appruntime

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// TestHelperProcess is invoked as a child subprocess by RuntimeManager tests.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	defer os.Exit(0)

	args := os.Args
	mode := "quick"
	outFile := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--" && i+1 < len(args) {
			rest := args[i+1:]
			for j := 0; j < len(rest); j++ {
				switch rest[j] {
				case "sleep":
					mode = "sleep"
				case "quick":
					mode = "quick"
				case "--out":
					if j+1 < len(rest) {
						outFile = rest[j+1]
						j++
					}
				}
			}
			break
		}
	}

	if outFile != "" {
		dump := map[string]any{
			"args":                args,
			"HTTP_PROXY":          os.Getenv("HTTP_PROXY"),
			"HTTPS_PROXY":         os.Getenv("HTTPS_PROXY"),
			"ALL_PROXY":           os.Getenv("ALL_PROXY"),
			"RELAYMESH_NODE_ID":   os.Getenv("RELAYMESH_NODE_ID"),
			"RELAYMESH_NODE_NAME": os.Getenv("RELAYMESH_NODE_NAME"),
			"RELAYMESH_EXIT_IP":   os.Getenv("RELAYMESH_EXIT_IP"),
			"CUSTOM_PROXY_ARG":    os.Getenv("CUSTOM_PROXY_ARG"),
		}
		raw, _ := json.Marshal(dump)
		_ = os.WriteFile(outFile, raw, 0o644)
	}

	if mode == "sleep" {
		time.Sleep(30 * time.Second)
	}
}

func TestTemplateSubstitution(t *testing.T) {
	bind := ChannelBindInfo{
		NodeID:          "node-hk-01",
		NodeName:        "HongKong-01",
		ExitIP:          "203.0.113.55",
		LocalPort:       21055,
		UnifiedProxyURL: "http://node-hk-01:x@127.0.0.1:18080",
	}

	vars := BuildPlaceholderVars(bind, "/tmp/profiles/hk01", "https://example.org")
	template := "--proxy={{PROXY_URL}} --socks={{SOCKS_URL}} --http={{HTTP_PROXY_URL}} --port={{PORT}} --uni={{UNIFIED_PROXY_URL}} --id={{NODE_ID}} --name={{NODE_NAME}} --ip={{EXIT_IP}} --prof={{PROFILE_DIR}} --url={{START_URL}}"

	got := ExpandTemplate(template, vars)
	want := "--proxy=socks5://127.0.0.1:21055 --socks=socks5h://127.0.0.1:21055 --http=http://127.0.0.1:21055 --port=21055 --uni=http://node-hk-01:x@127.0.0.1:18080 --id=node-hk-01 --name=HongKong-01 --ip=203.0.113.55 --prof=/tmp/profiles/hk01 --url=https://example.org"
	if got != want {
		t.Fatalf("ExpandTemplate mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestRegistryCRUDAndPersistence(t *testing.T) {
	dir := t.TempDir()
	reg, err := NewRegistry(dir)
	if err != nil {
		t.Fatalf("NewRegistry failed: %v", err)
	}

	// Verify all 5 built-in templates exist.
	builtins := []string{
		"builtin-browser",
		"builtin-edge-browser",
		"builtin-proxy-terminal",
		"builtin-curl-check",
		"builtin-python-runner",
	}
	for _, id := range builtins {
		app, ok := reg.GetApp(id)
		if !ok {
			t.Fatalf("expected built-in template %q to exist", id)
		}
		if !app.Builtin {
			t.Fatalf("expected template %q to have Builtin=true", id)
		}
	}

	// Built-in templates cannot be deleted.
	if err := reg.DeleteApp("builtin-browser"); !errors.Is(err, ErrCannotDeleteBuiltin) {
		t.Fatalf("expected ErrCannotDeleteBuiltin, got %v", err)
	}

	// Editing a built-in template is allowed and preserves Builtin=true.
	browserTmpl, _ := reg.GetApp("builtin-browser")
	browserTmpl.BrowserOptions.StartURL = "https://check.relaymesh.local"
	edited, err := reg.SaveApp(browserTmpl)
	if err != nil {
		t.Fatalf("edit builtin failed: %v", err)
	}
	if !edited.Builtin || edited.BrowserOptions.StartURL != "https://check.relaymesh.local" {
		t.Fatalf("unexpected edited builtin: %+v", edited)
	}

	// Save a custom app template.
	custom, err := reg.SaveApp(AppTemplate{
		ID:           "custom-scraper",
		Name:         "Playwright Runner",
		Category:     CategoryScript,
		Executable:   "node",
		ArgsTemplate: []string{"worker.js", "--proxy={{PROXY_URL}}"},
		EnvTemplate:  map[string]string{"NODE_TARGET": "{{NODE_ID}}"},
		AdapterMode:  AdapterModeEnv,
	})
	if err != nil {
		t.Fatalf("SaveApp custom failed: %v", err)
	}
	if custom.Builtin {
		t.Fatalf("custom app should not be marked builtin")
	}

	// Reload from <dataDir>/apps.json to confirm persistence.
	reloaded, err := NewRegistry(dir)
	if err != nil {
		t.Fatalf("reload NewRegistry failed: %v", err)
	}
	gotCustom, ok := reloaded.GetApp("custom-scraper")
	if !ok || gotCustom.Name != "Playwright Runner" {
		t.Fatalf("custom app was not persisted across reload: ok=%v got=%+v", ok, gotCustom)
	}
	gotBrowser, _ := reloaded.GetApp("builtin-browser")
	if gotBrowser.BrowserOptions.StartURL != "https://check.relaymesh.local" {
		t.Fatalf("edited builtin was not persisted across reload")
	}

	// ResetBuiltin restores original StartURL.
	reset, err := reloaded.ResetBuiltin("builtin-browser")
	if err != nil {
		t.Fatalf("ResetBuiltin failed: %v", err)
	}
	if reset.BrowserOptions.StartURL != "https://ip.sb" {
		t.Fatalf("expected restored StartURL https://ip.sb, got %q", reset.BrowserOptions.StartURL)
	}

	// Delete custom app succeeds and persists.
	if err := reloaded.DeleteApp("custom-scraper"); err != nil {
		t.Fatalf("DeleteApp custom failed: %v", err)
	}
	if _, ok := reloaded.GetApp("custom-scraper"); ok {
		t.Fatalf("expected custom-scraper to be deleted")
	}
}

func TestRuntimeManagerLaunchMonitorAndStop(t *testing.T) {
	dir := t.TempDir()
	rm, err := NewRuntimeManager(dir, nil)
	if err != nil {
		t.Fatalf("NewRuntimeManager failed: %v", err)
	}

	outFile := filepath.Join(dir, "helper-output.json")

	// Register quick test app using current test binary.
	_, err = rm.Registry().SaveApp(AppTemplate{
		ID:         "test-quick",
		Name:       "Quick Helper",
		Category:   CategoryCLI,
		Executable: os.Args[0],
		ArgsTemplate: []string{
			"-test.run=^TestHelperProcess$",
			"--",
			"quick",
			"--out",
			outFile,
			"{{NODE_ID}}",
			"{{PROXY_URL}}",
		},
		EnvTemplate: map[string]string{
			"GO_WANT_HELPER_PROCESS": "1",
			"CUSTOM_PROXY_ARG":       "{{SOCKS_URL}}",
		},
		AdapterMode: AdapterModeEnv,
	})
	if err != nil {
		t.Fatalf("SaveApp test-quick failed: %v", err)
	}

	// Register long-running test app.
	_, err = rm.Registry().SaveApp(AppTemplate{
		ID:         "test-sleep",
		Name:       "Sleep Helper",
		Category:   CategoryCLI,
		Executable: os.Args[0],
		ArgsTemplate: []string{
			"-test.run=^TestHelperProcess$",
			"--",
			"sleep",
		},
		EnvTemplate: map[string]string{
			"GO_WANT_HELPER_PROCESS": "1",
		},
		AdapterMode: AdapterModeEnv,
	})
	if err != nil {
		t.Fatalf("SaveApp test-sleep failed: %v", err)
	}

	var (
		mu             sync.Mutex
		launchedEvents []AppInstance
		stoppedEvents  []AppInstance
		changedCount   int
	)
	stoppedQuickCh := make(chan AppInstance, 1)

	rm.OnInstanceLaunched = func(inst AppInstance) {
		mu.Lock()
		launchedEvents = append(launchedEvents, inst)
		mu.Unlock()
	}
	rm.OnInstanceStopped = func(inst AppInstance) {
		mu.Lock()
		stoppedEvents = append(stoppedEvents, inst)
		mu.Unlock()
		if inst.AppID == "test-quick" {
			select {
			case stoppedQuickCh <- inst:
			default:
			}
		}
	}
	rm.OnInstancesChanged = func(_ []AppInstance) {
		mu.Lock()
		changedCount++
		mu.Unlock()
	}

	bind := ChannelBindInfo{
		NodeID:    "node-eu-01",
		NodeName:  "Berlin-01",
		ExitIP:    "198.51.100.20",
		LocalPort: 21020,
	}

	// 1. Launch quick process and wait for natural exit.
	quickInst, err := rm.Launch("test-quick", bind, nil, "")
	if err != nil {
		t.Fatalf("Launch test-quick failed: %v", err)
	}
	if quickInst.PID <= 0 || quickInst.Status != StatusRunning {
		t.Fatalf("unexpected launched instance: %+v", quickInst)
	}

	select {
	case stopped := <-stoppedQuickCh:
		if stopped.Status != StatusStopped {
			t.Fatalf("expected stopped status, got %q", stopped.Status)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for quick process to exit")
	}

	// Verify child process received expanded placeholders & injected env vars.
	rawOut, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read helper output: %v", err)
	}
	var dump map[string]any
	if err := json.Unmarshal(rawOut, &dump); err != nil {
		t.Fatalf("unmarshal helper output: %v", err)
	}
	if dump["HTTP_PROXY"] != "http://127.0.0.1:21020" {
		t.Errorf("unexpected HTTP_PROXY: %v", dump["HTTP_PROXY"])
	}
	if dump["ALL_PROXY"] != "socks5h://127.0.0.1:21020" {
		t.Errorf("unexpected ALL_PROXY: %v", dump["ALL_PROXY"])
	}
	if dump["RELAYMESH_NODE_ID"] != "node-eu-01" {
		t.Errorf("unexpected RELAYMESH_NODE_ID: %v", dump["RELAYMESH_NODE_ID"])
	}
	if dump["CUSTOM_PROXY_ARG"] != "socks5h://127.0.0.1:21020" {
		t.Errorf("unexpected CUSTOM_PROXY_ARG: %v", dump["CUSTOM_PROXY_ARG"])
	}

	// 2. Launch two long-running instances and verify CountByNode + StopInstance + StopByNode.
	sleep1, err := rm.Launch("test-sleep", bind, nil, "")
	if err != nil {
		t.Fatalf("Launch sleep1 failed: %v", err)
	}
	sleep2, err := rm.Launch("test-sleep", bind, nil, "")
	if err != nil {
		t.Fatalf("Launch sleep2 failed: %v", err)
	}
	defer rm.StopAll()

	if c := rm.CountByNode("node-eu-01"); c != 2 {
		t.Fatalf("expected CountByNode=2, got %d", c)
	}

	if err := rm.StopInstance(sleep1.InstanceID); err != nil {
		t.Fatalf("StopInstance failed: %v", err)
	}
	if c := rm.CountByNode("node-eu-01"); c != 1 {
		t.Fatalf("expected CountByNode=1 after stopping sleep1, got %d", c)
	}

	stoppedCount := rm.StopByNode("node-eu-01")
	if stoppedCount != 1 {
		t.Fatalf("expected StopByNode to stop 1 remaining instance, got %d", stoppedCount)
	}
	if c := rm.CountByNode("node-eu-01"); c != 0 {
		t.Fatalf("expected CountByNode=0 after StopByNode, got %d", c)
	}

	gotSleep2, ok := rm.GetInstance(sleep2.InstanceID)
	if !ok || gotSleep2.Status != StatusStopped {
		t.Fatalf("expected sleep2 stopped, got ok=%v inst=%+v", ok, gotSleep2)
	}
	if gotSleep2.Error != "" {
		t.Errorf("expected empty error on user-stopped instance, got %q", gotSleep2.Error)
	}

	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := len(launchedEvents) == 3 && len(stoppedEvents) == 3 && changedCount >= 6
		mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(launchedEvents) != 3 || len(stoppedEvents) != 3 || changedCount < 6 {
		t.Errorf("unexpected callback counts: launched=%d stopped=%d changed=%d", len(launchedEvents), len(stoppedEvents), changedCount)
	}
}
