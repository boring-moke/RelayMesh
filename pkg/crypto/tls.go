package crypto

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// NormalizeFingerprint strips whitespace/colons/prefix and lowercases a SHA-256 hex fingerprint.
func NormalizeFingerprint(fp string) string {
	s := strings.TrimSpace(fp)
	s = strings.TrimPrefix(strings.ToLower(s), "sha256:")
	s = strings.ReplaceAll(s, ":", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

// ServerTLSConfig loads an explicit cert/key pair or creates an ephemeral ECDSA P-256 cert.
func ServerTLSConfig(certFile, keyFile string) (*tls.Config, string, error) {
	return LoadOrCreateServerTLS(certFile, keyFile, "", "relaymesh-relay")
}

// LoadOrCreateServerTLS provides a stable TLS 1.3 server identity:
//  1. Explicit certFile/keyFile when provided.
//  2. Persisted <dataDir>/relay.crt & <dataDir>/relay.key when dataDir is set (survives container restarts!).
//  3. Ephemeral in-memory ECDSA P-256 certificate when dataDir is empty.
func LoadOrCreateServerTLS(certFile, keyFile, dataDir, commonName string) (*tls.Config, string, error) {
	if strings.TrimSpace(commonName) == "" {
		commonName = "relaymesh-relay"
	}

	var (
		cert tls.Certificate
		err  error
	)

	switch {
	case certFile != "" && keyFile != "":
		cert, err = tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, "", fmt.Errorf("load tls keypair: %w", err)
		}
	case strings.TrimSpace(dataDir) != "":
		cert, err = loadOrPersistSelfSignedCert(dataDir, commonName)
		if err != nil {
			return nil, "", err
		}
	default:
		cert, err = GenerateSelfSignedCert(commonName)
		if err != nil {
			return nil, "", err
		}
	}

	fp := CertFingerprintSHA256(cert)
	cfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
		NextProtos:   []string{"http/1.1"},
	}
	return cfg, fp, nil
}

func loadOrPersistSelfSignedCert(dataDir, commonName string) (tls.Certificate, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return tls.Certificate{}, fmt.Errorf("create tls data dir: %w", err)
	}
	crtPath := filepath.Join(dataDir, "relay.crt")
	keyPath := filepath.Join(dataDir, "relay.key")

	if _, err1 := os.Stat(crtPath); err1 == nil {
		if _, err2 := os.Stat(keyPath); err2 == nil {
			cert, err := tls.LoadX509KeyPair(crtPath, keyPath)
			if err == nil {
				// Regenerate if expired or expiring within 7 days.
				if leaf, pErr := x509.ParseCertificate(cert.Certificate[0]); pErr == nil && time.Until(leaf.NotAfter) > 7*24*time.Hour {
					return cert, nil
				}
			}
		}
	}

	cert, certPEM, keyPEM, err := generateSelfSignedPEM(commonName)
	if err != nil {
		return tls.Certificate{}, err
	}

	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return tls.Certificate{}, fmt.Errorf("persist relay private key: %w", err)
	}
	if err := os.WriteFile(crtPath, certPEM, 0o644); err != nil {
		return tls.Certificate{}, fmt.Errorf("persist relay certificate: %w", err)
	}
	return cert, nil
}

// ClientTLSConfig builds a hardened TLS 1.3 client config supporting:
//   - Exact SHA-256 certificate fingerprint pinning (recommended for self-signed relays)
//   - Standard OS CA verification when neither pinnedSHA256 nor insecureSkipVerify is set
//   - Explicit insecure opt-in only when insecureSkipVerify == true
func ClientTLSConfig(serverName string, insecureSkipVerify bool, pinnedSHA256 string) *tls.Config {
	pin := NormalizeFingerprint(pinnedSHA256)
	cfg := &tls.Config{
		ServerName:         serverName,
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: insecureSkipVerify || pin != "",
	}
	if pin != "" {
		cfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return errors.New("no peer certificate presented")
			}
			sum := sha256.Sum256(rawCerts[0])
			got := hex.EncodeToString(sum[:])
			if subtle.ConstantTimeCompare([]byte(got), []byte(pin)) != 1 {
				return fmt.Errorf("tls certificate fingerprint mismatch (got %s)", got[:16]+"...")
			}
			return nil
		}
	}
	return cfg
}

// GenerateSelfSignedCert creates an in-memory ECDSA P-256 TLS certificate valid for 5 years.
func GenerateSelfSignedCert(commonName string) (tls.Certificate, error) {
	cert, _, _, err := generateSelfSignedPEM(commonName)
	return cert, err
}

func generateSelfSignedPEM(commonName string) (tls.Certificate, []byte, []byte, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, nil, err
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return tls.Certificate{}, nil, nil, err
	}
	now := time.Now()
	dnsNames := []string{"localhost"}
	if commonName != "" && commonName != "localhost" && net.ParseIP(commonName) == nil {
		dnsNames = append(dnsNames, commonName)
	}
	ips := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	if parsedIP := net.ParseIP(commonName); parsedIP != nil {
		ips = append(ips, parsedIP)
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   commonName,
			Organization: []string{"RelayMesh"},
		},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(5 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses:           ips,
		DNSNames:              dnsNames,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, nil, nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return tls.Certificate{}, nil, nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	cert := tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}
	return cert, certPEM, keyPEM, nil
}

// CertFingerprintSHA256 returns the lowercase hex SHA-256 fingerprint of a TLS certificate.
func CertFingerprintSHA256(cert tls.Certificate) string {
	if len(cert.Certificate) == 0 {
		return ""
	}
	sum := sha256.Sum256(cert.Certificate[0])
	return hex.EncodeToString(sum[:])
}

// ConstantTimeTokenMatch safely compares two auth tokens.
func ConstantTimeTokenMatch(a, b string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// GenerateRandomToken returns a cryptographically random hex token of nBytes*2 characters.
func GenerateRandomToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
