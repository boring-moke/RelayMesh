package extensions

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/relaymesh/relaymesh/internal/browser"
	"github.com/relaymesh/relaymesh/pkg/crypto"
)

// Standard RelayMesh extension lifecycle & channel events.
const (
	EventNodeOnline           = "node.online"
	EventNodeOffline          = "node.offline"
	EventAppLaunched          = "app.launched"
	EventAppStopped           = "app.stopped"
	EventChannelPortAllocated = "channel.port_allocated"
	EventChannelPortReleased  = "channel.port_released"
	EventActionTriggered      = "action.triggered"
	EventExtensionInstalled   = "extension.installed"
	EventExtensionUpdated     = "extension.updated"
	EventExtensionRemoved     = "extension.removed"
)

// NodeAction kind constants.
const (
	ActionKindWebhook = "webhook"
	ActionKindCommand = "command"
	ActionKindURL     = "url"
)

var (
	// ErrExtensionNotFound is returned when an extension ID does not exist.
	ErrExtensionNotFound = errors.New("extension not found")
	// ErrActionNotFound is returned when a requested node action does not exist on an extension.
	ErrActionNotFound = errors.New("extension action not found")
	// ErrInvalidManifest is returned when required manifest fields are missing.
	ErrInvalidManifest = errors.New("invalid extension manifest")
)

// NodeAction defines a per-node context menu action provided by an extension.
type NodeAction struct {
	ID          string            `json:"id"`
	Label       string            `json:"label"`
	Icon        string            `json:"icon,omitempty"`
	Description string            `json:"description,omitempty"`
	Kind        string            `json:"kind"` // "webhook" | "command" | "url"
	Endpoint    string            `json:"endpoint,omitempty"`
	Method      string            `json:"method,omitempty"`
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Confirm     bool              `json:"confirm,omitempty"`
}

// UIPanel describes an optional sidebar/webview module panel exposed by an extension.
type UIPanel struct {
	Title string `json:"title"`
	Icon  string `json:"icon,omitempty"`
	URL   string `json:"url"`
}

// ExtensionManifest is the declarative contract for plugging future features & modules into RelayMesh.
type ExtensionManifest struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Version       string         `json:"version"`
	Author        string         `json:"author,omitempty"`
	Description   string         `json:"description"`
	Icon          string         `json:"icon,omitempty"`
	Enabled       bool           `json:"enabled"`
	Builtin       bool           `json:"builtin,omitempty"`
	Homepage      string         `json:"homepage,omitempty"`
	BaseURL       string         `json:"baseUrl,omitempty"`
	WebhookURL    string         `json:"webhookUrl,omitempty"`
	WebhookSecret string         `json:"webhookSecret,omitempty"`
	Panel         *UIPanel       `json:"panel,omitempty"`
	Permissions   []string       `json:"permissions,omitempty"`
	Events        []string       `json:"events,omitempty"`
	NodeActions   []NodeAction   `json:"nodeActions,omitempty"`
	Settings      map[string]any `json:"settings,omitempty"`
	SourcePath    string         `json:"sourcePath,omitempty"`
	UpdatedAt     int64          `json:"updatedAt,omitempty"`
}

// ManifestPatch represents partial updates accepted by PATCH /api/v1/extensions/{id}.
type ManifestPatch struct {
	Name          *string        `json:"name,omitempty"`
	Description   *string        `json:"description,omitempty"`
	Enabled       *bool          `json:"enabled,omitempty"`
	BaseURL       *string        `json:"baseUrl,omitempty"`
	WebhookURL    *string        `json:"webhookUrl,omitempty"`
	WebhookSecret *string        `json:"webhookSecret,omitempty"`
	Events        []string       `json:"events,omitempty"`
	Settings      map[string]any `json:"settings,omitempty"`
}

// ExtensionAPIInfo advertises local REST + WebSocket API connection metadata to the UI and extensions.
type ExtensionAPIInfo struct {
	Enabled         bool   `json:"enabled"`
	BaseURL         string `json:"baseUrl"`
	Port            int    `json:"port"`
	WSURL           string `json:"wsUrl"`
	OpenAPIURL      string `json:"openApiUrl"`
	APIKey          string `json:"apiKey"`
	APIVersion      string `json:"apiVersion"`
	ProtocolVersion string `json:"protocolVersion"`
}

