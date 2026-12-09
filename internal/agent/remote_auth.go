package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
	"github.com/relaymesh/relaymesh/pkg/crypto"
)

const (
	remoteAuthTimeout       = 25 * time.Second
	remoteAuthMaxFailures   = 5
	remoteAuthCooldown      = 60 * time.Second
	defaultRemotePassLength = 8
)

// RemoteCredentialsSnapshot holds the Node's exclusive Device Code and rotating ephemeral passcode.
type RemoteCredentialsSnapshot struct {
	DeviceCode        string
	Passcode          string
	Policy            string
	PasscodeCreatedAt int64
	PasscodeExpiresAt int64
}

type remoteCredentialManager struct {
	mu sync.Mutex

	deviceCode  string
	passcode    string
	policy      string
	createdAt   time.Time
	expiresAt   time.Time
	failCount   int
	lockedUntil time.Time
}

func newRemoteCredentialManager(deviceCode, policy, initialPasscode string) *remoteCredentialManager {
	code := appcatalog.NormalizeDeviceCode(deviceCode)
	if len(code) < 6 {
		code = appcatalog.GenerateDeviceCode()
	}
	normPolicy := appcatalog.NormalizePasscodePolicy(policy)
	pass := appcatalog.NormalizeRemotePasscode(initialPasscode)
	if len(pass) < 6 {
		pass = appcatalog.GenerateRemotePasscode(defaultRemotePassLength)
	}
	now := time.Now()
	return &remoteCredentialManager{
		deviceCode: code,
		passcode:   pass,
		policy:     normPolicy,
		createdAt:  now,
		expiresAt:  now.Add(appcatalog.PasscodePolicyDuration(normPolicy)),
	}
}

// ensureFreshLocked enforces the mandatory auto-rotation policy whenever expired.
func (m *remoteCredentialManager) ensureFreshLocked(now time.Time) bool {
	if !now.Before(m.expiresAt) || len(m.passcode) < 6 {
		m.passcode = appcatalog.GenerateRemotePasscode(defaultRemotePassLength)
		m.createdAt = now
		m.expiresAt = now.Add(appcatalog.PasscodePolicyDuration(m.policy))
		return true
	}
	return false
}

func (m *remoteCredentialManager) Snapshot() (RemoteCredentialsSnapshot, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rotated := m.ensureFreshLocked(time.Now())
	return RemoteCredentialsSnapshot{
		DeviceCode:        m.deviceCode,
		Passcode:          m.passcode,
		Policy:            m.policy,
		PasscodeCreatedAt: m.createdAt.UnixMilli(),
		PasscodeExpiresAt: m.expiresAt.UnixMilli(),
	}, rotated
}

func (m *remoteCredentialManager) DeviceCode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.deviceCode
}

func (m *remoteCredentialManager) SetDeviceCode(newCode string) string {
	norm := appcatalog.NormalizeDeviceCode(newCode)
	if len(norm) < 6 {
		norm = appcatalog.GenerateDeviceCode()
	}
	m.mu.Lock()
	m.deviceCode = norm
	m.mu.Unlock()
	return norm
}

func (m *remoteCredentialManager) SetPolicy(policy string) RemoteCredentialsSnapshot {
	norm := appcatalog.NormalizePasscodePolicy(policy)
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.policy = norm
	newExp := m.createdAt.Add(appcatalog.PasscodePolicyDuration(norm))
	if !now.Before(newExp) {
		m.passcode = appcatalog.GenerateRemotePasscode(defaultRemotePassLength)
		m.createdAt = now
		m.expiresAt = now.Add(appcatalog.PasscodePolicyDuration(norm))
	} else {
		m.expiresAt = newExp
	}
	return RemoteCredentialsSnapshot{
		DeviceCode:        m.deviceCode,
		Passcode:          m.passcode,
		Policy:            m.policy,
		PasscodeCreatedAt: m.createdAt.UnixMilli(),
		PasscodeExpiresAt: m.expiresAt.UnixMilli(),
	}
}

func (m *remoteCredentialManager) RotatePasscode() RemoteCredentialsSnapshot {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.passcode = appcatalog.GenerateRemotePasscode(defaultRemotePassLength)
	m.createdAt = now
	m.expiresAt = now.Add(appcatalog.PasscodePolicyDuration(m.policy))
	m.failCount = 0
	return RemoteCredentialsSnapshot{
		DeviceCode:        m.deviceCode,
		Passcode:          m.passcode,
		Policy:            m.policy,
		PasscodeCreatedAt: m.createdAt.UnixMilli(),
		PasscodeExpiresAt: m.expiresAt.UnixMilli(),
	}
}

