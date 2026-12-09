package extensions

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/relaymesh/relaymesh/internal/browser"
)

const (
	defaultWebhookTimeout   = 5 * time.Second
	defaultActionTimeout    = 20 * time.Second
	defaultWebhookQueueSize = 256
	defaultWebhookWorkers   = 4
	maxResponseBodyBytes    = 1 << 20 // 1 MiB
)

// NodeActionContext carries full channel and API context passed when invoking an extension's NodeAction.
type NodeActionContext struct {
	NodeID          string         `json:"nodeId"`
	NodeName        string         `json:"nodeName"`
	ExitIP          string         `json:"exitIp"`
	SocksProxyURL   string         `json:"socksProxyUrl"`
	HTTPProxyURL    string         `json:"httpProxyUrl"`
	UnifiedProxyURL string         `json:"unifiedProxyUrl"`
	LocalPort       int            `json:"localPort"`
	APIBaseURL      string         `json:"apiBaseUrl"`
	Params          map[string]any `json:"params,omitempty"`
}

// ActionResult summarizes the outcome of invoking a NodeAction.
type ActionResult struct {
	OK          bool           `json:"ok"`
	ExtensionID string         `json:"extensionId"`
	ActionID    string         `json:"actionId"`
	StatusCode  int            `json:"statusCode,omitempty"`
	Output      string         `json:"output,omitempty"`
	Data        map[string]any `json:"data,omitempty"`
	DurationMs  int64          `json:"durationMs"`
	Error       string         `json:"error,omitempty"`
}

type webhookDeliveryJob struct {
	manifest ExtensionManifest
	event    ExtensionEvent
}

// WebhookDispatcher handles non-blocking outbound event webhook delivery and synchronous NodeAction execution.
type WebhookDispatcher struct {
	client     *http.Client
	actionHTTP *http.Client

	mu     sync.RWMutex
	closed bool
	queue  chan webhookDeliveryJob
	wg     sync.WaitGroup
}

// NewWebhookDispatcher initializes an async dispatcher with a bounded worker pool.
func NewWebhookDispatcher(timeout time.Duration) *WebhookDispatcher {
	if timeout <= 0 {
		timeout = defaultWebhookTimeout
	}
	d := &WebhookDispatcher{
		client:     &http.Client{Timeout: timeout},
		actionHTTP: &http.Client{Timeout: defaultActionTimeout},
		queue:      make(chan webhookDeliveryJob, defaultWebhookQueueSize),
	}
	for i := 0; i < defaultWebhookWorkers; i++ {
		d.wg.Add(1)
		go d.worker()
	}
	return d
}

// SetHTTPClients overrides the underlying HTTP clients used for outbound event webhooks and actions.
func (d *WebhookDispatcher) SetHTTPClients(webhookClient, actionClient *http.Client) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if webhookClient != nil {
		d.client = webhookClient
	}
	if actionClient != nil {
		d.actionHTTP = actionClient
	}
}

func (d *WebhookDispatcher) httpClients() (*http.Client, *http.Client) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.client, d.actionHTTP
}

// AttachToBus subscribes the dispatcher to EventBus so matching events are asynchronously
// POSTed to all enabled manifests in store that configure WebhookURL.
func (d *WebhookDispatcher) AttachToBus(bus *EventBus, store *ManifestStore) func() {
	if bus == nil || store == nil {
		return func() {}
	}
	return bus.OnEvent(func(evt ExtensionEvent) {
		manifests := store.List()
		for _, m := range manifests {
			if !m.Enabled || strings.TrimSpace(m.WebhookURL) == "" {
				continue
			}
			if !m.SubscribesTo(evt.Type) {
				continue
			}
			d.Enqueue(m, evt)
		}
	})
}

// Enqueue schedules a non-blocking webhook delivery; drops safely if the queue is full or closed.
func (d *WebhookDispatcher) Enqueue(manifest ExtensionManifest, event ExtensionEvent) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.closed {
		return false
	}
	select {
	case d.queue <- webhookDeliveryJob{manifest: manifest.Clone(), event: cloneEvent(event)}:
		return true
	default:
		return false
	}
}

// Close stops accepting new webhook deliveries and waits for in-flight workers to drain.
func (d *WebhookDispatcher) Close() {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.closed = true
	close(d.queue)
	d.mu.Unlock()
	d.wg.Wait()
}

func (d *WebhookDispatcher) worker() {
	defer d.wg.Done()
	for job := range d.queue {
		_ = d.deliverWebhook(context.Background(), job.manifest, job.event)
	}
}

