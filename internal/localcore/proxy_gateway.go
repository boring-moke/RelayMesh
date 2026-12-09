package localcore

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	rmcrypto "github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/netguard"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

const (
	defaultUnifiedPort        = 1080
	defaultDedicatedPortStart = 20001
	defaultDedicatedPortEnd   = 29999
	handshakeReadTimeout      = 15 * time.Second
	streamDialTimeout         = 15 * time.Second
)

// StreamOpener abstracts Relay data-plane stream opening so ProxyGateway can be
// backed by TunnelClient in production or mocked in unit tests.
type StreamOpener interface {
	OpenStream(ctx context.Context, nodeID string, addrType uint8, host string, port uint16, kind uint8) (net.Conn, *protocol.StreamOpenResp, error)
}

// ProxyGatewayConfig configures the dual-mode local proxy gateway.
type ProxyGatewayConfig struct {
	// UnifiedPort is the preferred loopback port for the auth-routing listener.
	// 0 defaults to 1080 (with automatic fallback if busy). A negative value binds :0.
	UnifiedPort int

	// DedicatedPortStart and DedicatedPortEnd define the per-node port pool (default 20001-29999).
	DedicatedPortStart int
	DedicatedPortEnd   int

	// AuthToken, when non-empty, is required as the password on the unified auth-routing port.
	AuthToken string

	// ListenFunc optionally overrides net.Listen for creating proxy listeners (defaults to net.Listen).
	ListenFunc func(network, address string) (net.Listener, error)

	// OnStreamLog is called whenever a stream log entry is created or updated.
	OnStreamLog func(entry protocol.StreamLogEntry)
}

type nodeListener struct {
	nodeID string
	port   int
	ln     net.Listener
}

type activeStreamPair struct {
	nodeID string
	client net.Conn
	remote net.Conn
}

type nodeLimiterEntry struct {
	kbps int64
	tx   *netguard.TokenBucket
	rx   *netguard.TokenBucket
}

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (b *bufferedConn) Read(p []byte) (int, error) {
	return b.r.Read(p)
}

func (b *bufferedConn) CloseWrite() error {
	if cw, ok := b.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return nil
}

func (b *bufferedConn) CloseRead() error {
	if cr, ok := b.Conn.(interface{ CloseRead() error }); ok {
		return cr.CloseRead()
	}
	return nil
}

var copyBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 32*1024)
		return &buf
	},
}

// ProxyGateway provides both a Unified Auth-Routing Proxy (SOCKS5h RFC 1928/1929 +
// HTTP/CONNECT Basic Auth on one port) and Dedicated Per-Node Listeners (no-auth
// SOCKS5h + HTTP/CONNECT bound strictly to a single remote exit node).
type ProxyGateway struct {
	store  *ChannelStore
	opener StreamOpener
	cfg    ProxyGatewayConfig

	globalKillSwitch atomic.Bool
	streamSeq        atomic.Uint64

	authMu    sync.RWMutex
	authToken string

	mu            sync.Mutex
	started       bool
	stopCtx       context.Context
	stopCancel    context.CancelFunc
	unifiedLn     net.Listener
	unifiedPort   int
	dedicated     map[string]*nodeListener
	usedPorts     map[int]string
	nextScanPort  int

	activeMu      sync.Mutex
	stopping      bool
	activeStreams map[string]map[uint64]*activeStreamPair

	limiterMu sync.Mutex
	limiters  map[string]*nodeLimiterEntry

	wg sync.WaitGroup
}

// NewProxyGateway creates a new dual-mode local ProxyGateway.
func NewProxyGateway(store *ChannelStore, opener StreamOpener, cfg ProxyGatewayConfig) *ProxyGateway {
	if cfg.DedicatedPortStart <= 0 {
		cfg.DedicatedPortStart = defaultDedicatedPortStart
	}
	if cfg.DedicatedPortEnd <= 0 || cfg.DedicatedPortEnd < cfg.DedicatedPortStart {
		cfg.DedicatedPortEnd = defaultDedicatedPortEnd
	}
	return &ProxyGateway{
		store:         store,
		opener:        opener,
		cfg:           cfg,
		authToken:     cfg.AuthToken,
		dedicated:     make(map[string]*nodeListener),
		usedPorts:     make(map[int]string),
		nextScanPort:  cfg.DedicatedPortStart,
		activeStreams: make(map[string]map[uint64]*activeStreamPair),
		limiters:      make(map[string]*nodeLimiterEntry),
	}
}

func (g *ProxyGateway) listen(addr string) (net.Listener, error) {
	if g.cfg.ListenFunc != nil {
		return g.cfg.ListenFunc("tcp", addr)
	}
	return net.Listen("tcp", addr)
}

// Start binds the unified auth-routing listener on 127.0.0.1 and begins serving connections.
func (g *ProxyGateway) Start(parentCtx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.started {
		return nil
	}
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)

	ln, boundPort, err := listenUnifiedLoopback(g.cfg.UnifiedPort, g.listen)
	if err != nil {
		cancel()
		return fmt.Errorf("bind unified proxy listener: %w", err)
	}

	g.activeMu.Lock()
	g.stopping = false
	g.activeMu.Unlock()

	g.stopCtx = ctx
	g.stopCancel = cancel
	g.unifiedLn = ln
	g.unifiedPort = boundPort
	g.started = true

	g.wg.Add(1)
	go g.acceptLoop(ln, "")
	return nil
}

