package browser

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// Browser kind constants.
const (
	KindChromium = "chromium"
	KindChrome   = "chrome"
	KindEdge     = "edge"
	KindBrave    = "brave"
	KindFirefox  = "firefox"
)

// ErrNoBrowserFound is returned when no supported local browser executable can be detected.
var ErrNoBrowserFound = errors.New("no supported browser executable detected")

// DetectedBrowser describes a discovered local or packaged browser installation.
type DetectedBrowser struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Version  string `json:"version,omitempty"`
	Packaged bool   `json:"packaged,omitempty"`
}

// LaunchResult provides detailed launch artifacts for callers such as appruntime.
type LaunchResult struct {
	Cmd        *exec.Cmd       `json:"-"`
	Browser    DetectedBrowser `json:"browser"`
	ProfileDir string          `json:"profileDir"`
	BadgeDir   string          `json:"badgeDir,omitempty"`
	Args       []string        `json:"args"`
}

var (
	versionDirRe  = regexp.MustCompile(`^\d+\.\d+\.\d+(\.\d+)?$`)
	unsafePathRe  = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

type browserCandidate struct {
	id       string
	name     string
	kind     string
	path     string
	packaged bool
}

// DetectBrowsers scans for packaged local Chromium and installed Chrome, Edge, Brave, and Firefox binaries.
// Extra baseDirs can be passed to check packaged Chromium inside application or data directories.
func DetectBrowsers(baseDirs ...string) []DetectedBrowser {
	searchRoots := collectSearchRoots(baseDirs...)
	candidates := buildCandidates(searchRoots)

	seenPaths := make(map[string]struct{}, len(candidates))
	seenIDs := make(map[string]int, len(candidates))
	results := make([]DetectedBrowser, 0, 8)

	for _, c := range candidates {
		if strings.TrimSpace(c.path) == "" {
			continue
		}
		resolved := c.path
		if !filepath.IsAbs(resolved) {
			if abs, err := filepath.Abs(resolved); err == nil {
				resolved = abs
			}
		}
		info, err := os.Stat(resolved)
		if err != nil || info.IsDir() {
			continue
		}

		normKey := normalizePathKey(resolved)
		if _, dup := seenPaths[normKey]; dup {
			continue
		}
		seenPaths[normKey] = struct{}{}

		id := c.id
		if count := seenIDs[id]; count > 0 {
			id = fmt.Sprintf("%s-%d", id, count+1)
		}
		seenIDs[c.id]++

		results = append(results, DetectedBrowser{
			ID:       id,
			Name:     c.name,
			Path:     resolved,
			Kind:     c.kind,
			Version:  detectBrowserVersion(resolved),
			Packaged: c.packaged,
		})
	}

	return results
}

// ResolveBrowserBinary selects the requested browser (by explicit path, ID, or Kind) or falls back
// to the highest-priority Chromium-based browser detected on the system.
func ResolveBrowserBinary(preferredID, explicitPath string, baseDirs ...string) (DetectedBrowser, error) {
	if explicit := strings.TrimSpace(explicitPath); explicit != "" {
		resolved := explicit
		if _, err := os.Stat(resolved); err != nil {
			if lookedUp, lookErr := exec.LookPath(resolved); lookErr == nil {
				resolved = lookedUp
			} else {
				return DetectedBrowser{}, fmt.Errorf("browser executable not found at %q: %w", explicit, err)
			}
		}
		if abs, err := filepath.Abs(resolved); err == nil {
			resolved = abs
		}
		kind := inferBrowserKind(resolved)
		return DetectedBrowser{
			ID:      "custom-" + kind,
			Name:    filepath.Base(resolved),
			Path:    resolved,
			Kind:    kind,
			Version: detectBrowserVersion(resolved),
		}, nil
	}

	detected := DetectBrowsers(baseDirs...)
	if len(detected) == 0 {
		return DetectedBrowser{}, ErrNoBrowserFound
	}

	pref := strings.ToLower(strings.TrimSpace(preferredID))
	if pref != "" {
		for _, b := range detected {
			if strings.ToLower(b.ID) == pref || strings.ToLower(b.Kind) == pref {
				return b, nil
			}
		}
	}

	// Prefer Chromium-family browsers because they support full MV3 badge injection + host-resolver-rules.
	for _, b := range detected {
		if b.Kind != KindFirefox {
			return b, nil
		}
	}
	return detected[0], nil
}

// PrepareBrowserProfile writes Chromium Preferences JSON, optionally generates the MV3 node badge
// extension, and builds the complete hardened CLI argument slice without starting the browser.
func PrepareBrowserProfile(cfg BrowserProfileConfig) (profileDir string, badgeDir string, args []string, err error) {
	if strings.TrimSpace(cfg.UserDataDir) == "" {
		seg := SanitizeProfileSegment(cfg.NodeID)
		if seg == "" {
			seg = "default"
		}
		cfg.UserDataDir = filepath.Join(os.TempDir(), "relaymesh-profiles", seg)
	}
	absProfile, err := filepath.Abs(cfg.UserDataDir)
	if err != nil {
		return "", "", nil, fmt.Errorf("resolve profile dir: %w", err)
	}
	cfg.UserDataDir = absProfile

	if _, err := WriteChromiumPreferences(cfg); err != nil {
		return "", "", nil, err
	}

	if cfg.InjectBadge {
		badgeDir, err = GenerateBadgeExtension(cfg)
		if err != nil {
			return "", "", nil, err
		}
	}

	args = BuildChromiumArgs(cfg, badgeDir)
	return absProfile, badgeDir, args, nil
}

// LaunchIsolatedBrowser prepares the isolated profile + anti-leak configuration, starts the browser
// process, and returns (*exec.Cmd, profileDir, error).
func LaunchIsolatedBrowser(cfg BrowserProfileConfig) (*exec.Cmd, string, error) {
	res, err := LaunchIsolatedBrowserDetailed(cfg)
	if err != nil {
		return nil, "", err
	}
	return res.Cmd, res.ProfileDir, nil
}

// LaunchIsolatedBrowserDetailed launches an isolated browser instance and returns complete launch metadata.
func LaunchIsolatedBrowserDetailed(cfg BrowserProfileConfig, baseDirs ...string) (*LaunchResult, error) {
	chosen, err := ResolveBrowserBinary(cfg.BrowserID, cfg.BrowserPath, baseDirs...)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(cfg.UserDataDir) == "" {
		seg := SanitizeProfileSegment(cfg.NodeID)
		if seg == "" {
			seg = "default"
		}
		cfg.UserDataDir = filepath.Join(os.TempDir(), "relaymesh-profiles", seg)
	}
	absProfile, err := filepath.Abs(cfg.UserDataDir)
	if err != nil {
		return nil, fmt.Errorf("resolve userDataDir: %w", err)
	}
	cfg.UserDataDir = absProfile

	var (
		args     []string
		badgeDir string
	)

	if chosen.Kind == KindFirefox {
		if _, err := WriteFirefoxPreferences(cfg); err != nil {
			return nil, err
		}
		args = BuildFirefoxArgs(cfg)
	} else {
		_, badgeDir, args, err = PrepareBrowserProfile(cfg)
		if err != nil {
			return nil, err
		}
	}

	cmd := exec.Command(chosen.Path, args...)
	cmd.Env = BuildBrowserEnv(os.Environ(), cfg)

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("launch browser %s: %w", chosen.Name, err)
	}

	return &LaunchResult{
		Cmd:        cmd,
		Browser:    chosen,
		ProfileDir: absProfile,
		BadgeDir:   badgeDir,
		Args:       args,
	}, nil
}