func (d *WebhookDispatcher) deliverWebhook(ctx context.Context, manifest ExtensionManifest, event ExtensionEvent) error {
	targetURL := resolveActionURL(manifest.BaseURL, manifest.WebhookURL)
	if targetURL == "" {
		return fmt.Errorf("empty webhook URL for extension %s", manifest.ID)
	}

	body, err := json.Marshal(event)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "RelayMesh-Extension-Dispatcher/1.0")
	req.Header.Set("X-RelayMesh-Event", event.Type)
	req.Header.Set("X-RelayMesh-Event-ID", event.ID)
	req.Header.Set("X-RelayMesh-Extension-ID", manifest.ID)
	if manifest.WebhookSecret != "" {
		req.Header.Set("X-RelayMesh-Signature", "sha256="+signHMACSHA256(body, manifest.WebhookSecret))
	}

	webhookClient, _ := d.httpClients()
	resp, err := webhookClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

// InvokeAction executes an extension's NodeAction (HTTP webhook, local command, or URL template)
// passing the complete node and proxy channel context.
func (d *WebhookDispatcher) InvokeAction(ctx context.Context, manifest ExtensionManifest, action NodeAction, nodeCtx NodeActionContext) (ActionResult, error) {
	started := time.Now()
	result := ActionResult{
		ExtensionID: manifest.ID,
		ActionID:    action.ID,
	}

	kind := strings.ToLower(strings.TrimSpace(action.Kind))
	if kind == "" {
		if strings.TrimSpace(action.Command) != "" {
			kind = ActionKindCommand
		} else {
			kind = ActionKindWebhook
		}
	}

	var err error
	switch kind {
	case ActionKindWebhook:
		err = d.invokeWebhookAction(ctx, manifest, action, nodeCtx, &result)
	case ActionKindCommand:
		err = d.invokeCommandAction(ctx, action, nodeCtx, &result)
	case ActionKindURL:
		err = d.invokeURLAction(manifest, action, nodeCtx, &result)
	default:
		err = fmt.Errorf("unsupported action kind %q", action.Kind)
	}

	result.DurationMs = time.Since(started).Milliseconds()
	if err != nil {
		result.OK = false
		result.Error = err.Error()
		return result, err
	}
	return result, nil
}