// Stop closes the unified listener, all dedicated per-node listeners, and all active streams.
func (g *ProxyGateway) Stop() error {
	g.mu.Lock()
	if !g.started {
		g.mu.Unlock()
		return nil
	}
	g.started = false
	cancel := g.stopCancel
	unifiedLn := g.unifiedLn
	g.unifiedLn = nil

	dedList := make([]net.Listener, 0, len(g.dedicated))
	for _, nl := range g.dedicated {
		dedList = append(dedList, nl.ln)
	}
	g.dedicated = make(map[string]*nodeListener)
	g.usedPorts = make(map[int]string)
	g.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if unifiedLn != nil {
		_ = unifiedLn.Close()
	}
	for _, ln := range dedList {
		_ = ln.Close()
	}
	g.activeMu.Lock()
	g.stopping = true
	g.activeMu.Unlock()
	g.KillAllStreams()
	g.wg.Wait()
	return nil
}

// UnifiedPort returns the actual loopback port bound by the unified auth-routing listener.
func (g *ProxyGateway) UnifiedPort() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.unifiedPort
}

// SetAuthToken updates the required password on the unified auth-routing port.
func (g *ProxyGateway) SetAuthToken(token string) {
	g.authMu.Lock()
	g.authToken = token
	g.authMu.Unlock()
}

// AuthToken returns the currently configured unified proxy password.
func (g *ProxyGateway) AuthToken() string {
	g.authMu.RLock()
	defer g.authMu.RUnlock()
	return g.authToken
}

func (g *ProxyGateway) checkUnifiedAuth(password string) bool {
	g.authMu.RLock()
	expected := g.authToken
	g.authMu.RUnlock()
	if expected == "" {
		return true
	}
	return rmcrypto.ConstantTimeTokenMatch(password, expected)
}

// SetGlobalKillSwitch toggles the global kill switch. Enabling it immediately severs all active streams.
func (g *ProxyGateway) SetGlobalKillSwitch(enabled bool) {
	g.globalKillSwitch.Store(enabled)
	if enabled {
		g.KillAllStreams()
	}
}

// GlobalKillSwitch returns whether the global kill switch is currently engaged.
func (g *ProxyGateway) GlobalKillSwitch() bool {
	return g.globalKillSwitch.Load()
}

