package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	HeaderAuthTimestamp = "X-RelayMesh-Timestamp"
	HeaderAuthNonce     = "X-RelayMesh-Nonce"
	HeaderAuthProof     = "X-RelayMesh-Proof"
)

const (
	// DefaultMaxClockSkew bounds acceptable clock drift on HMAC handshakes.
	DefaultMaxClockSkew = 120 * time.Second
	maxReplayEntries    = 16384
)

var (
	ErrClockSkew      = errors.New("handshake timestamp outside allowed window")
	ErrInvalidNonce   = errors.New("handshake nonce is missing or too short")
	ErrReplayedNonce  = errors.New("handshake nonce replay detected")
	ErrInvalidAuthMAC = errors.New("handshake authentication proof mismatch")
)

// ComputeHandshakeProof derives an anti-replay HMAC-SHA256 authentication proof.
// The raw shared secret is never transmitted over the wire.
func ComputeHandshakeProof(secret, role, identity string, timestampSec int64, nonce string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("RMSH-v2|"))
	mac.Write([]byte(role))
	mac.Write([]byte("|"))
	mac.Write([]byte(identity))
	mac.Write([]byte("|"))
	mac.Write([]byte(strconv.FormatInt(timestampSec, 10)))
	mac.Write([]byte("|"))
	mac.Write([]byte(nonce))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyHandshakeProof validates timestamp freshness, nonce strength, and constant-time HMAC proof.
func VerifyHandshakeProof(secret, role, identity string, timestampSec int64, nonce, proof string, maxSkew time.Duration) error {
	if secret == "" {
		return ErrInvalidAuthMAC
	}
	if len(strings.TrimSpace(nonce)) < 16 {
		return ErrInvalidNonce
	}
	if maxSkew <= 0 {
		maxSkew = DefaultMaxClockSkew
	}
	now := time.Now().Unix()
	delta := now - timestampSec
	if delta < 0 {
		delta = -delta
	}
	if time.Duration(delta)*time.Second > maxSkew {
		return ErrClockSkew
	}

	expected := ComputeHandshakeProof(secret, role, identity, timestampSec, nonce)
	gotBytes, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(proof)))
	if err != nil {
		return ErrInvalidAuthMAC
	}
	expBytes, _ := hex.DecodeString(expected)
	if !hmac.Equal(gotBytes, expBytes) {
		return ErrInvalidAuthMAC
	}
	return nil
}

// ReplayGuard maintains a bounded sliding-window cache of seen handshake nonces.
type ReplayGuard struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[string]int64
}

// NewReplayGuard creates a ReplayGuard retaining nonces for ttl.
func NewReplayGuard(ttl time.Duration) *ReplayGuard {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &ReplayGuard{
		ttl:     ttl,
		entries: make(map[string]int64, 1024),
	}
}

// CheckAndRecord returns ErrReplayedNonce if nonce was already seen within the window.
func (g *ReplayGuard) CheckAndRecord(nonce string) error {
	now := time.Now().Unix()
	cutoff := now - int64(g.ttl.Seconds())

	g.mu.Lock()
	defer g.mu.Unlock()

	if len(g.entries) >= maxReplayEntries {
		for k, exp := range g.entries {
			if exp < cutoff {
				delete(g.entries, k)
			}
		}
		// Hard cap eviction if still full under DoS flood.
		if len(g.entries) >= maxReplayEntries {
			for k := range g.entries {
				delete(g.entries, k)
				if len(g.entries) < maxReplayEntries/2 {
					break
				}
			}
		}
	}

	if ts, exists := g.entries[nonce]; exists && ts >= cutoff {
		return ErrReplayedNonce
	}
	g.entries[nonce] = now
	return nil
}

// ComputeControlHTTPProof derives an anti-replay HMAC-SHA256 signature bound to HTTP method,
// request path, Unix timestamp, and a high-entropy single-use nonce.
func ComputeControlHTTPProof(secret, method, path string, timestampSec int64, nonce string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("RMSH-HTTP-v2|"))
	mac.Write([]byte(strings.ToUpper(strings.TrimSpace(method))))
	mac.Write([]byte("|"))
	mac.Write([]byte(strings.TrimSpace(path)))
	mac.Write([]byte("|"))
	mac.Write([]byte(strconv.FormatInt(timestampSec, 10)))
	mac.Write([]byte("|"))
	mac.Write([]byte(strings.TrimSpace(nonce)))
	return hex.EncodeToString(mac.Sum(nil))
}

// SignControlHTTPHeaders populates zero-secret-on-wire HMAC-SHA256 anti-replay headers on an HTTP/WS request.
func SignControlHTTPHeaders(secret, method, path string, headers http.Header) {
	if secret == "" || headers == nil {
		return
	}
	ts := time.Now().Unix()
	nonce := GenerateRandomToken(16)
	proof := ComputeControlHTTPProof(secret, method, path, ts, nonce)
	headers.Set(HeaderAuthTimestamp, strconv.FormatInt(ts, 10))
	headers.Set(HeaderAuthNonce, nonce)
	headers.Set(HeaderAuthProof, proof)
}

// VerifyControlHTTPHeaders validates anti-replay HMAC-SHA256 control-plane headers.
func VerifyControlHTTPHeaders(secret, method, path string, headers http.Header, replay *ReplayGuard, maxSkew time.Duration) error {
	if secret == "" || headers == nil {
		return ErrInvalidAuthMAC
	}
	tsRaw := strings.TrimSpace(headers.Get(HeaderAuthTimestamp))
	nonce := strings.TrimSpace(headers.Get(HeaderAuthNonce))
	proof := strings.TrimSpace(headers.Get(HeaderAuthProof))
	if tsRaw == "" || len(nonce) < 16 || proof == "" {
		return ErrInvalidAuthMAC
	}
	ts, err := strconv.ParseInt(tsRaw, 10, 64)
	if err != nil {
		return ErrClockSkew
	}
	if maxSkew <= 0 {
		maxSkew = DefaultMaxClockSkew
	}
	delta := time.Now().Unix() - ts
	if delta < 0 {
		delta = -delta
	}
	if time.Duration(delta)*time.Second > maxSkew {
		return ErrClockSkew
	}
	expected := ComputeControlHTTPProof(secret, method, path, ts, nonce)
	gotBytes, err := hex.DecodeString(strings.ToLower(proof))
	if err != nil {
		return ErrInvalidAuthMAC
	}
	expBytes, _ := hex.DecodeString(expected)
	if !hmac.Equal(gotBytes, expBytes) {
		return ErrInvalidAuthMAC
	}
	if replay != nil {
		if err := replay.CheckAndRecord("http:" + nonce); err != nil {
			return err
		}
	}
	return nil
}
