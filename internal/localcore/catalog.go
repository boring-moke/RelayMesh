package localcore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
)

// CatalogManager maintains the Master Console's built-in + plugin-extended Application Service Catalog,
// persists custom plugins to <DataDir>/app-plugins/*.json, and automatically synchronizes the catalog
// to the Cloud Relay Server so all Exit nodes receive live updates.
type CatalogManager struct {
	mu           sync.RWMutex
	dataDir      string
	pluginsDir   string
	catalogPath  string
	version      int64
	updatedAt    int64
	relaySynced  bool
	lastSyncErr  string
	lastSyncedAt int64
	apps         map[string]appcatalog.AppService
	order        []string
}

// CatalogState summarizes the Master catalog + Relay registration status for the UI.
type CatalogState struct {
	Version      int64                   `json:"version"`
	UpdatedAt    int64                   `json:"updatedAt"`
	PluginsDir   string                  `json:"pluginsDir"`
	RelaySynced  bool                    `json:"relaySynced"`
	LastSyncedAt int64                   `json:"lastSyncedAt"`
	LastSyncErr  string                  `json:"lastSyncErr,omitempty"`
	Apps         []appcatalog.AppService `json:"apps"`
}

func newCatalogManager(dataDir string) *CatalogManager {
	cm := &CatalogManager{
		dataDir:     strings.TrimSpace(dataDir),
		apps:        make(map[string]appcatalog.AppService),
		version:     1,
		updatedAt:   time.Now().UnixMilli(),
	}
	if cm.dataDir != "" {
		cm.pluginsDir = filepath.Join(cm.dataDir, "app-plugins")
		cm.catalogPath = filepath.Join(cm.dataDir, "master-app-catalog.json")
		_ = os.MkdirAll(cm.pluginsDir, 0o755)
	}
	cm.reloadLocked()
	return cm
}

func (m *CatalogManager) reloadLocked() {
	m.apps = make(map[string]appcatalog.AppService)
	m.order = nil

	// 1. Always seed official built-in applications first.
	for _, b := range appcatalog.BuiltinApps() {
		m.apps[b.ID] = b
		m.order = append(m.order, b.ID)
	}

	// 2. Apply persisted catalog overrides (e.g. enabled toggles & saved plugins).
	if m.catalogPath != "" {
		if snap, err := appcatalog.LoadSnapshot(m.catalogPath); err == nil {
			if snap.Version > m.version {
				m.version = snap.Version
			}
			for _, item := range snap.Apps {
				norm, err := item.Normalize()
				if err != nil {
					continue
				}
				if existing, isBuiltin := m.apps[norm.ID]; isBuiltin && existing.Source == appcatalog.SourceBuiltin {
					// Preserve authoritative built-in definition while respecting persisted Enabled toggle.
					existing.Enabled = norm.Enabled
					m.apps[norm.ID] = existing
				} else {
					if _, exists := m.apps[norm.ID]; !exists {
						m.order = append(m.order, norm.ID)
					}
					m.apps[norm.ID] = norm
				}
			}
		}
	}

	// 3. Load drop-in JSON plugin manifests from <DataDir>/app-plugins/*.json.
	if m.pluginsDir != "" {
		if plugins, err := appcatalog.LoadPluginsDir(m.pluginsDir); err == nil {
			for _, p := range plugins {
				if existing, ok := m.apps[p.ID]; ok && existing.Source == appcatalog.SourceBuiltin {
					continue // Plugins cannot hijack official built-in IDs
				}
				if _, exists := m.apps[p.ID]; !exists {
					m.order = append(m.order, p.ID)
				}
				m.apps[p.ID] = p
			}
		}
	}
}

func (m *CatalogManager) listLocked() []appcatalog.AppService {
	out := make([]appcatalog.AppService, 0, len(m.apps))
	seen := make(map[string]struct{}, len(m.apps))
	for _, id := range m.order {
		if app, ok := m.apps[id]; ok {
			out = append(out, app)
			seen[id] = struct{}{}
		}
	}
	var extras []string
	for id := range m.apps {
		if _, ok := seen[id]; !ok {
			extras = append(extras, id)
		}
	}
	sort.Strings(extras)
	for _, id := range extras {
		out = append(out, m.apps[id])
	}
	return out
}

func (m *CatalogManager) saveLocked() {
	if m.catalogPath == "" {
		return
	}
	_ = appcatalog.SaveSnapshot(m.catalogPath, appcatalog.CatalogSnapshot{
		Version:   m.version,
		UpdatedAt: m.updatedAt,
		Apps:      m.listLocked(),
	})
}

