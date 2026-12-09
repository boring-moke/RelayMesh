package crypto

import (
	"testing"
	"time"
)

func TestHandshakeHMACAndReplayGuard(t *testing.T) {
	secret := "super-strong-cluster-secret"
	nonce := GenerateRandomToken(16)
	ts := time.Now().Unix()

	proof := ComputeHandshakeProof(secret, "agent", "node-001", ts, nonce)
	if err := VerifyHandshakeProof(secret, "agent", "node-001", ts, nonce, proof, DefaultMaxClockSkew); err != nil {
		t.Fatalf("valid proof rejected: %v", err)
	}
	if err := VerifyHandshakeProof("wrong-secret", "agent", "node-001", ts, nonce, proof, DefaultMaxClockSkew); err == nil {
		t.Fatal("wrong secret must fail")
	}
	if err := VerifyHandshakeProof(secret, "agent", "node-002", ts, nonce, proof, DefaultMaxClockSkew); err == nil {
		t.Fatal("mismatched identity must fail")
	}
	if err := VerifyHandshakeProof(secret, "agent", "node-001", ts-300, nonce, proof, 60*time.Second); err != ErrClockSkew {
		t.Fatalf("expected ErrClockSkew, got %v", err)
	}

	rg := NewReplayGuard(5 * time.Minute)
	if err := rg.CheckAndRecord(nonce); err != nil {
		t.Fatalf("first nonce should pass: %v", err)
	}
	if err := rg.CheckAndRecord(nonce); err != ErrReplayedNonce {
		t.Fatalf("second identical nonce must fail with ErrReplayedNonce, got %v", err)
	}
}

func TestPersistentServerTLS(t *testing.T) {
	dir := t.TempDir()
	_, fp1, err := LoadOrCreateServerTLS("", "", dir, "relay.example.com")
	if err != nil {
		t.Fatalf("first LoadOrCreateServerTLS: %v", err)
	}
	_, fp2, err := LoadOrCreateServerTLS("", "", dir, "relay.example.com")
	if err != nil {
		t.Fatalf("second LoadOrCreateServerTLS: %v", err)
	}
	if fp1 == "" || fp1 != fp2 {
		t.Fatalf("expected persistent cert fingerprint across restarts: fp1=%s fp2=%s", fp1, fp2)
	}
	if NormalizeFingerprint("SHA256:"+fp1[:4]+":"+fp1[4:]) != fp1 {
		t.Fatal("NormalizeFingerprint failed")
	}
}