// AllocateNodePort starts a dedicated no-auth SOCKS5h + HTTP/CONNECT listener on
// 127.0.0.1:<port> bound strictly to nodeID. If preferredPort == 0, a free port
// is allocated from [DedicatedPortStart, DedicatedPortEnd].
func (g *ProxyGateway) AllocateNodePort(nodeID string, preferredPort int) (int, error) {
	if nodeID == "" {
		return 0, errors.New("nodeID is required")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if !g.started {
		return 0, errors.New("proxy gateway is not started")
	}

	if existing, ok := g.dedicated[nodeID]; ok {
		if preferredPort == 0 || preferredPort == existing.port {
			return existing.port, nil
		}
		// Rebind to a new preferred port: verify availability before tearing down existing.
		if preferredPort == g.unifiedPort {
			return 0, fmt.Errorf("port %d is in use by unified proxy", preferredPort)
		}
		if owner, used := g.usedPorts[preferredPort]; used && owner != nodeID {
			return 0, fmt.Errorf("port %d is already assigned to node %s", preferredPort, owner)
		}
		ln, err := g.listen(fmt.Sprintf("127.0.0.1:%d", preferredPort))
		if err != nil {
			return 0, fmt.Errorf("bind dedicated port %d: %w", preferredPort, err)
		}
		// Close old listener and swap.
		_ = existing.ln.Close()
		delete(g.usedPorts, existing.port)

		nl := &nodeListener{nodeID: nodeID, port: preferredPort, ln: ln}
		g.dedicated[nodeID] = nl
		g.usedPorts[preferredPort] = nodeID
		g.wg.Add(1)
		go g.acceptLoop(ln, nodeID)
		return preferredPort, nil
	}

	var (
		ln   net.Listener
		port int
		err  error
	)

	if preferredPort > 0 {
		if preferredPort == g.unifiedPort {
			return 0, fmt.Errorf("port %d is in use by unified proxy", preferredPort)
		}
		if owner, used := g.usedPorts[preferredPort]; used {
			return 0, fmt.Errorf("port %d is already assigned to node %s", preferredPort, owner)
		}
		ln, err = g.listen(fmt.Sprintf("127.0.0.1:%d", preferredPort))
		if err != nil {
			return 0, fmt.Errorf("bind dedicated port %d: %w", preferredPort, err)
		}
		port = preferredPort
	} else {
		ln, port, err = g.allocateFromPoolLocked()
		if err != nil {
			return 0, err
		}
	}

	nl := &nodeListener{nodeID: nodeID, port: port, ln: ln}
	g.dedicated[nodeID] = nl
	g.usedPorts[port] = nodeID

	g.wg.Add(1)
	go g.acceptLoop(ln, nodeID)
	return port, nil
}

func (g *ProxyGateway) allocateFromPoolLocked() (net.Listener, int, error) {
	span := g.cfg.DedicatedPortEnd - g.cfg.DedicatedPortStart + 1
	if span <= 0 {
		return nil, 0, errors.New("invalid dedicated port range")
	}
	candidate := g.nextScanPort
	if candidate < g.cfg.DedicatedPortStart || candidate > g.cfg.DedicatedPortEnd {
		candidate = g.cfg.DedicatedPortStart
	}

	for i := 0; i < span; i++ {
		p := candidate
		candidate++
		if candidate > g.cfg.DedicatedPortEnd {
			candidate = g.cfg.DedicatedPortStart
		}
		if p == g.unifiedPort {
			continue
		}
		if _, used := g.usedPorts[p]; used {
			continue
		}
		ln, err := g.listen(fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			g.nextScanPort = candidate
			return ln, p, nil
		}
	}
	return nil, 0, fmt.Errorf("no free dedicated ports in range %d-%d", g.cfg.DedicatedPortStart, g.cfg.DedicatedPortEnd)
}

// ReleaseNodePort stops and removes a node's dedicated listener if allocated.
func (g *ProxyGateway) ReleaseNodePort(nodeID string) error {
	g.mu.Lock()
	nl, ok := g.dedicated[nodeID]
	if ok {
		delete(g.dedicated, nodeID)
		delete(g.usedPorts, nl.port)
	}
	g.mu.Unlock()

	if ok && nl.ln != nil {
		_ = nl.ln.Close()
	}
	return nil
}

// GetNodePort returns the currently bound dedicated port for nodeID, or 0 if unbound.
func (g *ProxyGateway) GetNodePort(nodeID string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	if nl, ok := g.dedicated[nodeID]; ok {
		return nl.port
	}
	return 0
}

// UpdateNodeRateLimit refreshes or clears a node's cached token bucket rate limiter.
func (g *ProxyGateway) UpdateNodeRateLimit(nodeID string, kbps int64) {
	g.limiterMu.Lock()
	defer g.limiterMu.Unlock()
	if kbps <= 0 {
		delete(g.limiters, nodeID)
		return
	}
	g.limiters[nodeID] = &nodeLimiterEntry{
		kbps: kbps,
		tx:   netguard.NewTokenBucket(kbps),
		rx:   netguard.NewTokenBucket(kbps),
	}
}

func (g *ProxyGateway) getNodeLimiters(nodeID string, kbps int64) (txLim, rxLim *netguard.TokenBucket) {
	if kbps <= 0 {
		return nil, nil
	}
	g.limiterMu.Lock()
	defer g.limiterMu.Unlock()
	entry, ok := g.limiters[nodeID]
	if !ok || entry.kbps != kbps {
		entry = &nodeLimiterEntry{
			kbps: kbps,
			tx:   netguard.NewTokenBucket(kbps),
			rx:   netguard.NewTokenBucket(kbps),
		}
		g.limiters[nodeID] = entry
	}
	return entry.tx, entry.rx
}

func (g *ProxyGateway) registerActiveStream(streamID uint64, nodeID string, client, remote net.Conn) bool {
	g.activeMu.Lock()
	defer g.activeMu.Unlock()
	if g.stopping || g.globalKillSwitch.Load() {
		return false
	}
	m := g.activeStreams[nodeID]
	if m == nil {
		m = make(map[uint64]*activeStreamPair)
		g.activeStreams[nodeID] = m
	}
	m[streamID] = &activeStreamPair{
		nodeID: nodeID,
		client: client,
		remote: remote,
	}
	return true
}

func (g *ProxyGateway) unregisterActiveStream(streamID uint64, nodeID string) {
	g.activeMu.Lock()
	defer g.activeMu.Unlock()
	if m := g.activeStreams[nodeID]; m != nil {
		delete(m, streamID)
		if len(m) == 0 {
			delete(g.activeStreams, nodeID)
		}
	}
}

// KillNodeStreams immediately terminates all active proxied streams on nodeID.
func (g *ProxyGateway) KillNodeStreams(nodeID string) int {
	g.activeMu.Lock()
	m := g.activeStreams[nodeID]
	pairs := make([]*activeStreamPair, 0, len(m))
	for _, p := range m {
		pairs = append(pairs, p)
	}
	delete(g.activeStreams, nodeID)
	g.activeMu.Unlock()

	for _, p := range pairs {
		_ = p.client.Close()
		_ = p.remote.Close()
	}
	return len(pairs)
}

// KillAllStreams immediately terminates every active proxied connection across all nodes.
func (g *ProxyGateway) KillAllStreams() int {
	g.activeMu.Lock()
	var pairs []*activeStreamPair
	for _, m := range g.activeStreams {
		for _, p := range m {
			pairs = append(pairs, p)
		}
	}
	g.activeStreams = make(map[string]map[uint64]*activeStreamPair)
	g.activeMu.Unlock()

	for _, p := range pairs {
		_ = p.client.Close()
		_ = p.remote.Close()
	}
	return len(pairs)
}

func (g *ProxyGateway) acceptLoop(ln net.Listener, fixedNodeID string) {
	defer g.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		g.wg.Add(1)
		go func(c net.Conn) {
			defer g.wg.Done()
			g.handleConn(c, fixedNodeID)
		}(conn)
	}
}