func (d *WebhookDispatcher) invokeWebhookAction(
	ctx context.Context,
	manifest ExtensionManifest,
	action NodeAction,
	nodeCtx NodeActionContext,
	result *ActionResult,
) error {
	endpoint := strings.TrimSpace(action.Endpoint)
	if endpoint == "" {
		endpoint = strings.TrimSpace(manifest.WebhookURL)
	}
	targetURL := resolveActionURL(manifest.BaseURL, endpoint)
	if targetURL == "" {
		return fmt.Errorf("action %q has no endpoint or webhookUrl configured", action.ID)
	}

	method := strings.ToUpper(strings.TrimSpace(action.Method))
	if method == "" {
		method = http.MethodPost
	}

	payload := map[string]any{
		"extensionId":     manifest.ID,
		"actionId":        action.ID,
		"nodeId":          nodeCtx.NodeID,
		"nodeName":        nodeCtx.NodeName,
		"exitIp":          nodeCtx.ExitIP,
		"socksProxyUrl":   nodeCtx.SocksProxyURL,
		"httpProxyUrl":    nodeCtx.HTTPProxyURL,
		"unifiedProxyUrl": nodeCtx.UnifiedProxyURL,
		"localPort":       nodeCtx.LocalPort,
		"apiBaseUrl":      nodeCtx.APIBaseURL,
	}
	if len(nodeCtx.Params) > 0 {
		payload["params"] = nodeCtx.Params
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal action payload: %w", err)
	}

	reqCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithTimeout(ctx, defaultActionTimeout)
		defer cancel()
	}

	req, err := http.NewRequestWithContext(reqCtx, method, targetURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("build action request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "RelayMesh-Extension-Dispatcher/1.0")
	req.Header.Set("X-RelayMesh-Extension-ID", manifest.ID)
	req.Header.Set("X-RelayMesh-Action-ID", action.ID)
	if manifest.WebhookSecret != "" {
		req.Header.Set("X-RelayMesh-Signature", "sha256="+signHMACSHA256(bodyBytes, manifest.WebhookSecret))
	}
	for k, v := range action.Headers {
		req.Header.Set(k, v)
	}

	_, actionClient := d.httpClients()
	resp, err := actionClient.Do(req)
	if err != nil {
		return fmt.Errorf("invoke webhook %s: %w", targetURL, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
	if err != nil {
		return fmt.Errorf("read webhook response: %w", err)
	}

	result.StatusCode = resp.StatusCode
	result.Output = strings.TrimSpace(string(respBody))
	if len(respBody) > 0 {
		var parsed map[string]any
		if json.Unmarshal(respBody, &parsed) == nil {
			result.Data = parsed
		}
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		result.OK = true
		return nil
	}
	return fmt.Errorf("extension action webhook returned HTTP %d", resp.StatusCode)
}

func (d *WebhookDispatcher) invokeCommandAction(
	ctx context.Context,
	action NodeAction,
	nodeCtx NodeActionContext,
	result *ActionResult,
) error {
	command := strings.TrimSpace(action.Command)
	if command == "" {
		return fmt.Errorf("command action %q has empty command", action.ID)
	}

	vars := actionTemplateVars(nodeCtx)
	expandedArgs := make([]string, len(action.Args))
	for i, a := range action.Args {
		expandedArgs[i] = expandActionVars(a, vars)
	}

	cmdCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		cmdCtx, cancel = context.WithTimeout(ctx, defaultActionTimeout)
		defer cancel()
	}

	cmd := exec.CommandContext(cmdCtx, command, expandedArgs...)
	envOverrides := map[string]string{
		"RELAYMESH_NODE_ID":           nodeCtx.NodeID,
		"RELAYMESH_NODE_NAME":         nodeCtx.NodeName,
		"RELAYMESH_EXIT_IP":           nodeCtx.ExitIP,
		"RELAYMESH_PORT":              strconv.Itoa(nodeCtx.LocalPort),
		"RELAYMESH_SOCKS_PROXY_URL":   nodeCtx.SocksProxyURL,
		"RELAYMESH_HTTP_PROXY_URL":    nodeCtx.HTTPProxyURL,
		"RELAYMESH_UNIFIED_PROXY_URL": nodeCtx.UnifiedProxyURL,
		"RELAYMESH_API_BASE_URL":      nodeCtx.APIBaseURL,
	}
	if nodeCtx.HTTPProxyURL != "" {
		envOverrides["HTTP_PROXY"] = nodeCtx.HTTPProxyURL
		envOverrides["HTTPS_PROXY"] = nodeCtx.HTTPProxyURL
	}
	if nodeCtx.SocksProxyURL != "" {
		envOverrides["ALL_PROXY"] = nodeCtx.SocksProxyURL
	}
	cmd.Env = browser.MergeEnv(os.Environ(), envOverrides)

	out, err := cmd.CombinedOutput()
	result.Output = strings.TrimSpace(string(out))
	if err != nil {
		return fmt.Errorf("command %q failed: %w", command, err)
	}
	result.OK = true
	return nil
}

func (d *WebhookDispatcher) invokeURLAction(
	manifest ExtensionManifest,
	action NodeAction,
	nodeCtx NodeActionContext,
	result *ActionResult,
) error {
	vars := actionTemplateVars(nodeCtx)
	expanded := expandActionVars(action.Endpoint, vars)
	resolved := resolveActionURL(manifest.BaseURL, expanded)
	if resolved == "" {
		return fmt.Errorf("url action %q resolved to empty URL", action.ID)
	}
	result.OK = true
	result.Output = resolved
	result.Data = map[string]any{"url": resolved}
	return nil
}

func resolveActionURL(baseURL, endpoint string) string {
	endpoint = strings.TrimSpace(endpoint)
	baseURL = strings.TrimSpace(baseURL)
	if endpoint == "" {
		return ""
	}
	if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
		return endpoint
	}
	if baseURL == "" {
		return endpoint
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(endpoint, "/")
	}
	rel, err := url.Parse(endpoint)
	if err != nil {
		return strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(endpoint, "/")
	}
	return base.ResolveReference(rel).String()
}

func actionTemplateVars(c NodeActionContext) map[string]string {
	portStr := ""
	if c.LocalPort > 0 {
		portStr = strconv.Itoa(c.LocalPort)
	}
	return map[string]string{
		"{{NODE_ID}}":           c.NodeID,
		"{{NODE_NAME}}":         c.NodeName,
		"{{EXIT_IP}}":           c.ExitIP,
		"{{PORT}}":              portStr,
		"{{PROXY_URL}}":         c.SocksProxyURL,
		"{{SOCKS_URL}}":         c.SocksProxyURL,
		"{{HTTP_PROXY_URL}}":    c.HTTPProxyURL,
		"{{UNIFIED_PROXY_URL}}": c.UnifiedProxyURL,
		"{{API_BASE_URL}}":      c.APIBaseURL,
	}
}

func expandActionVars(input string, vars map[string]string) string {
	out := input
	for k, v := range vars {
		if strings.Contains(out, k) {
			out = strings.ReplaceAll(out, k, v)
		}
	}
	return out
}

func signHMACSHA256(payload []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}
