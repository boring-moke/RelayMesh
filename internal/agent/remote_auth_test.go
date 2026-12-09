package agent

import (
	"testing"

	"github.com/relaymesh/relaymesh/pkg/appcatalog"
)

func TestRemoteCredentialBruteForceLockoutAndRotation(t *testing.T) {
	mgr := newRemoteCredentialManager("482917365", appcatalog.PasscodePolicy15m, "")
	initSnap, _ := mgr.Snapshot()
	if initSnap.DeviceCode != "482917365" || len(initSnap.Passcode) < 8 {
		t.Fatalf("unexpected initial credentials: %+v", initSnap)
	}

	nonce := "challenge_nonce_1234567890abcdef"
	validProof := appcatalog.ComputeRemoteAuthProof(initSnap.DeviceCode, initSnap.Passcode, nonce)
	if ok, _, msg := mgr.VerifyProof(initSnap.DeviceCode, nonce, validProof); !ok {
		t.Fatalf("expected valid proof to succeed, got err=%q", msg)
	}

	// 5 consecutive wrong attempts MUST rotate the passcode AND trigger 60s lockout!
	var rotated bool
	for i := 0; i < remoteAuthMaxFailures; i++ {
		ok, rot, _ := mgr.VerifyProof(initSnap.DeviceCode, nonce, "0000")
		if ok {
			t.Fatalf("attempt %d should fail", i+1)
		}
		if rot {
			rotated = true
		}
	}
	if !rotated {
		t.Fatal("expected brute-force protection to force passcode rotation after 5 failures")
	}
	afterSnap, _ := mgr.Snapshot()
	if afterSnap.Passcode == initSnap.Passcode {
		t.Fatal("expected passcode to differ after brute-force rotation")
	}

	// Even with the NEW valid proof, caller MUST be rejected during the 60s lockout window.
	newValidProof := appcatalog.ComputeRemoteAuthProof(afterSnap.DeviceCode, afterSnap.Passcode, nonce)
	if ok, _, _ := mgr.VerifyProof(afterSnap.DeviceCode, nonce, newValidProof); ok {
		t.Fatal("expected lockout window to reject attempts immediately after brute-force trigger")
	}
}