// ServeConn handles a single incoming proxy client connection directly.
// When fixedNodeID is empty, unified auth-routing (SOCKS5h RFC 1929 / HTTP Basic) is used;
// otherwise connections are bound strictly to fixedNodeID with no authentication required.
func (g *ProxyGateway) ServeConn(conn net.Conn, fixedNodeID string) {
	g.handleConn(conn, fixedNodeID)
}

func (g *ProxyGateway) handleConn(conn net.Conn, fixedNodeID string) {
	defer conn.Close()

	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true)
	}
	_ = conn.SetDeadline(time.Now().Add(handshakeReadTimeout))

	br := bufio.NewReaderSize(conn, 8192)
	first, err := br.Peek(1)
	if err != nil {
		return
	}

	switch {
	case first[0] == 0x05:
		g.handleSOCKS5(conn, br, fixedNodeID)
	case first[0] >= 'A' && first[0] <= 'Z':
		g.handleHTTP(conn, br, fixedNodeID)
	default:
		// Unknown protocol prefix; close silently.
	}
}

// --- SOCKS5h (RFC 1928 + RFC 1929) ---

func (g *ProxyGateway) handleSOCKS5(conn net.Conn, br *bufio.Reader, fixedNodeID string) {
	var hdr [2]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil || hdr[0] != 0x05 {
		return
	}
	nMethods := int(hdr[1])
	if nMethods == 0 {
		return
	}
	methods := make([]byte, nMethods)
	if _, err := io.ReadFull(br, methods); err != nil {
		return
	}

	hasNoAuth := false
	hasUserPass := false
	for _, m := range methods {
		switch m {
		case 0x00:
			hasNoAuth = true
		case 0x02:
			hasUserPass = true
		}
	}

	var targetNodeID string
	if fixedNodeID != "" {
		// Dedicated per-node listener: no-auth preferred; accept RFC 1929 if client insists.
		switch {
		case hasNoAuth:
			if _, err := conn.Write([]byte{0x05, 0x00}); err != nil {
				return
			}
			targetNodeID = fixedNodeID
		case hasUserPass:
			if _, err := conn.Write([]byte{0x05, 0x02}); err != nil {
				return
			}
			if _, _, err := readSOCKS5UserPass(br); err != nil {
				_, _ = conn.Write([]byte{0x01, 0x01})
				return
			}
			if _, err := conn.Write([]byte{0x01, 0x00}); err != nil {
				return
			}
			targetNodeID = fixedNodeID
		default:
			_, _ = conn.Write([]byte{0x05, 0xFF})
			return
		}
	} else {
		// Unified auth-routing listener: require RFC 1929 username=targetNodeID and constant-time password verification.
		if !hasUserPass {
			_, _ = conn.Write([]byte{0x05, 0xFF})
			return
		}
		if _, err := conn.Write([]byte{0x05, 0x02}); err != nil {
			return
		}
		user, pass, err := readSOCKS5UserPass(br)
		user = strings.TrimSpace(user)
		if err != nil || user == "" || !g.checkUnifiedAuth(pass) {
			_, _ = conn.Write([]byte{0x01, 0x01})
			return
		}
		if _, err := conn.Write([]byte{0x01, 0x00}); err != nil {
			return
		}
		targetNodeID = user
	}

	// Read SOCKS5 request header: VER, CMD, RSV, ATYP.
	var reqHdr [4]byte
	if _, err := io.ReadFull(br, reqHdr[:]); err != nil || reqHdr[0] != 0x05 {
		return
	}
	cmd := reqHdr[1]
	atyp := reqHdr[3]
	if cmd != 0x01 {
		writeSOCKS5Reply(conn, 0x07, "")
		return
	}

	var (
		addrType uint8
		host     string
	)
	switch atyp {
	case protocol.AddrTypeIPv4:
		var ip [4]byte
		if _, err := io.ReadFull(br, ip[:]); err != nil {
			return
		}
		addrType = protocol.AddrTypeIPv4
		host = net.IP(ip[:]).String()
	case protocol.AddrTypeDomain:
		dLen, err := br.ReadByte()
		if err != nil || dLen == 0 {
			writeSOCKS5Reply(conn, 0x01, "")
			return
		}
		dom := make([]byte, dLen)
		if _, err := io.ReadFull(br, dom); err != nil {
			return
		}
		// Zero DNS leak: pass raw domain string directly through tunnel!
		addrType = protocol.AddrTypeDomain
		host = string(dom)
	case protocol.AddrTypeIPv6:
		var ip [16]byte
		if _, err := io.ReadFull(br, ip[:]); err != nil {
			return
		}
		addrType = protocol.AddrTypeIPv6
		host = net.IP(ip[:]).String()
	default:
		writeSOCKS5Reply(conn, 0x08, "")
		return
	}

	var portBuf [2]byte
	if _, err := io.ReadFull(br, portBuf[:]); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(portBuf[:])

	streamID := g.streamSeq.Add(1)
	startedAt := time.Now()

	node, blockReason := g.checkKillSwitchAndNode(targetNodeID)
	if blockReason != "" {
		g.emitBlockedLog(streamID, targetNodeID, host, port, "SOCKS5h", startedAt, blockReason)
		writeSOCKS5Reply(conn, 0x04, "")
		return
	}

	dialCtx, cancel := context.WithTimeout(g.baseContext(), streamDialTimeout)
	remoteConn, resp, err := g.openTargetStream(dialCtx, node, addrType, host, port)
	cancel()
	dialMs := time.Since(startedAt).Milliseconds()
	if err != nil {
		status := "error"
		repCode := byte(0x01)
		var openErr *StreamOpenError
		if errors.As(err, &openErr) {
			switch openErr.Status {
			case protocol.StatusErrNodeOffline:
				repCode = 0x04
				status = "blocked"
			case protocol.StatusErrPrivateBlocked:
				repCode = 0x02
				status = "blocked"
			case protocol.StatusErrDialFailed:
				repCode = 0x05
			case protocol.StatusErrRateLimited:
				repCode = 0x02
			}
		}
		g.emitFinalLog(protocol.StreamLogEntry{
			StreamID:   streamID,
			NodeID:     targetNodeID,
			TargetHost: host,
			TargetPort: port,
			Protocol:   "SOCKS5h",
			Status:     status,
			DialMs:     dialMs,
			StartedAt:  startedAt.UnixMilli(),
			DurationMs: dialMs,
			Error:      err.Error(),
		})
		writeSOCKS5Reply(conn, repCode, "")
		return
	}
	defer remoteConn.Close()

	boundAddr := ""
	if resp != nil {
		boundAddr = resp.BoundAddr
	}
	if err := writeSOCKS5Reply(conn, 0x00, boundAddr); err != nil {
		return
	}

	_ = conn.SetDeadline(time.Time{})
	clientConn := &bufferedConn{Conn: conn, r: br}
	g.spliceAndRecord(streamID, node, host, port, "SOCKS5h", startedAt, dialMs, clientConn, remoteConn, 0)
}