func (m *CatalogManager) savePluginFileLocked(app appcatalog.AppService) {
	if m.pluginsDir == "" || app.Source != appcatalog.SourcePlugin {
		return
	}
	_ = os.MkdirAll(m.pluginsDir, 0o755)
	data, err := json.MarshalIndent(app, "", "  ")
	if err != nil {
		return
	}
	path := filepath.Join(m.pluginsDir, app.ID+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		_ = os.Rename(tmp, path)
	}
}

// State returns the full Master catalog state for UI rendering and REST APIs.
func (m *CatalogManager) State() CatalogState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return CatalogState{
		Version:      m.version,
		UpdatedAt:    m.updatedAt,
		PluginsDir:   m.pluginsDir,
		RelaySynced:  m.relaySynced,
		LastSyncedAt: m.lastSyncedAt,
		LastSyncErr:  m.lastSyncErr,
		Apps:         m.listLocked(),
	}
}

// GetApp looks up a single AppService by ID.
func (m *CatalogManager) GetApp(id string) (appcatalog.AppService, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	app, ok := m.apps[strings.ToLower(strings.TrimSpace(id))]
	return app, ok
}

// UpsertPlugin adds or updates a custom Application Service Plugin and persists it to app-plugins/<id>.json.
func (m *CatalogManager) UpsertPlugin(raw appcatalog.AppService) (appcatalog.AppService, error) {
	raw.Source = appcatalog.SourcePlugin
	norm, err := raw.Normalize()
	if err != nil {
		return appcatalog.AppService{}, err
	}

	m.mu.Lock()
	if existing, ok := m.apps[norm.ID]; ok && existing.Source == appcatalog.SourceBuiltin {
		m.mu.Unlock()
		return appcatalog.AppService{}, fmt.Errorf("应用 ID %q 为系统内置应用，无法被插件覆盖", norm.ID)
	}
	if _, exists := m.apps[norm.ID]; !exists {
		m.order = append(m.order, norm.ID)
	}
	norm.UpdatedAt = time.Now().UnixMilli()
	m.apps[norm.ID] = norm
	m.version++
	m.updatedAt = norm.UpdatedAt
	m.relaySynced = false
	m.savePluginFileLocked(norm)
	m.saveLocked()
	m.mu.Unlock()
	return norm, nil
}

// ImportPluginJSON imports one or more plugin AppServices from raw JSON text (single object or {"apps":[...]}).
func (m *CatalogManager) ImportPluginJSON(rawJSON string) ([]appcatalog.AppService, error) {
	raw := bytes.TrimPrefix([]byte(strings.TrimSpace(rawJSON)), []byte{0xEF, 0xBB, 0xBF})
	if len(raw) == 0 {
		return nil, errors.New("插件 JSON 内容不能为空")
	}

	var items []appcatalog.AppService
	var wrapped struct {
		PluginID string                  `json:"pluginId"`
		Apps     []appcatalog.AppService `json:"apps"`
	}
	if err := json.Unmarshal(raw, &wrapped); err == nil && len(wrapped.Apps) > 0 {
		for _, item := range wrapped.Apps {
			if item.PluginID == "" {
				item.PluginID = wrapped.PluginID
			}
			items = append(items, item)
		}
	} else {
		var single appcatalog.AppService
		if err := json.Unmarshal(raw, &single); err != nil {
			return nil, fmt.Errorf("插件 JSON 格式无效: %w", err)
		}
		items = append(items, single)
	}

	imported := make([]appcatalog.AppService, 0, len(items))
	for _, item := range items {
		saved, err := m.UpsertPlugin(item)
		if err != nil {
			return imported, err
		}
		imported = append(imported, saved)
	}
	return imported, nil
}

// SetEnabled toggles a built-in or plugin app's global availability on the Master Console.
func (m *CatalogManager) SetEnabled(id string, enabled bool) (appcatalog.AppService, error) {
	key := strings.ToLower(strings.TrimSpace(id))
	m.mu.Lock()
	defer m.mu.Unlock()
	app, ok := m.apps[key]
	if !ok {
		return appcatalog.AppService{}, fmt.Errorf("未找到应用服务 %q", id)
	}
	app.Enabled = enabled
	app.UpdatedAt = time.Now().UnixMilli()
	m.apps[key] = app
	m.version++
	m.updatedAt = app.UpdatedAt
	m.relaySynced = false
	if app.Source == appcatalog.SourcePlugin {
		m.savePluginFileLocked(app)
	}
	m.saveLocked()
	return app, nil
}