// VerifyProof checks device code + HMAC proof against the live passcode.
// Returns (ok, rotatedDueToBruteForce, errMessage).
func (m *remoteCredentialManager) VerifyProof(gotDeviceCode, nonce, proof string) (bool, bool, string) {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.lockedUntil.IsZero() && now.Before(m.lockedUntil) {
		rem := int(time.Until(m.lockedUntil).Seconds()) + 1
		return false, false, fmt.Sprintf("连接码尝试次数过多，已安全锁定，请 %d 秒后使用新密钥重试", rem)
	}
	if !m.lockedUntil.IsZero() && !now.Before(m.lockedUntil) {
		m.lockedUntil = time.Time{}
		m.failCount = 0
	}

	m.ensureFreshLocked(now)

	if appcatalog.NormalizeDeviceCode(gotDeviceCode) != m.deviceCode {
		m.failCount++
		if m.failCount >= remoteAuthMaxFailures {
			m.lockedUntil = now.Add(remoteAuthCooldown)
			m.passcode = appcatalog.GenerateRemotePasscode(defaultRemotePassLength)
			m.createdAt = now
			m.expiresAt = now.Add(appcatalog.PasscodePolicyDuration(m.policy))
			return false, true, "设备码不匹配且失败次数过多，连接密钥已自动刷新并锁定 60 秒"
		}
		return false, false, "专属设备码不匹配，请核对远端节点设备码"
	}

	if !appcatalog.VerifyRemoteAuthProof(m.deviceCode, m.passcode, nonce, proof) {
		m.failCount++
		if m.failCount >= remoteAuthMaxFailures {
			m.lockedUntil = now.Add(remoteAuthCooldown)
			m.passcode = appcatalog.GenerateRemotePasscode(defaultRemotePassLength)
			m.createdAt = now
			m.expiresAt = now.Add(appcatalog.PasscodePolicyDuration(m.policy))
			return false, true, "连接密钥校验连续失败，已强制刷新密钥并触发 60 秒防护锁定"
		}
		return false, false, "动态连接密钥错误或已过期刷新，请在远端节点查看最新连接码"
	}

	m.failCount = 0
	return true, false, ""
}

func (m *remoteCredentialManager) ShouldRotateAfterSession() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.policy == appcatalog.PasscodePolicyAfterSession
}

// =========================================================================
// Active Remote-Control & App-Tunnel Session Guard (Instant Secure Teardown)
// =========================================================================

type activeSessionHandle struct {
	id        string
	appID     string
	isRemote  bool
	cancel    context.CancelFunc
	onRevoke  func(reason string)
	closer    io.Closer
	startedAt time.Time
}

type activeSessionRegistry struct {
	mu       sync.Mutex
	sessions map[string]*activeSessionHandle
	remCount atomic.Int32
}

func newActiveSessionRegistry() *activeSessionRegistry {
	return &activeSessionRegistry{
		sessions: make(map[string]*activeSessionHandle),
	}
}

func (r *activeSessionRegistry) Register(appID string, isRemote bool, cancel context.CancelFunc, closer io.Closer, onRevoke func(reason string)) (string, func()) {
	id := "as-" + uuid.NewString()[:8]
	h := &activeSessionHandle{
		id:        id,
		appID:     strings.ToLower(strings.TrimSpace(appID)),
		isRemote:  isRemote,
		cancel:    cancel,
		onRevoke:  onRevoke,
		closer:    closer,
		startedAt: time.Now(),
	}
	r.mu.Lock()
	r.sessions[id] = h
	if isRemote {
		r.remCount.Add(1)
	}
	r.mu.Unlock()

	var once sync.Once
	unregister := func() {
		once.Do(func() {
			r.mu.Lock()
			if existing, ok := r.sessions[id]; ok {
				delete(r.sessions, id)
				if existing.isRemote {
					r.remCount.Add(-1)
				}
			}
			r.mu.Unlock()
		})
	}
	return id, unregister
}

// RevokeApp immediately sends a security revocation frame, cancels context, and closes all active streams for appID.
func (r *activeSessionRegistry) RevokeApp(appID, reason string) int {
	key := strings.ToLower(strings.TrimSpace(appID))
	r.mu.Lock()
	var targets []*activeSessionHandle
	for id, h := range r.sessions {
		if h.appID == key {
			targets = append(targets, h)
			delete(r.sessions, id)
			if h.isRemote {
				r.remCount.Add(-1)
			}
		}
	}
	r.mu.Unlock()

	for _, h := range targets {
		teardownHandle(h, reason)
	}
	return len(targets)
}

// RevokeAllRemote immediately severs all active interactive remote desktop / shell sessions safely.
func (r *activeSessionRegistry) RevokeAllRemote(reason string) int {
	r.mu.Lock()
	var targets []*activeSessionHandle
	for id, h := range r.sessions {
		if h.isRemote {
			targets = append(targets, h)
			delete(r.sessions, id)
			r.remCount.Add(-1)
		}
	}
	r.mu.Unlock()

	for _, h := range targets {
		teardownHandle(h, reason)
	}
	return len(targets)
}

func (r *activeSessionRegistry) ActiveRemoteCount() int {
	v := int(r.remCount.Load())
	if v < 0 {
		return 0
	}
	return v
}