// SanitizeProfileSegment strips unsafe path characters from a node or app identifier.
func SanitizeProfileSegment(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	clean := unsafePathRe.ReplaceAllString(trimmed, "_")
	clean = strings.Trim(clean, "._-")
	if len(clean) > 64 {
		clean = clean[:64]
	}
	return clean
}

func collectSearchRoots(extra ...string) []string {
	roots := make([]string, 0, len(extra)+2)
	seen := make(map[string]struct{})
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		key := normalizePathKey(dir)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		roots = append(roots, dir)
	}

	if wd, err := os.Getwd(); err == nil {
		add(wd)
	}
	if exe, err := os.Executable(); err == nil {
		add(filepath.Dir(exe))
	}
	for _, d := range extra {
		add(d)
	}
	return roots
}

func buildCandidates(searchRoots []string) []browserCandidate {
	var list []browserCandidate

	// 1. Packaged local Chromium (highest priority for deterministic isolated runtime).
	for _, root := range searchRoots {
		switch runtime.GOOS {
		case "windows":
			for _, rel := range []string{
				filepath.Join("chromium", "chrome.exe"),
				filepath.Join("browsers", "chromium", "chrome.exe"),
				filepath.Join("bin", "chromium", "chrome.exe"),
				filepath.Join("chrome-win", "chrome.exe"),
			} {
				list = append(list, browserCandidate{
					id:       "chromium-packaged",
					name:     "RelayMesh Packaged Chromium",
					kind:     KindChromium,
					path:     filepath.Join(root, rel),
					packaged: true,
				})
			}
		case "darwin":
			for _, rel := range []string{
				filepath.Join("chromium", "Chromium.app", "Contents", "MacOS", "Chromium"),
				filepath.Join("browsers", "Chromium.app", "Contents", "MacOS", "Chromium"),
			} {
				list = append(list, browserCandidate{
					id:       "chromium-packaged",
					name:     "RelayMesh Packaged Chromium",
					kind:     KindChromium,
					path:     filepath.Join(root, rel),
					packaged: true,
				})
			}
		default:
			for _, rel := range []string{
				filepath.Join("chromium", "chrome"),
				filepath.Join("chromium", "chromium"),
				filepath.Join("browsers", "chromium", "chrome"),
			} {
				list = append(list, browserCandidate{
					id:       "chromium-packaged",
					name:     "RelayMesh Packaged Chromium",
					kind:     KindChromium,
					path:     filepath.Join(root, rel),
					packaged: true,
				})
			}
		}
	}

	// 2. OS-installed browsers.
	switch runtime.GOOS {
	case "windows":
		pf := os.Getenv("PROGRAMFILES")
		pf86 := os.Getenv("PROGRAMFILES(X86)")
		localApp := os.Getenv("LOCALAPPDATA")
		winRoots := nonEmpty(pf, pf86, localApp)

		for _, r := range winRoots {
			list = append(list, browserCandidate{
				id:   "chrome",
				name: "Google Chrome",
				kind: KindChrome,
				path: filepath.Join(r, "Google", "Chrome", "Application", "chrome.exe"),
			})
		}
		for _, r := range winRoots {
			list = append(list, browserCandidate{
				id:   "edge",
				name: "Microsoft Edge",
				kind: KindEdge,
				path: filepath.Join(r, "Microsoft", "Edge", "Application", "msedge.exe"),
			})
		}
		for _, r := range winRoots {
			list = append(list, browserCandidate{
				id:   "brave",
				name: "Brave Browser",
				kind: KindBrave,
				path: filepath.Join(r, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			})
		}
		for _, r := range winRoots {
			list = append(list, browserCandidate{
				id:   "firefox",
				name: "Mozilla Firefox",
				kind: KindFirefox,
				path: filepath.Join(r, "Mozilla Firefox", "firefox.exe"),
			})
		}

	case "darwin":
		home, _ := os.UserHomeDir()
		appRoots := nonEmpty("/Applications", filepath.Join(home, "Applications"))
		for _, r := range appRoots {
			list = append(list,
				browserCandidate{id: "chrome", name: "Google Chrome", kind: KindChrome, path: filepath.Join(r, "Google Chrome.app", "Contents", "MacOS", "Google Chrome")},
				browserCandidate{id: "edge", name: "Microsoft Edge", kind: KindEdge, path: filepath.Join(r, "Microsoft Edge.app", "Contents", "MacOS", "Microsoft Edge")},
				browserCandidate{id: "brave", name: "Brave Browser", kind: KindBrave, path: filepath.Join(r, "Brave Browser.app", "Contents", "MacOS", "Brave Browser")},
				browserCandidate{id: "chromium", name: "Chromium", kind: KindChromium, path: filepath.Join(r, "Chromium.app", "Contents", "MacOS", "Chromium")},
				browserCandidate{id: "firefox", name: "Mozilla Firefox", kind: KindFirefox, path: filepath.Join(r, "Firefox.app", "Contents", "MacOS", "firefox")},
			)
		}

	default: // linux / bsd
		lookups := []struct {
			id   string
			name string
			kind string
			bins []string
		}{
			{id: "chrome", name: "Google Chrome", kind: KindChrome, bins: []string{"google-chrome", "google-chrome-stable"}},
			{id: "chromium", name: "Chromium", kind: KindChromium, bins: []string{"chromium", "chromium-browser"}},
			{id: "edge", name: "Microsoft Edge", kind: KindEdge, bins: []string{"microsoft-edge", "microsoft-edge-stable"}},
			{id: "brave", name: "Brave Browser", kind: KindBrave, bins: []string{"brave-browser", "brave"}},
			{id: "firefox", name: "Mozilla Firefox", kind: KindFirefox, bins: []string{"firefox"}},
		}
		for _, entry := range lookups {
			for _, bin := range entry.bins {
				if p, err := exec.LookPath(bin); err == nil {
					list = append(list, browserCandidate{
						id:   entry.id,
						name: entry.name,
						kind: entry.kind,
						path: p,
					})
				}
			}
		}
	}

	return list
}

func inferBrowserKind(path string) string {
	base := strings.ToLower(filepath.Base(path))
	switch {
	case strings.Contains(base, "msedge") || strings.Contains(base, "edge"):
		return KindEdge
	case strings.Contains(base, "brave"):
		return KindBrave
	case strings.Contains(base, "firefox"):
		return KindFirefox
	case strings.Contains(base, "chromium"):
		return KindChromium
	default:
		return KindChrome
	}
}

// detectBrowserVersion checks adjacent Chromium version directories (e.g. "134.0.6998.89")
// without spawning the browser process.
func detectBrowserVersion(exePath string) string {
	dir := filepath.Dir(exePath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var versions []string
	for _, e := range entries {
		if e.IsDir() && versionDirRe.MatchString(e.Name()) {
			versions = append(versions, e.Name())
		}
	}
	if len(versions) == 0 {
		return ""
	}
	sort.Strings(versions)
	return versions[len(versions)-1]
}

func normalizePathKey(p string) string {
	cleaned := filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

func nonEmpty(vals ...string) []string {
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}
