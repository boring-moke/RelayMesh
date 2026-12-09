package browser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestWriteChromiumPreferencesAndMerge(t *testing.T) {
	dir := t.TempDir()
	defaultDir := filepath.Join(dir, "Default")
	if err := os.MkdirAll(defaultDir, 0o755); err != nil {
		t.Fatalf("mkdir Default: %v", err)
	}

	// Pre-populate an existing user preference to verify merge preservation.
	existingPrefs := map[string]any{
		"bookmark_bar": map[string]any{"show_on_all_tabs": true},
	}
	raw, _ := json.Marshal(existingPrefs)
	if err := os.WriteFile(filepath.Join(defaultDir, "Preferences"), raw, 0o644); err != nil {
		t.Fatalf("seed Preferences: %v", err)
	}

	cfg := BrowserProfileConfig{
		NodeID:        "node-jp-01",
		NodeName:      "Tokyo Exit 01",
		ExitIP:        "203.0.113.10",
		ProxyURL:      "socks5://127.0.0.1:21001",
		UserDataDir:   dir,
		DisableWebRTC: true,
		Language:      "en-US,en;q=0.9",
		InjectBadge:   true,
	}

	prefsPath, err := WriteChromiumPreferences(cfg)
	if err != nil {
		t.Fatalf("WriteChromiumPreferences failed: %v", err)
	}

	// Verify First Run sentinel file exists.
	if _, err := os.Stat(filepath.Join(dir, "First Run")); err != nil {
		t.Fatalf("expected First Run sentinel file: %v", err)
	}

	content, err := os.ReadFile(prefsPath)
	if err != nil {
		t.Fatalf("read Preferences: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(content, &parsed); err != nil {
		t.Fatalf("unmarshal Preferences: %v", err)
	}

	// Existing preference preserved.
	bm, ok := parsed["bookmark_bar"].(map[string]any)
	if !ok || bm["show_on_all_tabs"] != true {
		t.Fatalf("expected existing bookmark_bar preference to be preserved, got %#v", parsed["bookmark_bar"])
	}

	// WebRTC anti-leak preferences enforced.
	webrtc, ok := parsed["webrtc"].(map[string]any)
	if !ok {
		t.Fatalf("expected webrtc section in Preferences")
	}
	if webrtc["ip_handling_policy"] != "disable_non_proxied_udp" {
		t.Fatalf("unexpected ip_handling_policy: %v", webrtc["ip_handling_policy"])
	}
	if webrtc["multiple_routes_enabled"] != false {
		t.Fatalf("expected multiple_routes_enabled=false")
	}
	if webrtc["nonproxied_udp_enabled"] != false {
		t.Fatalf("expected nonproxied_udp_enabled=false")
	}

	// First-run and default-browser check disabled; do_not_launch_chrome must NOT be set.
	browserSec, ok := parsed["browser"].(map[string]any)
	if !ok || browserSec["check_default_browser"] != false {
		t.Fatalf("expected browser.check_default_browser=false, got %#v", browserSec)
	}
	if distSec, ok := parsed["distribution"].(map[string]any); ok {
		if _, exists := distSec["do_not_launch_chrome"]; exists {
			t.Fatalf("distribution.do_not_launch_chrome must not be written: %#v", distSec)
		}
	}

	// Language written.
	intl, ok := parsed["intl"].(map[string]any)
	if !ok || intl["accept_languages"] != "en-US,en;q=0.9" {
		t.Fatalf("unexpected intl.accept_languages: %#v", intl)
	}
}

func TestBuildChromiumArgsAntiLeak(t *testing.T) {
	dir := t.TempDir()
	badgeDir := filepath.Join(dir, "relaymesh-badge-ext")

	cfg := BrowserProfileConfig{
		NodeID:          "node-us-west",
		NodeName:        "US West",
		ExitIP:          "198.51.100.42",
		ProxyURL:        "socks5://127.0.0.1:21042",
		UserDataDir:     dir,
		DisableWebRTC:   true,
		CustomUserAgent: "RelayMeshTestUA/1.0",
		Language:        "ja-JP",
		StartURL:        "https://ipinfo.io",
		InjectBadge:     true,
		ExtraArgs:       []string{"--window-size=1280,800"},
	}

	args := BuildChromiumArgs(cfg, badgeDir)

	mustContain := []string{
		"--user-data-dir=" + dir,
		"--proxy-server=socks5://127.0.0.1:21042",
		"--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1",
		"--new-window",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-sync",
		"--metrics-recording-only",
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--user-agent=RelayMeshTestUA/1.0",
		"--lang=ja-JP",
		"--load-extension=" + badgeDir,
		"--window-size=1280,800",
	}

	for _, flag := range mustContain {
		if !slices.Contains(args, flag) {
			t.Errorf("expected CLI args to contain %q; got %v", flag, args)
		}
	}

	if args[len(args)-1] != "https://ipinfo.io" {
		t.Errorf("expected StartURL as final positional arg, got %q", args[len(args)-1])
	}
}

func TestGenerateBadgeExtensionMV3(t *testing.T) {
	dir := t.TempDir()
	cfg := BrowserProfileConfig{
		NodeID:      "node-sg-09",
		NodeName:    `Singapore "Edge" 09`,
		ExitIP:      "192.0.2.99",
		ProxyURL:    "socks5://127.0.0.1:21099",
		UserDataDir: dir,
		InjectBadge: true,
	}

	extDir, err := GenerateBadgeExtension(cfg)
	if err != nil {
		t.Fatalf("GenerateBadgeExtension failed: %v", err)
	}

	if filepath.Base(extDir) != "relaymesh-badge-ext" {
		t.Fatalf("unexpected extension dir name: %s", extDir)
	}

	manifestRaw, err := os.ReadFile(filepath.Join(extDir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var mf map[string]any
	if err := json.Unmarshal(manifestRaw, &mf); err != nil {
		t.Fatalf("parse manifest.json: %v", err)
	}
	if mf["manifest_version"] != float64(3) {
		t.Fatalf("expected manifest_version 3, got %v", mf["manifest_version"])
	}

	contentRaw, err := os.ReadFile(filepath.Join(extDir, "content.js"))
	if err != nil {
		t.Fatalf("read content.js: %v", err)
	}
	js := string(contentRaw)
	for _, want := range []string{
		`"nodeId":"node-sg-09"`,
		`"exitIp":"192.0.2.99"`,
		`"localPort":21099`,
		`Singapore \"Edge\" 09`,
		`attachShadow`,
		`RelayMesh | `,
		`Port:`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("expected content.js to contain %q", want)
		}
	}
}

func TestPrepareBrowserProfile(t *testing.T) {
	dir := t.TempDir()
	cfg := BrowserProfileConfig{
		NodeID:        "node-de-01",
		NodeName:      "Frankfurt 01",
		ExitIP:        "198.51.100.7",
		ProxyURL:      "socks5://127.0.0.1:21007",
		UserDataDir:   dir,
		DisableWebRTC: true,
		InjectBadge:   true,
	}

	profileDir, badgeDir, args, err := PrepareBrowserProfile(cfg)
	if err != nil {
		t.Fatalf("PrepareBrowserProfile failed: %v", err)
	}
	if profileDir == "" || badgeDir == "" {
		t.Fatalf("expected non-empty profileDir and badgeDir")
	}
	if !slices.Contains(args, "--load-extension="+badgeDir) {
		t.Fatalf("expected --load-extension flag pointing to %s", badgeDir)
	}
}

func TestDetectPackagedChromium(t *testing.T) {
	dir := t.TempDir()
	var relExe string
	switch runtime.GOOS {
	case "windows":
		relExe = filepath.Join("chromium", "chrome.exe")
	case "darwin":
		relExe = filepath.Join("chromium", "Chromium.app", "Contents", "MacOS", "Chromium")
	default:
		relExe = filepath.Join("chromium", "chrome")
	}

	fullExe := filepath.Join(dir, relExe)
	if err := os.MkdirAll(filepath.Dir(fullExe), 0o755); err != nil {
		t.Fatalf("mkdir chromium dir: %v", err)
	}
	if err := os.WriteFile(fullExe, []byte("stub"), 0o755); err != nil {
		t.Fatalf("write stub exe: %v", err)
	}
	// Simulate Chromium version subfolder adjacent to binary.
	if err := os.MkdirAll(filepath.Join(filepath.Dir(fullExe), "135.0.7049.52"), 0o755); err != nil {
		t.Fatalf("mkdir version dir: %v", err)
	}

	detected := DetectBrowsers(dir)
	foundPackaged := false
	for _, b := range detected {
		if b.Packaged && normalizePathKey(b.Path) == normalizePathKey(fullExe) {
			foundPackaged = true
			if b.Version != "135.0.7049.52" {
				t.Errorf("expected detected version 135.0.7049.52, got %q", b.Version)
			}
			if b.Kind != KindChromium {
				t.Errorf("expected kind chromium, got %q", b.Kind)
			}
		}
	}
	if !foundPackaged {
		t.Fatalf("expected packaged chromium at %s to be detected; got %+v", fullExe, detected)
	}
}

func TestComputeTileRects(t *testing.T) {
	wa := WindowRect{X: 0, Y: 0, Width: 1920, Height: 1040}

	for _, count := range []int{1, 2, 3, 4, 5, 6} {
		rects := ComputeTileRects(wa, count)
		if len(rects) != count {
			t.Fatalf("count=%d: expected %d rects, got %d", count, count, len(rects))
		}
		totalArea := 0
		for i, r := range rects {
			if r.Width <= 0 || r.Height <= 0 {
				t.Fatalf("count=%d rect[%d] invalid size: %+v", count, i, r)
			}
			if r.X < wa.X || r.Y < wa.Y || r.X+r.Width > wa.X+wa.Width || r.Y+r.Height > wa.Y+wa.Height {
				t.Fatalf("count=%d rect[%d] out of bounds: %+v", count, i, r)
			}
			totalArea += r.Width * r.Height
		}
		// Full screen coverage with no wasted gaps.
		if totalArea != wa.Width*wa.Height {
			t.Fatalf("count=%d expected full workArea coverage %d, got %d (%+v)", count, wa.Width*wa.Height, totalArea, rects)
		}
	}
}