// ExtensionEvent represents an observable lifecycle event distributed via WebSocket, UI hooks, and Webhooks.
type ExtensionEvent struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Timestamp int64          `json:"timestamp"`
	NodeID    string         `json:"nodeId,omitempty"`
	Source    string         `json:"source,omitempty"`
	Data      map[string]any `json:"data,omitempty"`
}

// Clone returns a deep copy of an ExtensionManifest.
func (m ExtensionManifest) Clone() ExtensionManifest {
	cp := m
	if m.Panel != nil {
		p := *m.Panel
		cp.Panel = &p
	}
	if m.Permissions != nil {
		cp.Permissions = append([]string(nil), m.Permissions...)
	}
	if m.Events != nil {
		cp.Events = append([]string(nil), m.Events...)
	}
	if m.NodeActions != nil {
		cp.NodeActions = make([]NodeAction, len(m.NodeActions))
		for i, a := range m.NodeActions {
			ac := a
			if a.Args != nil {
				ac.Args = append([]string(nil), a.Args...)
			}
			if a.Headers != nil {
				ac.Headers = make(map[string]string, len(a.Headers))
				for k, v := range a.Headers {
					ac.Headers[k] = v
				}
			}
			cp.NodeActions[i] = ac
		}
	}
	if m.Settings != nil {
		cp.Settings = make(map[string]any, len(m.Settings))
		for k, v := range m.Settings {
			cp.Settings[k] = v
		}
	}
	return cp
}

// SubscribesTo reports whether this manifest subscribes to eventType (supports "*" wildcard).
func (m ExtensionManifest) SubscribesTo(eventType string) bool {
	for _, ev := range m.Events {
		if ev == "*" || ev == eventType {
			return true
		}
	}
	return false
}

// FindAction finds a NodeAction by ID on this manifest.
func (m ExtensionManifest) FindAction(actionID string) (NodeAction, bool) {
	for _, a := range m.NodeActions {
		if a.ID == actionID {
			return a, true
		}
	}
	return NodeAction{}, false
}

// ManifestStore loads and persists extension manifests from <dataDir>/extensions/*.json
// and optional bundled directories such as ./extensions/*.json.
type ManifestStore struct {
	mu         sync.RWMutex
	userDir    string
	searchDirs []string
	manifests  map[string]ExtensionManifest
}

// NewManifestStore creates a ManifestStore using <dataDir>/extensions for persistence and
// also scanning ./extensions (plus any extraDirs) for declarative JSON manifests.
func NewManifestStore(dataDir string, extraDirs ...string) (*ManifestStore, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, fmt.Errorf("extension store dataDir must not be empty")
	}
	userDir := filepath.Join(dataDir, "extensions")
	if err := os.MkdirAll(userDir, 0o755); err != nil {
		return nil, fmt.Errorf("create extensions dir: %w", err)
	}

	searchDirs := make([]string, 0, len(extraDirs)+1)
	if wd, err := os.Getwd(); err == nil {
		localExt := filepath.Join(wd, "extensions")
		if filepath.Clean(localExt) != filepath.Clean(userDir) {
			searchDirs = append(searchDirs, localExt)
		}
	}
	for _, d := range extraDirs {
		if strings.TrimSpace(d) != "" {
			searchDirs = append(searchDirs, d)
		}
	}

	store := &ManifestStore{
		userDir:    userDir,
		searchDirs: searchDirs,
		manifests:  make(map[string]ExtensionManifest),
	}

	if err := store.Reload(); err != nil {
		return nil, err
	}
	return store, nil
}

// Reload rescans bundled search directories (./extensions/*.json) and <dataDir>/extensions/*.json.
// Files in <dataDir>/extensions take highest precedence so user edits override bundled manifests.
func (s *ManifestStore) Reload() error {
	loaded := make(map[string]ExtensionManifest)

	// Scan static/bundled directories first (lower precedence than userDir).
	for _, dir := range s.searchDirs {
		if err := loadManifestDir(dir, loaded); err != nil {
			return err
		}
	}

	// Scan userDir last so persisted toggles/edits take precedence.
	if err := loadManifestDir(s.userDir, loaded); err != nil {
		return err
	}

	s.mu.Lock()
	s.manifests = loaded
	s.mu.Unlock()
	return nil
}

func loadManifestDir(dir string, target map[string]ExtensionManifest) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read extensions dir %s: %w", dir, err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		fullPath := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		var m ExtensionManifest
		if err := json.Unmarshal(raw, &m); err != nil {
			continue
		}
		m.ID = strings.TrimSpace(m.ID)
		m.Name = strings.TrimSpace(m.Name)
		if m.ID == "" || m.Name == "" {
			continue
		}
		m.SourcePath = fullPath
		target[m.ID] = m.Clone()
	}
	return nil
}