// DeletePlugin removes a custom plugin app (official built-ins cannot be deleted, only disabled).
func (m *CatalogManager) DeletePlugin(id string) error {
	key := strings.ToLower(strings.TrimSpace(id))
	m.mu.Lock()
	defer m.mu.Unlock()
	app, ok := m.apps[key]
	if !ok {
		return fmt.Errorf("未找到插件应用 %q", id)
	}
	if app.Source == appcatalog.SourceBuiltin {
		return errors.New("内置官方应用不可删除，可通过开关禁用")
	}
	delete(m.apps, key)
	filtered := make([]string, 0, len(m.order))
	for _, item := range m.order {
		if item != key {
			filtered = append(filtered, item)
		}
	}
	m.order = filtered
	m.version++
	m.updatedAt = time.Now().UnixMilli()
	m.relaySynced = false
	if m.pluginsDir != "" {
		_ = os.Remove(filepath.Join(m.pluginsDir, key+".json"))
	}
	m.saveLocked()
	return nil
}

// ReloadPlugins re-scans <DataDir>/app-plugins/*.json cleanly.
func (m *CatalogManager) ReloadPlugins() CatalogState {
	m.mu.Lock()
	m.reloadLocked()
	m.version++
	m.updatedAt = time.Now().UnixMilli()
	m.relaySynced = false
	m.saveLocked()
	m.mu.Unlock()
	return m.State()
}

func (m *CatalogManager) markSyncResult(snap *appcatalog.CatalogSnapshot, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		m.relaySynced = false
		m.lastSyncErr = err.Error()
		return
	}
	m.relaySynced = true
	m.lastSyncErr = ""
	m.lastSyncedAt = time.Now().UnixMilli()
	if snap != nil && snap.Version > m.version {
		m.version = snap.Version
	}
}

// =========================================================================
// Engine Application Service Catalog Methods
// =========================================================================

func (e *Engine) GetCatalogState() CatalogState {
	return e.catalog.State()
}

func (e *Engine) ListCatalogApps() []appcatalog.AppService {
	return e.catalog.State().Apps
}

func (e *Engine) SyncCatalogToRelay() (CatalogState, error) {
	state := e.catalog.State()
	ctx := e.runCtx
	if ctx == nil {
		ctx = context.Background()
	}
	snap, err := e.tunnel.SyncAppCatalogToRelay(ctx, state.Apps)
	e.catalog.markSyncResult(&snap, err)
	next := e.catalog.State()
	e.emitEvent("catalog_updated", next)
	return next, err
}

func (e *Engine) UpsertCatalogApp(app appcatalog.AppService) (CatalogState, error) {
	if _, err := e.catalog.UpsertPlugin(app); err != nil {
		return e.catalog.State(), err
	}
	if e.tunnel.Status().Connected {
		_, _ = e.SyncCatalogToRelay()
	}
	next := e.catalog.State()
	e.emitEvent("catalog_updated", next)
	return next, nil
}

func (e *Engine) ImportCatalogPluginJSON(rawJSON string) (CatalogState, error) {
	if _, err := e.catalog.ImportPluginJSON(rawJSON); err != nil {
		return e.catalog.State(), err
	}
	if e.tunnel.Status().Connected {
		_, _ = e.SyncCatalogToRelay()
	}
	next := e.catalog.State()
	e.emitEvent("catalog_updated", next)
	return next, nil
}

func (e *Engine) SetCatalogAppEnabled(id string, enabled bool) (CatalogState, error) {
	if _, err := e.catalog.SetEnabled(id, enabled); err != nil {
		return e.catalog.State(), err
	}
	if e.tunnel.Status().Connected {
		_, _ = e.SyncCatalogToRelay()
	}
	next := e.catalog.State()
	e.emitEvent("catalog_updated", next)
	return next, nil
}

func (e *Engine) DeleteCatalogApp(id string) (CatalogState, error) {
	if err := e.catalog.DeletePlugin(id); err != nil {
		return e.catalog.State(), err
	}
	if e.tunnel.Status().Connected {
		_, _ = e.SyncCatalogToRelay()
	}
	next := e.catalog.State()
	e.emitEvent("catalog_updated", next)
	return next, nil
}

func (e *Engine) ReloadCatalogPlugins() CatalogState {
	e.catalog.ReloadPlugins()
	if e.tunnel.Status().Connected {
		_, _ = e.SyncCatalogToRelay()
	}
	next := e.catalog.State()
	e.emitEvent("catalog_updated", next)
	return next
}
