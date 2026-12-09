# Security Policy

Security is a foundational design invariant of **RelayMesh**. Because RelayMesh orchestrates encrypted reverse tunnels, remote desktop/terminal sessions, and multi-exit proxies across distributed machines, every control and data path is engineered under a **zero-trust, defense-in-depth** threat model.

---

## 1. Supported Versions

| Version | Security Support Status |
| :--- | :--- |
| `2.0.x` | Supported (active security patches) |
| `< 2.0.0` | End of life — please upgrade to `2.0.x` |

---

## 2. Threat Model & Security Architecture

### 2.1 Single-Port TLS 1.3 Multiplexing & Certificate Pinning
- **Mandatory TLS 1.3**: Both the HTTPS/WSS Control Plane and the Yamux Reverse-Tunnel Data Plane are multiplexed on a single encrypted TCP port (`:33000` by default) with `MinVersion: tls.VersionTLS13` (`pkg/crypto/tls.go`, `internal/relay/portmux.go`). Plaintext HTTP control connections are disabled by default (`--allow-plain-http=false`).
- **Persistent Relay Identity**: When `--data-dir` is configured, `relaymesh-relay-server` generates and persists an ECDSA P-256 identity (`relay.crt` and `0600`-mode `relay.key`) that survives restarts and container recreations.
- **Strict SHA-256 Pinning**: Nodes and Master clients support `--pin-sha256 <HEX>` (`ClientTLSConfig`), verifying the exact leaf certificate SHA-256 fingerprint in constant time (`subtle.ConstantTimeCompare`) to defeat MITM attacks even without a public CA.

### 2.2 Zero-Plaintext Cluster Auth & Anti-Replay Protection
- **HMAC-SHA256 Handshakes (`pkg/crypto/auth.go`)**: Cluster authentication tokens are **never transmitted in plaintext** over tunnel handshakes (`RMSH-v2`) or HTTP/WebSocket control headers (`X-RelayMesh-Timestamp`, `X-RelayMesh-Nonce`, `X-RelayMesh-Proof`).
- **Anti-Replay Window**: Every proof binds role/method, identity/path, Unix timestamp (strict ±120s max clock skew), and a cryptographically random ≥16-byte single-use nonce verified against a bounded sliding-window `ReplayGuard` (5-minute TTL, capped at 16,384 entries against memory-exhaustion floods).
- **Per-IP Brute-Force Protection (`internal/relay/authguard.go`)**: `AuthGuard` tracks authentication failures per normalized client IP across both tunnel and control planes (default: 20 failures within 5 minutes triggers a 60-second cooldown block), with bounded map cardinality and active-ban-preserving eviction.

### 2.3 Zero-Trust Remote Control (Device Code + Mandatory Rotating Dynamic Passcode)
- **Default-Deny Authorization**: High-privilege remote capabilities (`builtin-remote-desktop` and `builtin-remote-shell`) are **disabled by default** on every `RelayMesh Node`. Remote control streams are rejected (`StatusErrAppDenied`) unless explicitly authorized by the local operator.
- **Dual-Factor Connection Credentials (`pkg/appcatalog/access_code.go`)**:
  - **9-Digit Exclusive Device Code** (`XXX XXX XXX`): Permanently identifies the node and can be manually rotated at any time from the Node UI (immediately invalidating the old code).
  - **8-Character Cryptographically Random Dynamic Passcode**: Generated in memory on the Node using `crypto/rand` over an unambiguous alphabet (`ABCDEFGHJKMNPQRSTUVWXYZ23456789`). Never uploaded to the Relay server and never persisted in plaintext on disk.
- **Mandatory Rotation Policies**: Static / never-expiring remote passcodes are **strictly forbidden** by design. Operators must choose one of:
  - `after_session` (one-time passcode rotated immediately on disconnect, with a 6-hour idle upper bound)
  - `15m` · `1h` (default) · `6h` · `24h`
- **End-to-End Challenge-Response (`internal/agent/remote_auth.go`)**: Master authenticates directly with the target Node inside the encrypted Yamux stream via `HMAC-SHA256("RMSH-RC-AUTH-v1|" + deviceCode + "|" + nonce)` keyed by the dynamic passcode, compared in constant time. Even a compromised or untrusted Relay server cannot observe the plaintext passcode.
- **Brute-Force Lockout**: 5 consecutive failed remote auth attempts automatically force-rotate the dynamic passcode and enforce a 60-second lockout cooldown.

### 2.4 Instant Encrypted `revoked` Teardown & Emergency Disconnect
- While any remote desktop or terminal session is active, the Node UI displays a prominent real-time alert banner showing active session counts.
- Disabling an authorization toggle or clicking **Emergency Disconnect** triggers `activeSessionRegistry.RevokeApp` (`internal/agent/remote_auth.go`), which immediately:
  1. Sends an encrypted `revoked` control frame over the active stream,
  2. Cancels the session context and forcefully closes all Yamux streams for that capability,
  3. Terminates spawned remote shell child processes, screen capture loops, clipboard monitors, and WASAPI/PulseAudio capture goroutines,
  4. Instructs the Master UI to immediately clear the screen canvas, stop audio playback, and enter a locked revoked state.

