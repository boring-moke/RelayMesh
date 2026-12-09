package appruntime

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/relaymesh/relaymesh/internal/browser"
	"github.com/relaymesh/relaymesh/pkg/crypto"
)

var (
	// ErrInstanceNotFound is returned when an instance ID does not exist.
	ErrInstanceNotFound = errors.New("app instance not found")
	// ErrInstanceNotRunning is returned when focusing or stopping an already stopped instance.
	ErrInstanceNotRunning = errors.New("app instance is not running")
)

type managedInstance struct {
	info          AppInstance
	cmd           *exec.Cmd
	done          chan struct{}
	stoppedByUser bool
}

// RuntimeManager manages the lifecycle of all launched isolated browsers, CLIs, scripts, and custom apps.
type RuntimeManager struct {
	mu          sync.RWMutex
	dataDir     string
	profilesDir string
	registry    *Registry
	instances   map[string]*managedInstance

	// Decoupled callbacks wired by app.go (e.g., to Wails UI & extensions.EventBus).
	OnInstancesChanged func(instances []AppInstance)
	OnInstanceLaunched func(instance AppInstance)
	OnInstanceStopped  func(instance AppInstance)
}

// NewRuntimeManager creates a RuntimeManager rooted at dataDir.
// If registry is nil, a new Registry is initialized at dataDir.
func NewRuntimeManager(dataDir string, registry *Registry) (*RuntimeManager, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, fmt.Errorf("appruntime dataDir must not be empty")
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("resolve dataDir: %w", err)
	}
	profilesDir := filepath.Join(absData, "profiles")
	if err := os.MkdirAll(profilesDir, 0o755); err != nil {
		return nil, fmt.Errorf("create profiles dir: %w", err)
	}

	if registry == nil {
		registry, err = NewRegistry(absData)
		if err != nil {
			return nil, err
		}
	}

	return &RuntimeManager{
		dataDir:     absData,
		profilesDir: profilesDir,
		registry:    registry,
		instances:   make(map[string]*managedInstance),
	}, nil
}

// Registry returns the underlying template Registry.
func (rm *RuntimeManager) Registry() *Registry {
	return rm.registry
}

// BuildPlaceholderVars builds the canonical substitution dictionary for ArgsTemplate and EnvTemplate.
func BuildPlaceholderVars(bind ChannelBindInfo, profileDir, startURL string) map[string]string {
	b := bind.Normalized()
	portStr := ""
	if b.LocalPort > 0 {
		portStr = strconv.Itoa(b.LocalPort)
	}
	return map[string]string{
		"{{PROXY_URL}}":         b.ProxyURL,
		"{{SOCKS_URL}}":         b.SocksURL,
		"{{HTTP_PROXY_URL}}":    b.HTTPProxyURL,
		"{{PORT}}":              portStr,
		"{{UNIFIED_PROXY_URL}}": b.UnifiedProxyURL,
		"{{NODE_ID}}":           b.NodeID,
		"{{NODE_NAME}}":         b.NodeName,
		"{{EXIT_IP}}":           b.ExitIP,
		"{{PROFILE_DIR}}":       profileDir,
		"{{START_URL}}":         startURL,
	}
}

// ExpandTemplate replaces all RelayMesh {{PLACEHOLDER}} tokens in input.
func ExpandTemplate(input string, vars map[string]string) string {
	if input == "" || len(vars) == 0 {
		return input
	}
	out := input
	for k, v := range vars {
		if strings.Contains(out, k) {
			out = strings.ReplaceAll(out, k, v)
		}
	}
	return out
}