func readSOCKS5UserPass(br *bufio.Reader) (string, string, error) {
	ver, err := br.ReadByte()
	if err != nil || ver != 0x01 {
		return "", "", errors.New("invalid RFC 1929 auth version")
	}
	uLen, err := br.ReadByte()
	if err != nil {
		return "", "", err
	}
	uname := make([]byte, uLen)
	if uLen > 0 {
		if _, err := io.ReadFull(br, uname); err != nil {
			return "", "", err
		}
	}
	pLen, err := br.ReadByte()
	if err != nil {
		return "", "", err
	}
	passwd := make([]byte, pLen)
	if pLen > 0 {
		if _, err := io.ReadFull(br, passwd); err != nil {
			return "", "", err
		}
	}
	return string(uname), string(passwd), nil
}

func writeSOCKS5Reply(w io.Writer, rep byte, boundAddr string) error {
	var ip net.IP
	var port uint16
	if boundAddr != "" {
		if h, pStr, err := net.SplitHostPort(boundAddr); err == nil {
			ip = net.ParseIP(h)
			if p, pErr := strconv.Atoi(pStr); pErr == nil && p >= 0 && p <= 65535 {
				port = uint16(p)
			}
		}
	}

	var buf []byte
	if ip4 := ip.To4(); ip4 != nil {
		buf = make([]byte, 10)
		buf[0] = 0x05
		buf[1] = rep
		buf[2] = 0x00
		buf[3] = protocol.AddrTypeIPv4
		copy(buf[4:8], ip4)
		binary.BigEndian.PutUint16(buf[8:10], port)
	} else if ip16 := ip.To16(); ip16 != nil {
		buf = make([]byte, 22)
		buf[0] = 0x05
		buf[1] = rep
		buf[2] = 0x00
		buf[3] = protocol.AddrTypeIPv6
		copy(buf[4:20], ip16)
		binary.BigEndian.PutUint16(buf[20:22], port)
	} else {
		buf = []byte{0x05, rep, 0x00, protocol.AddrTypeIPv4, 0, 0, 0, 0, 0, 0}
	}
	_, err := w.Write(buf)
	return err
}

// --- HTTP & HTTP CONNECT ---

