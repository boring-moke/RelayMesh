package browser

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const badgeExtensionDirName = "relaymesh-badge-ext"

type mv3Manifest struct {
	ManifestVersion int                `json:"manifest_version"`
	Name            string             `json:"name"`
	Version         string             `json:"version"`
	Description     string             `json:"description"`
	ContentScripts  []mv3ContentScript `json:"content_scripts"`
}

type mv3ContentScript struct {
	Matches   []string `json:"matches"`
	JS        []string `json:"js"`
	RunAt     string   `json:"run_at"`
	AllFrames bool     `json:"all_frames"`
}

type badgePayload struct {
	NodeID    string `json:"nodeId"`
	NodeName  string `json:"nodeName"`
	ExitIP    string `json:"exitIp"`
	LocalPort int    `json:"localPort"`
	ProxyURL  string `json:"proxyUrl"`
}

// GenerateBadgeExtension creates a Manifest V3 Chrome/Edge extension inside
// <UserDataDir>/relaymesh-badge-ext/ with manifest.json and content.js.
// The extension renders a sleek, collapsible floating status pill in the bottom-right
// corner showing: RelayMesh | <NodeName> | <ExitIP> | Port:<LocalPort>.
func GenerateBadgeExtension(cfg BrowserProfileConfig) (string, error) {
	if strings.TrimSpace(cfg.UserDataDir) == "" {
		return "", fmt.Errorf("browser userDataDir must not be empty")
	}
	absProfile, err := filepath.Abs(cfg.UserDataDir)
	if err != nil {
		return "", fmt.Errorf("resolve userDataDir: %w", err)
	}
	extDir := filepath.Join(absProfile, badgeExtensionDirName)
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		return "", fmt.Errorf("create badge extension dir: %w", err)
	}

	nodeName := cfg.EffectiveNodeName()
	exitIP := strings.TrimSpace(cfg.ExitIP)
	if exitIP == "" {
		exitIP = "pending"
	}
	localPort := cfg.EffectiveLocalPort()

	manifest := mv3Manifest{
		ManifestVersion: 3,
		Name:            fmt.Sprintf("RelayMesh Channel Badge (%s)", nodeName),
		Version:         "1.0.0",
		Description:     "Displays the active RelayMesh remote exit channel and local proxy port for this isolated browser profile.",
		ContentScripts: []mv3ContentScript{
			{
				Matches:   []string{"<all_urls>"},
				JS:        []string{"content.js"},
				RunAt:     "document_idle",
				AllFrames: false,
			},
		},
	}

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal badge manifest: %w", err)
	}
	manifestPath := filepath.Join(extDir, "manifest.json")
	if err := os.WriteFile(manifestPath, manifestBytes, 0o644); err != nil {
		return "", fmt.Errorf("write badge manifest.json: %w", err)
	}

	payloadBytes, err := json.Marshal(badgePayload{
		NodeID:    cfg.NodeID,
		NodeName:  nodeName,
		ExitIP:    exitIP,
		LocalPort: localPort,
		ProxyURL:  cfg.ProxyURL,
	})
	if err != nil {
		return "", fmt.Errorf("marshal badge payload: %w", err)
	}

	contentJS := buildBadgeContentJS(string(payloadBytes))
	contentPath := filepath.Join(extDir, "content.js")
	if err := os.WriteFile(contentPath, []byte(contentJS), 0o644); err != nil {
		return "", fmt.Errorf("write badge content.js: %w", err)
	}

	return extDir, nil
}

