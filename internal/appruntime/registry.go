package appruntime

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/relaymesh/relaymesh/internal/browser"
	"github.com/relaymesh/relaymesh/pkg/crypto"
)

var (
	// ErrAppNotFound is returned when an app template ID does not exist.
	ErrAppNotFound = errors.New("app template not found")
	// ErrCannotDeleteBuiltin is returned when attempting to delete a built-in app template.
	ErrCannotDeleteBuiltin = errors.New("cannot delete built-in app template")
	// ErrInvalidAppTemplate is returned when required template fields are missing or invalid.
	ErrInvalidAppTemplate = errors.New("invalid app template")
)

type persistedAppsFile struct {
	Version int           `json:"version"`
	Apps    []AppTemplate `json:"apps"`
}

// Registry manages built-in and custom user-registered application templates with JSON persistence.
type Registry struct {
	mu          sync.RWMutex
	filePath    string
	builtinIDs  map[string]int // maps builtin ID -> canonical display order
	apps        map[string]AppTemplate
}

// NewRegistry loads built-in templates and merges persisted custom/edited templates from <dataDir>/apps.json.
func NewRegistry(dataDir string) (*Registry, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, fmt.Errorf("registry dataDir must not be empty")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create appruntime dataDir: %w", err)
	}

	r := &Registry{
		filePath:   filepath.Join(dataDir, "apps.json"),
		builtinIDs: make(map[string]int),
		apps:       make(map[string]AppTemplate),
	}

	builtins := BuiltinTemplates()
	for idx, tmpl := range builtins {
		r.builtinIDs[tmpl.ID] = idx
		r.apps[tmpl.ID] = tmpl.Clone()
	}

	if err := r.loadFromDisk(); err != nil {
		return nil, err
	}
	return r, nil
}

// ListApps returns all registered templates, with built-ins first in canonical order
// followed by custom apps sorted alphabetically by name and ID.
func (r *Registry) ListApps() []AppTemplate {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]AppTemplate, 0, len(r.apps))
	for _, app := range r.apps {
		out = append(out, app.Clone())
	}

	sort.Slice(out, func(i, j int) bool {
		bi, isBI := r.builtinIDs[out[i].ID]
		bj, isBJ := r.builtinIDs[out[j].ID]
		if isBI && isBJ {
			return bi < bj
		}
		if isBI != isBJ {
			return isBI
		}
		ni := strings.ToLower(out[i].Name)
		nj := strings.ToLower(out[j].Name)
		if ni != nj {
			return ni < nj
		}
		return out[i].ID < out[j].ID
	})

	return out
}

// GetApp looks up an application template by ID.
func (r *Registry) GetApp(id string) (AppTemplate, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	app, ok := r.apps[strings.TrimSpace(id)]
	if !ok {
		return AppTemplate{}, false
	}
	return app.Clone(), true
}

// SaveApp creates or updates an application template and persists changes to <dataDir>/apps.json.
// Editing a built-in template is allowed while preserving its Builtin flag.
func (r *Registry) SaveApp(app AppTemplate) (AppTemplate, error) {
	app = app.Clone()
	app.Name = strings.TrimSpace(app.Name)
	app.ID = strings.TrimSpace(app.ID)

	if app.Name == "" {
		return AppTemplate{}, fmt.Errorf("%w: name is required", ErrInvalidAppTemplate)
	}
	if app.ID == "" {
		slug := browser.SanitizeProfileSegment(strings.ToLower(app.Name))
		if slug == "" {
			slug = "app"
		}
		app.ID = fmt.Sprintf("custom-%s-%s", slug, crypto.GenerateRandomToken(3))
	}
	if app.Category == "" {
		app.Category = CategoryCustom
	}
	if app.AdapterMode == "" {
		if app.Category == CategoryBrowser {
			app.AdapterMode = AdapterModeBrowser
		} else {
			app.AdapterMode = AdapterModeEnv
		}
	}
	if app.AdapterMode != AdapterModeBrowser && strings.TrimSpace(app.Executable) == "" {
		return AppTemplate{}, fmt.Errorf("%w: executable is required for adapterMode %q", ErrInvalidAppTemplate, app.AdapterMode)
	}
	if app.AdapterMode == AdapterModeBrowser && app.BrowserOptions == nil {
		app.BrowserOptions = &BrowserOptions{
			DisableWebRTC: true,
			InjectBadge:   true,
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	_, isBuiltin := r.builtinIDs[app.ID]
	app.Builtin = isBuiltin
	r.apps[app.ID] = app.Clone()

	if err := r.saveToDiskLocked(); err != nil {
		return AppTemplate{}, err
	}
	return app.Clone(), nil
}

// DeleteApp removes a custom application template. Built-in apps cannot be deleted.
func (r *Registry) DeleteApp(id string) error {
	id = strings.TrimSpace(id)
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, isBuiltin := r.builtinIDs[id]; isBuiltin {
		return ErrCannotDeleteBuiltin
	}
	if _, exists := r.apps[id]; !exists {
		return ErrAppNotFound
	}
	delete(r.apps, id)
	return r.saveToDiskLocked()
}

// ResetBuiltin restores a customized built-in template back to its default definition.
func (r *Registry) ResetBuiltin(id string) (AppTemplate, error) {
	id = strings.TrimSpace(id)
	var def *AppTemplate
	for _, b := range BuiltinTemplates() {
		if b.ID == id {
			cp := b.Clone()
			def = &cp
			break
		}
	}
	if def == nil {
		return AppTemplate{}, ErrAppNotFound
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.apps[id] = def.Clone()
	if err := r.saveToDiskLocked(); err != nil {
		return AppTemplate{}, err
	}
	return def.Clone(), nil
}

func (r *Registry) loadFromDisk() error {
	raw, err := os.ReadFile(r.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read apps registry %s: %w", r.filePath, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}

	var parsed persistedAppsFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		// Also support legacy flat JSON array format if present.
		var flat []AppTemplate
		if flatErr := json.Unmarshal(raw, &flat); flatErr != nil {
			return fmt.Errorf("parse apps registry %s: %w", r.filePath, err)
		}
		parsed.Apps = flat
	}

	for _, app := range parsed.Apps {
		if strings.TrimSpace(app.ID) == "" {
			continue
		}
		_, isBuiltin := r.builtinIDs[app.ID]
		app.Builtin = isBuiltin
		r.apps[app.ID] = app.Clone()
	}
	return nil
}

func (r *Registry) saveToDiskLocked() error {
	list := make([]AppTemplate, 0, len(r.apps))
	for _, app := range r.apps {
		list = append(list, app.Clone())
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].ID < list[j].ID
	})

	payload := persistedAppsFile{
		Version: 1,
		Apps:    list,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal apps registry: %w", err)
	}

	tmpPath := r.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return fmt.Errorf("write temp apps registry: %w", err)
	}
	if err := os.Rename(tmpPath, r.filePath); err != nil {
		// On Windows rename may fail if target is locked transiently; fall back to direct write.
		_ = os.Remove(tmpPath)
		if writeErr := os.WriteFile(r.filePath, data, 0o644); writeErr != nil {
			return fmt.Errorf("persist apps registry: %w", writeErr)
		}
	}
	return nil
}