// Launch starts an application template bound to a specific remote node channel.
func (rm *RuntimeManager) Launch(appID string, bindInfo ChannelBindInfo, extraArgs []string, startURL string) (AppInstance, error) {
	tmpl, ok := rm.registry.GetApp(appID)
	if !ok {
		return AppInstance{}, fmt.Errorf("%w: %s", ErrAppNotFound, appID)
	}

	bind := bindInfo.Normalized()
	effectiveStartURL := strings.TrimSpace(startURL)
	if effectiveStartURL == "" && tmpl.BrowserOptions != nil {
		effectiveStartURL = strings.TrimSpace(tmpl.BrowserOptions.StartURL)
	}

	profileDir := ""
	if tmpl.IsolatedProfile || tmpl.AdapterMode == AdapterModeBrowser {
		nodeSeg := browser.SanitizeProfileSegment(bind.NodeID)
		if nodeSeg == "" {
			nodeSeg = "default-node"
		}
		appSeg := browser.SanitizeProfileSegment(tmpl.ID)
		if appSeg == "" {
			appSeg = "app"
		}
		profileDir = filepath.Join(rm.profilesDir, nodeSeg, appSeg)
		if err := os.MkdirAll(profileDir, 0o755); err != nil {
			return AppInstance{}, fmt.Errorf("create isolated profile dir: %w", err)
		}
	}

	vars := BuildPlaceholderVars(bind, profileDir, effectiveStartURL)

	var (
		cmd         *exec.Cmd
		windowTitle string
	)

	if tmpl.AdapterMode == AdapterModeBrowser {
		bo := BrowserOptions{
			DisableWebRTC: true,
			InjectBadge:   true,
		}
		if tmpl.BrowserOptions != nil {
			bo = *tmpl.BrowserOptions
		}

		combinedExtra := make([]string, 0, len(tmpl.ArgsTemplate)+len(extraArgs))
		for _, a := range tmpl.ArgsTemplate {
			combinedExtra = append(combinedExtra, ExpandTemplate(a, vars))
		}
		for _, a := range extraArgs {
			combinedExtra = append(combinedExtra, ExpandTemplate(a, vars))
		}

		browserCfg := browser.BrowserProfileConfig{
			NodeID:          bind.NodeID,
			NodeName:        bind.NodeName,
			ExitIP:          bind.ExitIP,
			LocalPort:       bind.LocalPort,
			ProxyURL:        bind.ProxyURL,
			UserDataDir:     profileDir,
			DisableWebRTC:   bo.DisableWebRTC,
			CustomUserAgent: bo.CustomUserAgent,
			Timezone:        bo.Timezone,
			Language:        bo.Language,
			StartURL:        effectiveStartURL,
			InjectBadge:     bo.InjectBadge,
			ExtraArgs:       combinedExtra,
			BrowserPath:     ExpandTemplate(tmpl.Executable, vars),
			BrowserID:       bo.BrowserID,
		}

		res, err := browser.LaunchIsolatedBrowserDetailed(browserCfg, rm.dataDir)
		if err != nil {
			return AppInstance{}, err
		}
		cmd = res.Cmd
		profileDir = res.ProfileDir
		windowTitle = fmt.Sprintf("%s | %s (%s)", res.Browser.Name, bind.NodeName, bind.ExitIP)
	} else {
		exe := strings.TrimSpace(ExpandTemplate(tmpl.Executable, vars))
		if exe == "" {
			return AppInstance{}, fmt.Errorf("app %q has no executable configured", tmpl.ID)
		}

		args := make([]string, 0, len(tmpl.ArgsTemplate)+len(extraArgs))
		for _, a := range tmpl.ArgsTemplate {
			args = append(args, ExpandTemplate(a, vars))
		}
		for _, a := range extraArgs {
			args = append(args, ExpandTemplate(a, vars))
		}

		envOverrides := make(map[string]string, len(tmpl.EnvTemplate)+6)
		for k, v := range tmpl.EnvTemplate {
			envOverrides[k] = ExpandTemplate(v, vars)
		}

		// Ensure baseline proxy/channel environment variables for env and unified modes.
		switch tmpl.AdapterMode {
		case AdapterModeEnv:
			setIfAbsent(envOverrides, "HTTP_PROXY", bind.HTTPProxyURL)
			setIfAbsent(envOverrides, "HTTPS_PROXY", bind.HTTPProxyURL)
			setIfAbsent(envOverrides, "ALL_PROXY", bind.SocksURL)
		case AdapterModeUnified:
			targetProxy := bind.UnifiedProxyURL
			if targetProxy == "" {
				targetProxy = bind.HTTPProxyURL
			}
			setIfAbsent(envOverrides, "HTTP_PROXY", targetProxy)
			setIfAbsent(envOverrides, "HTTPS_PROXY", targetProxy)
			setIfAbsent(envOverrides, "ALL_PROXY", targetProxy)
		}
		setIfAbsent(envOverrides, "RELAYMESH_NODE_ID", bind.NodeID)
		setIfAbsent(envOverrides, "RELAYMESH_NODE_NAME", bind.NodeName)
		setIfAbsent(envOverrides, "RELAYMESH_EXIT_IP", bind.ExitIP)
		setIfAbsent(envOverrides, "RELAYMESH_PROXY_URL", bind.ProxyURL)

		cmd = exec.Command(exe, args...)
		cmd.Env = browser.MergeEnv(os.Environ(), envOverrides)

		if err := cmd.Start(); err != nil {
			return AppInstance{}, fmt.Errorf("start app %q (%s): %w", tmpl.Name, exe, err)
		}
		windowTitle = fmt.Sprintf("%s | %s", tmpl.Name, bind.NodeName)
	}

	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}

	inst := AppInstance{
		InstanceID:   "inst-" + crypto.GenerateRandomToken(6),
		AppID:        tmpl.ID,
		AppName:      tmpl.Name,
		Category:     tmpl.Category,
		NodeID:       bind.NodeID,
		NodeName:     bind.NodeName,
		ExitIP:       bind.ExitIP,
		LocalPort:    bind.LocalPort,
		ProxyURL:     bind.ProxyURL,
		HTTPProxyURL: bind.HTTPProxyURL,
		PID:          pid,
		Status:       StatusRunning,
		StartedAt:    time.Now().UnixMilli(),
		ProfileDir:   profileDir,
		WindowTitle:  windowTitle,
	}

	managed := &managedInstance{
		info: inst,
		cmd:  cmd,
		done: make(chan struct{}),
	}

	rm.mu.Lock()
	rm.instances[inst.InstanceID] = managed
	onLaunched := rm.OnInstanceLaunched
	onChanged := rm.OnInstancesChanged
	snapshot := rm.listInstancesLocked()
	rm.mu.Unlock()

	go rm.watchProcess(inst.InstanceID, managed)

	if onLaunched != nil {
		onLaunched(inst)
	}
	if onChanged != nil {
		onChanged(snapshot)
	}

	return inst, nil
}