func (g *ProxyGateway) handleHTTP(conn net.Conn, br *bufio.Reader, fixedNodeID string) {
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}

	var targetNodeID string
	if fixedNodeID != "" {
		targetNodeID = fixedNodeID
	} else {
		user, pass, ok := parseProxyBasicAuth(req.Header.Get("Proxy-Authorization"))
		user = strings.TrimSpace(user)
		if !ok || user == "" || !g.checkUnifiedAuth(pass) {
			writeHTTPError(conn, http.StatusProxyAuthRequired, "Proxy Authentication Required", "Proxy-Authenticate: Basic realm=\"RelayMesh\"\r\n")
			return
		}
		targetNodeID = user
	}

	isConnect := strings.EqualFold(req.Method, http.MethodConnect)
	protoName := "HTTP"
	rawTarget := req.URL.Host
	defaultPort := uint16(80)
	if isConnect {
		protoName = "HTTP-CONNECT"
		rawTarget = req.Host
		if rawTarget == "" {
			rawTarget = req.URL.Host
		}
		defaultPort = 443
	} else {
		if rawTarget == "" {
			rawTarget = req.Host
		}
		if strings.EqualFold(req.URL.Scheme, "https") {
			defaultPort = 443
		}
	}

	host, port, addrType, err := parseHostPortNoDNS(rawTarget, defaultPort)
	if err != nil {
		writeHTTPError(conn, http.StatusBadRequest, "Invalid target host: "+err.Error(), "")
		return
	}

	streamID := g.streamSeq.Add(1)
	startedAt := time.Now()

	node, blockReason := g.checkKillSwitchAndNode(targetNodeID)
	if blockReason != "" {
		g.emitBlockedLog(streamID, targetNodeID, host, port, protoName, startedAt, blockReason)
		writeHTTPError(conn, http.StatusServiceUnavailable, "RelayMesh Kill Switch / Node Unavailable: "+blockReason, "")
		return
	}

	dialCtx, cancel := context.WithTimeout(g.baseContext(), streamDialTimeout)
	remoteConn, _, err := g.openTargetStream(dialCtx, node, addrType, host, port)
	cancel()
	dialMs := time.Since(startedAt).Milliseconds()
	if err != nil {
		status := "error"
		httpCode := http.StatusBadGateway
		var openErr *StreamOpenError
		if errors.As(err, &openErr) {
			switch openErr.Status {
			case protocol.StatusErrNodeOffline:
				httpCode = http.StatusServiceUnavailable
				status = "blocked"
			case protocol.StatusErrPrivateBlocked:
				httpCode = http.StatusForbidden
				status = "blocked"
			case protocol.StatusErrRateLimited:
				httpCode = http.StatusTooManyRequests
			}
		}
		g.emitFinalLog(protocol.StreamLogEntry{
			StreamID:   streamID,
			NodeID:     targetNodeID,
			TargetHost: host,
			TargetPort: port,
			Protocol:   protoName,
			Status:     status,
			DialMs:     dialMs,
			StartedAt:  startedAt.UnixMilli(),
			DurationMs: dialMs,
			Error:      err.Error(),
		})
		writeHTTPError(conn, httpCode, err.Error(), "")
		return
	}
	defer remoteConn.Close()

	_ = conn.SetDeadline(time.Time{})
	clientConn := &bufferedConn{Conn: conn, r: br}

	if isConnect {
		if _, err := conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
			return
		}
		g.spliceAndRecord(streamID, node, host, port, protoName, startedAt, dialMs, clientConn, remoteConn, 0)
		return
	}

	// Plain HTTP proxy forwarding: rewrite to origin-form, strip proxy headers.
	origHost := req.Host
	if origHost == "" {
		origHost = rawTarget
	}
	req.Host = origHost
	req.RequestURI = ""
	req.URL.Scheme = ""
	req.URL.Host = ""
	req.Header.Del("Proxy-Authorization")
	req.Header.Del("Proxy-Connection")
	if req.Header.Get("Upgrade") == "" {
		req.Header.Set("Connection", "close")
		req.Close = true
	}

	txLim, _ := g.getNodeLimiters(node.ID, node.BandwidthLimitKbps)
	cw := &countingWriter{
		w:       remoteConn,
		limiter: txLim,
	}
	if err := req.Write(cw); err != nil {
		g.emitFinalLog(protocol.StreamLogEntry{
			StreamID:   streamID,
			NodeID:     targetNodeID,
			TargetHost: host,
			TargetPort: port,
			Protocol:   protoName,
			Status:     "error",
			DialMs:     dialMs,
			TxBytes:    cw.n,
			StartedAt:  startedAt.UnixMilli(),
			DurationMs: time.Since(startedAt).Milliseconds(),
			Error:      err.Error(),
		})
		return
	}
	if cw.n > 0 && g.store != nil {
		g.store.RecordStreamBytes(node.ID, cw.n, 0)
	}

	g.spliceAndRecord(streamID, node, host, port, protoName, startedAt, dialMs, clientConn, remoteConn, cw.n)
}

type countingWriter struct {
	w       io.Writer
	limiter *netguard.TokenBucket
	n       int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	if c.limiter != nil && len(p) > 0 {
		c.limiter.Wait(len(p))
	}
	written, err := c.w.Write(p)
	c.n += int64(written)
	return written, err
}

func parseProxyBasicAuth(header string) (user, pass string, ok bool) {
	if header == "" {
		return "", "", false
	}
	const prefix = "Basic "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", "", false
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(header[len(prefix):]))
	if err != nil {
		return "", "", false
	}
	u, p, found := strings.Cut(string(decoded), ":")
	if !found {
		return "", "", false
	}
	return u, p, true
}