func buildBadgeContentJS(payloadJSON string) string {
	return fmt.Sprintf(`(() => {
  'use strict';
  if (window.top !== window.self) return;
  if (window.__relaymeshBadgeInjected) return;
  window.__relaymeshBadgeInjected = true;

  const INFO = %s;
  const STORAGE_KEY = 'relaymesh_badge_collapsed_v1';

  const mount = () => {
    const rootTarget = document.body || document.documentElement;
    if (!rootTarget || document.getElementById('__relaymesh_channel_badge_host')) return;

    const host = document.createElement('div');
    host.id = '__relaymesh_channel_badge_host';
    host.style.cssText = 'all:initial;position:fixed;right:14px;bottom:14px;z-index:2147483647;pointer-events:auto;';

    const shadow = host.attachShadow({ mode: 'closed' });

    const style = document.createElement('style');
    style.textContent = [
      ':host { all: initial; }',
      '.rm-pill {',
      '  display: inline-flex; align-items: center; gap: 7px;',
      '  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Inter, sans-serif;',
      '  font-size: 11.5px; line-height: 1; letter-spacing: 0.01em;',
      '  color: #e2e8f0; background: rgba(15, 23, 42, 0.88);',
      '  backdrop-filter: blur(10px); -webkit-backdrop-filter: blur(10px);',
      '  border: 1px solid rgba(56, 189, 248, 0.35);',
      '  border-radius: 9999px; padding: 6px 11px;',
      '  box-shadow: 0 6px 20px rgba(2, 6, 23, 0.42);',
      '  cursor: pointer; user-select: none;',
      '  transition: opacity 0.18s ease, transform 0.18s ease, background 0.18s ease;',
      '  opacity: 0.86;',
      '}',
      '.rm-pill:hover { opacity: 1; background: rgba(15, 23, 42, 0.96); transform: translateY(-1px); }',
      '.rm-dot {',
      '  width: 7px; height: 7px; border-radius: 50%%; flex-shrink: 0;',
      '  background: #22c55e; box-shadow: 0 0 0 2px rgba(34, 197, 94, 0.25);',
      '}',
      '.rm-text { white-space: nowrap; font-weight: 500; }',
      '.rm-brand { color: #38bdf8; font-weight: 700; }',
      '.rm-sep { color: #64748b; margin: 0 3px; }',
      '.rm-ip { color: #a7f3d0; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }',
      '.rm-port { color: #cbd5e1; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }',
      '.rm-pill.collapsed { padding: 6px 8px; gap: 5px; }',
      '.rm-pill.collapsed .rm-detail { display: none; }',
      '.rm-toggle { color: #94a3b8; font-size: 10px; margin-left: 2px; }'
    ].join('\n');

    const pill = document.createElement('div');
    pill.className = 'rm-pill';
    pill.setAttribute('role', 'status');
    const portLabel = INFO.localPort > 0 ? String(INFO.localPort) : 'auto';
    const fullText = 'RelayMesh | ' + INFO.nodeName + ' | ' + INFO.exitIp + ' | Port:' + portLabel;
    pill.title = fullText + (INFO.nodeId ? ' (Node: ' + INFO.nodeId + ')' : '') + ' — Click to collapse/expand';

    const dot = document.createElement('span');
    dot.className = 'rm-dot';

    const brand = document.createElement('span');
    brand.className = 'rm-brand';
    brand.textContent = 'RelayMesh';

    const detail = document.createElement('span');
    detail.className = 'rm-detail rm-text';

    const sep1 = document.createElement('span');
    sep1.className = 'rm-sep';
    sep1.textContent = '|';

    const nodeSpan = document.createElement('span');
    nodeSpan.textContent = INFO.nodeName;

    const sep2 = document.createElement('span');
    sep2.className = 'rm-sep';
    sep2.textContent = '|';

    const ipSpan = document.createElement('span');
    ipSpan.className = 'rm-ip';
    ipSpan.textContent = INFO.exitIp;

    const sep3 = document.createElement('span');
    sep3.className = 'rm-sep';
    sep3.textContent = '|';

    const portSpan = document.createElement('span');
    portSpan.className = 'rm-port';
    portSpan.textContent = 'Port:' + portLabel;

    detail.append(sep1, nodeSpan, sep2, ipSpan, sep3, portSpan);

    const toggle = document.createElement('span');
    toggle.className = 'rm-toggle';

    const applyState = (collapsed) => {
      pill.classList.toggle('collapsed', collapsed);
      toggle.textContent = collapsed ? '+' : '−';
      pill.dataset.label = fullText;
    };

    let collapsed = false;
    try {
      collapsed = window.sessionStorage.getItem(STORAGE_KEY) === '1';
    } catch (_) {}
    applyState(collapsed);

    pill.addEventListener('click', (e) => {
      e.stopPropagation();
      collapsed = !collapsed;
      applyState(collapsed);
      try {
        window.sessionStorage.setItem(STORAGE_KEY, collapsed ? '1' : '0');
      } catch (_) {}
    });

    pill.append(dot, brand, detail, toggle);
    shadow.append(style, pill);
    rootTarget.appendChild(host);
  };

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', mount, { once: true });
  } else {
    mount();
  }
})();
`, payloadJSON)
}