func (rm *RuntimeManager) watchProcess(instanceID string, managed *managedInstance) {
	waitErr := managed.cmd.Wait()
	close(managed.done)

	rm.mu.Lock()
	managed.info.Status = StatusStopped
	managed.info.StoppedAt = time.Now().UnixMilli()
	if waitErr != nil && !managed.stoppedByUser {
		managed.info.Error = waitErr.Error()
	}
	stoppedCopy := managed.info
	onStopped := rm.OnInstanceStopped
	onChanged := rm.OnInstancesChanged
	snapshot := rm.listInstancesLocked()
	rm.mu.Unlock()

	if onStopped != nil {
		onStopped(stoppedCopy)
	}
	if onChanged != nil {
		onChanged(snapshot)
	}
}

// StopInstance terminates a running application instance by InstanceID.
func (rm *RuntimeManager) StopInstance(instanceID string) error {
	rm.mu.Lock()
	managed, ok := rm.instances[strings.TrimSpace(instanceID)]
	if !ok {
		rm.mu.Unlock()
		return ErrInstanceNotFound
	}
	if managed.info.Status != StatusRunning || managed.cmd == nil || managed.cmd.Process == nil {
		rm.mu.Unlock()
		return nil
	}
	managed.stoppedByUser = true
	proc := managed.cmd.Process
	done := managed.done
	rm.mu.Unlock()

	killErr := proc.Kill()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
	if killErr != nil && !errors.Is(killErr, os.ErrProcessDone) {
		// If the process already exited cleanly right before Kill, don't treat it as an error.
		select {
		case <-done:
			return nil
		default:
			return fmt.Errorf("stop instance %s: %w", instanceID, killErr)
		}
	}
	return nil
}

