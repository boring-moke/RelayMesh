package appcatalog

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"strings"
	"time"
)

// Mandatory remote-control passcode auto-rotation policies.
// Permanent/never-expiring remote passcodes are intentionally forbidden.
const (
	PasscodePolicyAfterSession = "after_session"
	PasscodePolicy15m          = "15m"
	PasscodePolicy1h           = "1h"
	PasscodePolicy6h           = "6h"
	PasscodePolicy24h          = "24h"
)

const passcodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// NormalizePasscodePolicy enforces one of the mandatory rotation policies (defaults to 1h).
func NormalizePasscodePolicy(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case PasscodePolicyAfterSession:
		return PasscodePolicyAfterSession
	case PasscodePolicy15m:
		return PasscodePolicy15m
	case PasscodePolicy1h:
		return PasscodePolicy1h
	case PasscodePolicy6h:
		return PasscodePolicy6h
	case PasscodePolicy24h:
		return PasscodePolicy24h
	default:
		return PasscodePolicy1h
	}
}

// PasscodePolicyDuration returns the maximum lifetime of an ephemeral passcode before forced rotation.
func PasscodePolicyDuration(policy string) time.Duration {
	switch NormalizePasscodePolicy(policy) {
	case PasscodePolicy15m:
		return 15 * time.Minute
	case PasscodePolicy1h:
		return time.Hour
	case PasscodePolicy6h:
		return 6 * time.Hour
	case PasscodePolicy24h:
		return 24 * time.Hour
	case PasscodePolicyAfterSession:
		// Even in after_session mode, enforce a 6h upper bound for idle passcodes.
		return 6 * time.Hour
	default:
		return time.Hour
	}
}

// GenerateDeviceCode creates a permanent, manually-rotatable 9-digit exclusive Device Code (e.g. "482917365").
func GenerateDeviceCode() string {
	var b strings.Builder
	b.Grow(9)
	// First digit 1..9 so leading zeros never confuse users.
	first, err := rand.Int(rand.Reader, big.NewInt(9))
	if err != nil {
		return "518294736"
	}
	b.WriteByte(byte('1' + first.Int64()))
	for i := 1; i < 9; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			b.WriteByte('7')
			continue
		}
		b.WriteByte(byte('0' + n.Int64()))
	}
	return b.String()
}

// NormalizeDeviceCode strips spaces, dashes, and non-alphanumeric separators from a Device Code.
func NormalizeDeviceCode(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(raw)) {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FormatDeviceCode formats a 9-digit Device Code into "XXX XXX XXX" for readability.
func FormatDeviceCode(raw string) string {
	norm := NormalizeDeviceCode(raw)
	if len(norm) == 9 {
		return norm[0:3] + " " + norm[3:6] + " " + norm[6:9]
	}
	return norm
}

// GenerateRemotePasscode creates a cryptographically random unambiguous connection passcode (default 8 chars).
func GenerateRemotePasscode(length int) string {
	if length < 6 {
		length = 8
	}
	if length > 16 {
		length = 16
	}
	alphaLen := big.NewInt(int64(len(passcodeAlphabet)))
	var b strings.Builder
	b.Grow(length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, alphaLen)
		if err != nil {
			b.WriteByte(passcodeAlphabet[i%len(passcodeAlphabet)])
			continue
		}
		b.WriteByte(passcodeAlphabet[n.Int64()])
	}
	return b.String()
}

// NormalizeRemotePasscode normalizes user-entered passcodes (case-insensitive, separator-stripped).
func NormalizeRemotePasscode(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(raw)) {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ComputeRemoteAuthProof computes an end-to-end HMAC-SHA256 challenge-response proof so
// the Node's dynamic connection passcode NEVER travels in plaintext across the Relay.
func ComputeRemoteAuthProof(deviceCode, passcode, nonce string) string {
	key := NormalizeRemotePasscode(passcode)
	code := NormalizeDeviceCode(deviceCode)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte("RMSH-RC-AUTH-v1|"))
	mac.Write([]byte(code))
	mac.Write([]byte("|"))
	mac.Write([]byte(strings.TrimSpace(nonce)))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyRemoteAuthProof validates the end-to-end HMAC-SHA256 challenge-response proof in constant time.
func VerifyRemoteAuthProof(deviceCode, passcode, nonce, proof string) bool {
	if NormalizeRemotePasscode(passcode) == "" || NormalizeDeviceCode(deviceCode) == "" || len(strings.TrimSpace(nonce)) < 16 {
		return false
	}
	expected := ComputeRemoteAuthProof(deviceCode, passcode, nonce)
	gotBytes, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(proof)))
	if err != nil {
		return false
	}
	expBytes, _ := hex.DecodeString(expected)
	return hmac.Equal(gotBytes, expBytes)
}