// parseHostPortNoDNS extracts host, port, and wire AddrType purely syntactically
// without EVER performing a local DNS lookup.
func parseHostPortNoDNS(raw string, defaultPort uint16) (host string, port uint16, addrType uint8, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", 0, 0, errors.New("empty host")
	}

	var portStr string
	if h, p, splitErr := net.SplitHostPort(raw); splitErr == nil {
		host = h
		portStr = p
	} else {
		// Might be bare hostname or bare IPv6 literal (with or without brackets).
		host = strings.TrimPrefix(strings.TrimSuffix(raw, "]"), "[")
	}

	if host == "" {
		return "", 0, 0, errors.New("empty host")
	}

	if portStr == "" {
		port = defaultPort
	} else {
		pNum, pErr := strconv.Atoi(portStr)
		if pErr != nil || pNum < 1 || pNum > 65535 {
			return "", 0, 0, fmt.Errorf("invalid port %q", portStr)
		}
		port = uint16(pNum)
	}

	if ip := net.ParseIP(host); ip != nil {
		if ip.To4() != nil {
			addrType = protocol.AddrTypeIPv4
		} else {
			addrType = protocol.AddrTypeIPv6
		}
	} else {
		addrType = protocol.AddrTypeDomain
	}
	return host, port, addrType, nil
}

func writeHTTPError(w io.Writer, statusCode int, body string, extraHeaders string) {
	statusText := http.StatusText(statusCode)
	if statusText == "" {
		statusText = "Error"
	}
	resp := fmt.Sprintf(
		"HTTP/1.1 %d %s\r\n%sContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		statusCode, statusText, extraHeaders, len(body), body,
	)
	_, _ = io.WriteString(w, resp)
}

// --- Kill Switch, Stream Opening, & Bidirectional Splicing ---

func (g *ProxyGateway) baseContext() context.Context {
	g.mu.Lock()
	ctx := g.stopCtx
	g.mu.Unlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// checkKillSwitchAndNode strictly enforces GlobalKillSwitch, per-node KillSwitch,
// and Status == "online". Never allows fallback.
func (g *ProxyGateway) checkKillSwitchAndNode(nodeID string) (*protocol.NodeInfo, string) {
	if g.globalKillSwitch.Load() {
		return nil, "global kill switch enabled"
	}
	if g.store == nil {
		return nil, "channel store unavailable"
	}
	node, err := g.store.GetNode(nodeID)
	if err != nil {
		return nil, "node not found"
	}
	if node.KillSwitch {
		return node, "node kill switch enabled"
	}
	if node.Status != protocol.NodeStatusOnline {
		return node, fmt.Sprintf("node status is %s (must be online)", node.Status)
	}
	return node, ""
}

func (g *ProxyGateway) openTargetStream(
	ctx context.Context,
	node *protocol.NodeInfo,
	addrType uint8,
	host string,
	port uint16,
) (net.Conn, *protocol.StreamOpenResp, error) {
	// 100% encrypted Relay tunnel routing only; NEVER dial target hosts locally.
	if g.opener == nil {
		return nil, nil, &StreamOpenError{
			Status: protocol.StatusErrNodeOffline,
			ErrMsg: "relay tunnel client not configured",
		}
	}
	return g.opener.OpenStream(ctx, node.ID, addrType, host, port, protocol.StreamKindTCP)
}

func (g *ProxyGateway) spliceAndRecord(
	streamID uint64,
	node *protocol.NodeInfo,
	host string,
	port uint16,
	protoName string,
	startedAt time.Time,
	dialMs int64,
	clientConn net.Conn,
	remoteConn net.Conn,
	initialTx int64,
) {
	if !g.registerActiveStream(streamID, node.ID, clientConn, remoteConn) {
		_ = clientConn.Close()
		_ = remoteConn.Close()
		return
	}
	defer g.unregisterActiveStream(streamID, node.ID)

	if g.store != nil {
		g.store.OnLocalStreamOpen(node.ID)
		defer g.store.OnLocalStreamClose(node.ID)
	}

	activeEntry := protocol.StreamLogEntry{
		StreamID:   streamID,
		NodeID:     node.ID,
		TargetHost: host,
		TargetPort: port,
		Protocol:   protoName,
		Status:     "active",
		DialMs:     dialMs,
		TxBytes:    initialTx,
		StartedAt:  startedAt.UnixMilli(),
	}
	if g.store != nil {
		g.store.AddStreamLog(activeEntry)
	}
	if g.cfg.OnStreamLog != nil {
		g.cfg.OnStreamLog(activeEntry)
	}

	txLim, rxLim := g.getNodeLimiters(node.ID, node.BandwidthLimitKbps)

	var (
		txTotal atomic.Int64
		rxTotal atomic.Int64
	)
	txTotal.Store(initialTx)

	clientReader := &netguard.CountingReader{
		R:       clientConn,
		Limiter: txLim,
		OnBytes: func(n int64) {
			txTotal.Add(n)
			if g.store != nil {
				g.store.RecordStreamBytes(node.ID, n, 0)
			}
		},
	}
	remoteReader := &netguard.CountingReader{
		R:       remoteConn,
		Limiter: rxLim,
		OnBytes: func(n int64) {
			rxTotal.Add(n)
			if g.store != nil {
				g.store.RecordStreamBytes(node.ID, 0, n)
			}
		},
	}

	var spliceErr error
	var errMu sync.Mutex
	recordErr := func(err error) {
		if err == nil || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
			return
		}
		errMu.Lock()
		if spliceErr == nil {
			spliceErr = err
		}
		errMu.Unlock()
	}

	var wg sync.WaitGroup
	wg.Add(2)

	// Client -> Remote (TX)
	go func() {
		defer wg.Done()
		bufPtr := copyBufPool.Get().(*[]byte)
		defer copyBufPool.Put(bufPtr)
		_, err := io.CopyBuffer(remoteConn, clientReader, *bufPtr)
		recordErr(err)
		if cw, ok := remoteConn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else if err != nil && !errors.Is(err, io.EOF) {
			_ = remoteConn.Close()
		} else {
			// Stream does not support TCP half-close (e.g. Yamux or net.Pipe):
			// allow a brief grace period for in-flight response bytes, then unblock.
			_ = remoteConn.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
		}
	}()

	// Remote -> Client (RX)
	go func() {
		defer wg.Done()
		bufPtr := copyBufPool.Get().(*[]byte)
		defer copyBufPool.Put(bufPtr)
		_, err := io.CopyBuffer(clientConn, remoteReader, *bufPtr)
		recordErr(err)
		if cw, ok := clientConn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
		// Unblock client->remote copy promptly once remote finishes responding.
		_ = clientConn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	}()

	wg.Wait()

	finalStatus := "closed"
	errStr := ""
	if spliceErr != nil && !isBenignCloseErr(spliceErr) {
		finalStatus = "error"
		errStr = spliceErr.Error()
	}

	finalEntry := protocol.StreamLogEntry{
		StreamID:   streamID,
		NodeID:     node.ID,
		TargetHost: host,
		TargetPort: port,
		Protocol:   protoName,
		Status:     finalStatus,
		DialMs:     dialMs,
		TxBytes:    txTotal.Load(),
		RxBytes:    rxTotal.Load(),
		StartedAt:  startedAt.UnixMilli(),
		DurationMs: time.Since(startedAt).Milliseconds(),
		Error:      errStr,
	}
	if g.store != nil {
		g.store.UpdateStreamLog(finalEntry)
	}
	if g.cfg.OnStreamLog != nil {
		g.cfg.OnStreamLog(finalEntry)
	}
}