func teardownHandle(h *activeSessionHandle, reason string) {
	if h == nil {
		return
	}
	if h.onRevoke != nil {
		// Best-effort encrypted revocation notification before severing stream.
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.onRevoke(reason)
		}()
		select {
		case <-done:
		case <-time.After(300 * time.Millisecond):
		}
	}
	if h.cancel != nil {
		h.cancel()
	}
	if h.closer != nil {
		_ = h.closer.Close()
	}
}

// =========================================================================
// End-to-End Challenge-Response Handshake over Remote Desktop / Shell Stream
// =========================================================================

var errRemoteAuthFailed = errors.New("remote control challenge-response authentication failed")

func (a *Agent) verifyRemoteDesktopAuth(ctx context.Context, stream interface {
	io.ReadWriter
	SetDeadline(time.Time) error
}, sendMsg func(appcatalog.RemoteDesktopMsg) error) error {
	nonce := crypto.GenerateRandomToken(24)
	snap, _ := a.creds.Snapshot()

	if err := sendMsg(appcatalog.RemoteDesktopMsg{
		Type:       "auth_challenge",
		Nonce:      nonce,
		DeviceCode: snap.DeviceCode,
		ExpiresAt:  snap.PasscodeExpiresAt,
		Message:    "请输入远端节点专属设备码与动态连接密钥",
	}); err != nil {
		return err
	}

	_ = stream.SetDeadline(time.Now().Add(remoteAuthTimeout))
	defer func() { _ = stream.SetDeadline(time.Time{}) }()

	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var resp appcatalog.RemoteDesktopMsg
		if err := appcatalog.ReadLargeJSONFrame(stream, &resp); err != nil {
			return err
		}
		if resp.Type != "auth_response" {
			continue
		}
		ok, rotated, errMsg := a.creds.VerifyProof(resp.DeviceCode, nonce, resp.AuthProof)
		if ok {
			_ = sendMsg(appcatalog.RemoteDesktopMsg{
				Type:       "auth_ok",
				DeviceCode: snap.DeviceCode,
				Message:    "身份校验通过，安全远程控制已建立",
			})
			a.telemetry.addLog("info", "远程桌面动态密钥校验通过，会话已授权")
			return nil
		}
		a.telemetry.blockedStreams.Add(1)
		a.telemetry.addLog("warn", fmt.Sprintf("拒绝未通过密钥校验的远程桌面连接: %s", errMsg))
		if rotated {
			a.telemetry.addLog("warn", "触发防暴力破解保护：远程连接密钥已强制刷新")
		}
		_ = sendMsg(appcatalog.RemoteDesktopMsg{
			Type:    "auth_failed",
			Reason:  errMsg,
			Message: errMsg,
		})
		return errRemoteAuthFailed
	}
	return errRemoteAuthFailed
}

func (a *Agent) verifyRemoteShellAuth(ctx context.Context, stream interface {
	io.ReadWriter
	SetDeadline(time.Time) error
}, sendMsg func(appcatalog.RemoteShellMsg) error) error {
	nonce := crypto.GenerateRandomToken(24)
	snap, _ := a.creds.Snapshot()

	if err := sendMsg(appcatalog.RemoteShellMsg{
		Type:       "auth_challenge",
		Nonce:      nonce,
		DeviceCode: snap.DeviceCode,
		Message:    "请输入远端节点专属设备码与动态连接密钥",
	}); err != nil {
		return err
	}

	_ = stream.SetDeadline(time.Now().Add(remoteAuthTimeout))
	defer func() { _ = stream.SetDeadline(time.Time{}) }()

	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var resp appcatalog.RemoteShellMsg
		if err := appcatalog.ReadLargeJSONFrame(stream, &resp); err != nil {
			return err
		}
		if resp.Type != "auth_response" {
			continue
		}
		ok, rotated, errMsg := a.creds.VerifyProof(resp.DeviceCode, nonce, resp.AuthProof)
		if ok {
			_ = sendMsg(appcatalog.RemoteShellMsg{
				Type:       "auth_ok",
				DeviceCode: snap.DeviceCode,
				Message:    "身份校验通过，安全远程命令行已建立",
			})
			a.telemetry.addLog("info", "远程命令行动态密钥校验通过，会话已授权")
			return nil
		}
		a.telemetry.blockedStreams.Add(1)
		a.telemetry.addLog("warn", fmt.Sprintf("拒绝未通过密钥校验的远程命令行连接: %s", errMsg))
		if rotated {
			a.telemetry.addLog("warn", "触发防暴力破解保护：远程连接密钥已强制刷新")
		}
		_ = sendMsg(appcatalog.RemoteShellMsg{
			Type:    "auth_failed",
			Reason:  errMsg,
			Message: errMsg,
		})
		return errRemoteAuthFailed
	}
	return errRemoteAuthFailed
}
