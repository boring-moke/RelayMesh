package appcatalog

import (
	"testing"
)

func TestDeviceCodeAndPasscodeSecurity(t *testing.T) {
	code := GenerateDeviceCode()
	if len(code) != 9 || code[0] == '0' {
		t.Fatalf("unexpected device code %q", code)
	}
	formatted := FormatDeviceCode(code)
	if len(formatted) != 11 || NormalizeDeviceCode(formatted) != code {
		t.Fatalf("format/normalize mismatch: %q -> %q", formatted, NormalizeDeviceCode(formatted))
	}

	// Mandatory refresh policy MUST reject empty/"never"/"none" and enforce 1h default!
	for _, forbidden := range []string{"", "never", "none", "permanent", "0"} {
		if got := NormalizePasscodePolicy(forbidden); got != PasscodePolicy1h {
			t.Fatalf("expected forbidden policy %q to coerce to %q, got %q", forbidden, PasscodePolicy1h, got)
		}
	}
	for _, valid := range []string{PasscodePolicyAfterSession, PasscodePolicy15m, PasscodePolicy1h, PasscodePolicy6h, PasscodePolicy24h} {
		if got := NormalizePasscodePolicy(valid); got != valid {
			t.Fatalf("expected policy %q, got %q", valid, got)
		}
		if PasscodePolicyDuration(valid) <= 0 {
			t.Fatalf("expected positive duration for %q", valid)
		}
	}

	pass := GenerateRemotePasscode(8)
	if len(pass) != 8 {
		t.Fatalf("expected 8-char passcode, got %q", pass)
	}
	nonce := "nonce_0123456789abcdef0123456789"
	proof := ComputeRemoteAuthProof(formatted, pass, nonce)
	if !VerifyRemoteAuthProof(code, pass, nonce, proof) {
		t.Fatal("expected valid HMAC proof to verify")
	}
	if VerifyRemoteAuthProof(code, "WRONG999", nonce, proof) {
		t.Fatal("expected wrong passcode proof to fail")
	}
	if VerifyRemoteAuthProof("999999999", pass, nonce, proof) {
		t.Fatal("expected wrong device code proof to fail")
	}
	if VerifyRemoteAuthProof(code, pass, "different_nonce_0123456789", proof) {
		t.Fatal("expected replayed proof with different nonce to fail")
	}
}