func (g *ProxyGateway) emitBlockedLog(
	streamID uint64,
	nodeID string,
	host string,
	port uint16,
	protoName string,
	startedAt time.Time,
	reason string,
) {
	entry := protocol.StreamLogEntry{
		StreamID:   streamID,
		NodeID:     nodeID,
		TargetHost: host,
		TargetPort: port,
		Protocol:   protoName,
		Status:     "blocked",
		DialMs:     0,
		StartedAt:  startedAt.UnixMilli(),
		DurationMs: time.Since(startedAt).Milliseconds(),
		Error:      reason,
	}
	if g.store != nil {
		g.store.AddStreamLog(entry)
	}
	if g.cfg.OnStreamLog != nil {
		g.cfg.OnStreamLog(entry)
	}
}

func (g *ProxyGateway) emitFinalLog(entry protocol.StreamLogEntry) {
	if g.store != nil {
		g.store.AddStreamLog(entry)
	}
	if g.cfg.OnStreamLog != nil {
		g.cfg.OnStreamLog(entry)
	}
}

func isBenignCloseErr(err error) bool {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "use of closed network connection") ||
		strings.Contains(msg, "stream closed") ||
		strings.Contains(msg, "wsarecv") ||
		strings.Contains(msg, "connection reset by peer")
}

func listenUnifiedLoopback(preferred int, listenFn func(addr string) (net.Listener, error)) (net.Listener, int, error) {
	if preferred < 0 {
		ln, err := listenFn("127.0.0.1:0")
		if err != nil {
			return nil, 0, err
		}
		return ln, extractListenerPort(ln), nil
	}
	startPort := preferred
	if startPort == 0 {
		startPort = defaultUnifiedPort
	}
	// Try preferred port, then auto-fallback across next 100 ports, finally ephemeral :0.
	for p := startPort; p <= startPort+100 && p <= 65535; p++ {
		ln, err := listenFn(fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			return ln, extractListenerPort(ln), nil
		}
	}
	ln, err := listenFn("127.0.0.1:0")
	if err != nil {
		return nil, 0, err
	}
	return ln, extractListenerPort(ln), nil
}

func extractListenerPort(ln net.Listener) int {
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
		return tcpAddr.Port
	}
	if _, portStr, err := net.SplitHostPort(ln.Addr().String()); err == nil {
		if p, err := strconv.Atoi(portStr); err == nil {
			return p
		}
	}
	return 0
}