// StopByNode terminates all running instances bound to nodeID and returns the count stopped.
func (rm *RuntimeManager) StopByNode(nodeID string) int {
	rm.mu.RLock()
	var ids []string
	for id, m := range rm.instances {
		if m.info.NodeID == nodeID && m.info.Status == StatusRunning {
			ids = append(ids, id)
		}
	}
	rm.mu.RUnlock()

	stopped := 0
	for _, id := range ids {
		if err := rm.StopInstance(id); err == nil {
			stopped++
		}
	}
	return stopped
}

// StopAll terminates every running managed instance.
func (rm *RuntimeManager) StopAll() {
	rm.mu.RLock()
	var ids []string
	for id, m := range rm.instances {
		if m.info.Status == StatusRunning {
			ids = append(ids, id)
		}
	}
	rm.mu.RUnlock()

	for _, id := range ids {
		_ = rm.StopInstance(id)
	}
}

// ListInstances returns all tracked instances sorted by StartedAt descending (newest first).
func (rm *RuntimeManager) ListInstances() []AppInstance {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	return rm.listInstancesLocked()
}

func (rm *RuntimeManager) listInstancesLocked() []AppInstance {
	out := make([]AppInstance, 0, len(rm.instances))
	for _, m := range rm.instances {
		out = append(out, m.info)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt != out[j].StartedAt {
			return out[i].StartedAt > out[j].StartedAt
		}
		return out[i].InstanceID < out[j].InstanceID
	})
	return out
}

// GetInstance looks up a single AppInstance by InstanceID.
func (rm *RuntimeManager) GetInstance(instanceID string) (AppInstance, bool) {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	m, ok := rm.instances[strings.TrimSpace(instanceID)]
	if !ok {
		return AppInstance{}, false
	}
	return m.info, true
}

// CountByNode returns the number of currently running instances bound to nodeID.
func (rm *RuntimeManager) CountByNode(nodeID string) int {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	count := 0
	for _, m := range rm.instances {
		if m.info.NodeID == nodeID && m.info.Status == StatusRunning {
			count++
		}
	}
	return count
}

// FocusInstance restores and brings the window of a running instance to the foreground.
func (rm *RuntimeManager) FocusInstance(instanceID string) error {
	rm.mu.RLock()
	m, ok := rm.instances[strings.TrimSpace(instanceID)]
	if !ok {
		rm.mu.RUnlock()
		return ErrInstanceNotFound
	}
	status := m.info.Status
	pid := m.info.PID
	rm.mu.RUnlock()

	if status != StatusRunning || pid <= 0 {
		return ErrInstanceNotRunning
	}
	return browser.FocusWindowByPID(pid)
}

// TileAllWindows arranges all currently running instance windows neatly across the monitor work area.
func (rm *RuntimeManager) TileAllWindows() error {
	rm.mu.RLock()
	running := make([]AppInstance, 0, len(rm.instances))
	for _, m := range rm.instances {
		if m.info.Status == StatusRunning && m.info.PID > 0 {
			running = append(running, m.info)
		}
	}
	rm.mu.RUnlock()

	sort.Slice(running, func(i, j int) bool {
		return running[i].StartedAt < running[j].StartedAt
	})

	pids := make([]int, 0, len(running))
	for _, inst := range running {
		pids = append(pids, inst.PID)
	}
	return browser.TileWindowsByPIDs(pids)
}

// DetectBrowsers discovers local and packaged browsers using the browser isolation subsystem.
func (rm *RuntimeManager) DetectBrowsers() []browser.DetectedBrowser {
	return browser.DetectBrowsers(rm.dataDir)
}

// PruneStopped clears stopped instances from memory and emits OnInstancesChanged if any were removed.
func (rm *RuntimeManager) PruneStopped() int {
	rm.mu.Lock()
	removed := 0
	for id, m := range rm.instances {
		if m.info.Status != StatusRunning {
			delete(rm.instances, id)
			removed++
		}
	}
	onChanged := rm.OnInstancesChanged
	var snapshot []AppInstance
	if removed > 0 && onChanged != nil {
		snapshot = rm.listInstancesLocked()
	}
	rm.mu.Unlock()

	if removed > 0 && onChanged != nil {
		onChanged(snapshot)
	}
	return removed
}

func setIfAbsent(m map[string]string, key, val string) {
	if strings.TrimSpace(val) == "" {
		return
	}
	if _, exists := m[key]; !exists {
		m[key] = val
	}
}
