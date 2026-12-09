package protocol

const (
	// ProtocolVersion identifies the wire and control protocol version.
	ProtocolVersion = "2.0.0"

	// WireVersion is the compact binary stream header version.
	WireVersion uint8 = 2

	// MagicString prefixes tunnel handshakes.
	MagicString = "RMSH"

	// Roles used during tunnel authentication.
	RoleAgent  = "agent"
	RoleClient = "client"

	// Stream kinds multiplexed inside a Yamux session.
	StreamKindTCP         uint8 = 1
	StreamKindUDP         uint8 = 2
	StreamKindPing        uint8 = 3
	StreamKindMetaUpdate  uint8 = 4 // Agent -> Relay in-band exit IP / app-consent metadata refresh
	StreamKindCatalogSync uint8 = 5 // Relay -> Agent in-band Master application service catalog push
	StreamKindAppTunnel   uint8 = 6 // Client -> Relay -> Agent authenticated application service tunnel (RDP/SSH/Plugin)

	// Address types matching RFC 1928 (SOCKS5).
	AddrTypeIPv4   uint8 = 1
	AddrTypeDomain uint8 = 3
	AddrTypeIPv6   uint8 = 4

	// Stream open response status codes.
	StatusOK                uint8 = 0
	StatusErrGeneral        uint8 = 1
	StatusErrNodeOffline    uint8 = 2
	StatusErrPrivateBlocked uint8 = 3
	StatusErrDialFailed     uint8 = 4
	StatusErrAuthFailed     uint8 = 5
	StatusErrRateLimited    uint8 = 6
	StatusErrBadRequest     uint8 = 7
	StatusErrAppDenied      uint8 = 8

	// MaxHandshakeBytes limits frame size to prevent OOM abuse (supports rich App Catalog sync).
	MaxHandshakeBytes = 256 * 1024
)

// StatusText returns a human-readable message for a wire status code.
func StatusText(code uint8) string {
	switch code {
	case StatusOK:
		return "ok"
	case StatusErrNodeOffline:
		return "remote node offline"
	case StatusErrPrivateBlocked:
		return "target private address blocked by exit guard"
	case StatusErrDialFailed:
		return "remote egress dial failed"
	case StatusErrAuthFailed:
		return "authentication failed"
	case StatusErrRateLimited:
		return "channel rate limited"
	case StatusErrBadRequest:
		return "invalid stream request"
	case StatusErrAppDenied:
		return "application connection denied by exit node policy"
	default:
		return "general tunnel error"
	}
}