// List returns all registered extension manifests sorted cleanly (user extensions & builtins).
func (s *ManifestStore) List() []ExtensionManifest {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]ExtensionManifest, 0, len(s.manifests))
	for _, m := range s.manifests {
		out = append(out, m.Clone())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Builtin != out[j].Builtin {
			return !out[i].Builtin // custom/user-installed extensions first
		}
		if out[i].Name != out[j].Name {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Get retrieves a manifest by ID.
func (s *ManifestStore) Get(id string) (ExtensionManifest, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	m, ok := s.manifests[strings.TrimSpace(id)]
	if !ok {
		return ExtensionManifest{}, false
	}
	return m.Clone(), true
}

// Save validates and persists an ExtensionManifest to <dataDir>/extensions/<id>.json.
func (s *ManifestStore) Save(m ExtensionManifest) (ExtensionManifest, error) {
	m = m.Clone()
	m.ID = strings.TrimSpace(m.ID)
	m.Name = strings.TrimSpace(m.Name)
	if m.Name == "" {
		return ExtensionManifest{}, fmt.Errorf("%w: name is required", ErrInvalidManifest)
	}
	if m.ID == "" {
		slug := browser.SanitizeProfileSegment(strings.ToLower(m.Name))
		if slug == "" {
			slug = "ext"
		}
		m.ID = fmt.Sprintf("ext-%s-%s", slug, crypto.GenerateRandomToken(3))
	}
	if m.Version == "" {
		m.Version = "1.0.0"
	}
	m.UpdatedAt = time.Now().UnixMilli()

	filePath := s.manifestFilePath(m.ID)
	m.SourcePath = filePath

	encoded, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return ExtensionManifest{}, fmt.Errorf("marshal manifest: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.WriteFile(filePath, encoded, 0o644); err != nil {
		return ExtensionManifest{}, fmt.Errorf("write manifest %s: %w", filePath, err)
	}
	s.manifests[m.ID] = m.Clone()
	return m.Clone(), nil
}

// SetEnabled toggles the Enabled status of an extension manifest and persists it.
func (s *ManifestStore) SetEnabled(id string, enabled bool) (ExtensionManifest, error) {
	return s.Update(id, ManifestPatch{Enabled: &enabled})
}

// Update applies partial updates to an existing manifest and persists the result.
func (s *ManifestStore) Update(id string, patch ManifestPatch) (ExtensionManifest, error) {
	existing, ok := s.Get(id)
	if !ok {
		return ExtensionManifest{}, ErrExtensionNotFound
	}

	if patch.Name != nil && strings.TrimSpace(*patch.Name) != "" {
		existing.Name = strings.TrimSpace(*patch.Name)
	}
	if patch.Description != nil {
		existing.Description = *patch.Description
	}
	if patch.Enabled != nil {
		existing.Enabled = *patch.Enabled
	}
	if patch.BaseURL != nil {
		existing.BaseURL = strings.TrimSpace(*patch.BaseURL)
	}
	if patch.WebhookURL != nil {
		existing.WebhookURL = strings.TrimSpace(*patch.WebhookURL)
	}
	if patch.WebhookSecret != nil {
		existing.WebhookSecret = *patch.WebhookSecret
	}
	if patch.Events != nil {
		existing.Events = append([]string(nil), patch.Events...)
	}
	if patch.Settings != nil {
		if existing.Settings == nil {
			existing.Settings = make(map[string]any, len(patch.Settings))
		}
		for k, v := range patch.Settings {
			existing.Settings[k] = v
		}
	}

	return s.Save(existing)
}

// Delete removes an extension manifest from memory and deletes its file from <dataDir>/extensions if present.
func (s *ManifestStore) Delete(id string) error {
	id = strings.TrimSpace(id)
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.manifests[id]; !ok {
		return ErrExtensionNotFound
	}
	delete(s.manifests, id)

	filePath := s.manifestFilePath(id)
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove manifest file %s: %w", filePath, err)
	}
	return nil
}

func (s *ManifestStore) manifestFilePath(id string) string {
	seg := browser.SanitizeProfileSegment(id)
	if seg == "" {
		seg = "extension"
	}
	return filepath.Join(s.userDir, seg+".json")
}