### 2.5 Anti-SSRF Egress Guard & DNS Rebinding Defense
- **Private CIDR Blocking (`pkg/netguard/filter.go`)**: Every proxied egress dial resolves target hostnames on the remote Node (`ResolveAndValidate`) and blocks loopback, RFC 1918, CGNAT, link-local, multicast, and reserved IPv4/IPv6 ranges by default (`0.0.0.0/8`, `10.0.0.0/8`, `100.64.0.0/10`, `127.0.0.0/8`, `169.254.0.0/16`, `172.16.0.0/12`, `192.0.0.0/24`, `192.168.0.0/16`, `198.18.0.0/15`, `224.0.0.0/4`, `240.0.0.0/4`, `::/128`, `::1/128`, `fc00::/7`, `fe80::/10`, `ff00::/8`), returning `StatusErrPrivateBlocked`.
- **Anti-DNS-Rebinding**: The Node dials the exact validated IP returned by `ResolveAndValidate` rather than re-resolving the hostname during `net.Dial`, eliminating TOCTOU DNS-rebinding bypasses.
- Operators who intentionally need remote LAN access must explicitly pass `--allow-private` on that specific Node.

### 2.6 Local Kill Switch & Zero DNS Leak
- **Fail-Closed Kill Switch**: Enabling the Global Kill Switch or Per-Node Kill Switch immediately terminates active proxy streams and rejects new requests with SOCKS5 `0x04` (Host Unreachable) / HTTP `503` — never falling back to direct local internet egress.
- **Zero Local DNS / WebRTC Leaks**: The Local Proxy Gateway requires remote hostname resolution (`SOCKS5h ATYP=0x03` / HTTP `CONNECT` hostname). Isolated browser launches enforce `--host-resolver-rules` (mapping non-loopback lookups away from local DNS), dedicated `--user-data-dir` profiles, and disabled non-proxied WebRTC UDP policies.
- **Loopback-Only Local Control API**: The Local REST API (`127.0.0.1:19800`) and proxy ports bind strictly to loopback (`127.0.0.1`) and require a randomly generated Bearer API key (`<DataDir>/api_key.txt`).

---

## 3. Production Deployment Hardening Checklist

1. **Always pin or validate TLS**: Use `--pin-sha256 <CERT_SHA256>` (self-signed Relay) or a valid CA certificate (`--cert` / `--key`). Never deploy `--insecure` in production.
2. **Use high-entropy cluster tokens**: Generate at least 256-bit random tokens (`openssl rand -hex 32`) for `RELAYMESH_TOKEN` and store them via environment secrets or `0600` config files, never in command-line shell history or git repositories.
3. **Restrict Relay exposure**: Expose only the single TLS 1.3 port (`:33000/tcp`) on the Relay firewall; leave `--allow-plain-http=false`.
4. **Enforce strict remote passcode policies**: Use `after_session` (one-time) or `15m` rotation on sensitive workstations, and leave remote desktop / remote shell toggles OFF when unattended.
5. **Keep Anti-SSRF enabled**: Do not pass `--allow-private` unless the Node is explicitly dedicated to trusted internal LAN administration.
6. **Verify release checksums**: Always verify downloaded release archives against the published `SHA256SUMS.txt` before deployment.

---

## 4. Reporting a Vulnerability (Responsible Disclosure)

**Please do NOT report security vulnerabilities in public GitHub Issues, Discussions, or Pull Requests.**

### How to Report
1. **Preferred — GitHub Private Vulnerability Reporting**: Open a confidential security advisory via the repository's **Security → Advisories → Report a vulnerability** workflow on GitHub.
2. If private advisories are unavailable in your mirror/fork, contact the project maintainers directly via the security contact listed in the repository metadata.

### What to Include
- Affected component and version (e.g., `relaymesh-relay-server v2.0.0`, `relaymesh-node-service v2.0.0`, Master Desktop, Mobile)
- Clear description of the vulnerability and security impact
- Step-by-step reproduction instructions or minimal proof-of-concept (tested locally against loopback / private test infrastructure only)
- Suggested remediation or patch, if available

### Response Timeline & Disclosure Process
- **Initial acknowledgment**: Within **48 hours** of receipt
- **Triage & severity assessment**: Within **5 business days**
- **Fix & coordinated disclosure**: Target remediation within **30 days** for Critical/High findings (up to 90 days for complex protocol changes), coordinated with the reporter prior to public advisory publication and CVE assignment (where applicable).

### Out of Scope
- Attacks requiring `--insecure` mode or `--allow-private` explicitly enabled by the operator
- Compromised local host OS / root access on the Node or Master machine itself
- Social engineering or physical access to an unlocked Node UI displaying its live dynamic passcode
- Automated vulnerability scanner noise without a demonstrable security impact
