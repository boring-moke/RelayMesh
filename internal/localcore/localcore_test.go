package localcore

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/pkg/buildinfo"
	rmcrypto "github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

// --- In-memory net.Listener / Dialer for deterministic, zero-flake, sandbox-safe testing ---

type memNetwork struct {
	mu       sync.Mutex
	nextPort int
	bound    map[string]*memListener
}

func newMemNetwork() *memNetwork {
	return &memNetwork{
		nextPort: 40000,
		bound:    make(map[string]*memListener),
	}
}

func (n *memNetwork) Listen(network, address string) (net.Listener, error) {
	host, portStr, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, err
	}

	n.mu.Lock()
	defer n.mu.Unlock()

	if port == 0 {
		for {
			n.nextPort++
			candidate := net.JoinHostPort(host, strconv.Itoa(n.nextPort))
			if _, exists := n.bound[candidate]; !exists {
				port = n.nextPort
				address = candidate
				break
			}
		}
	} else {
		address = net.JoinHostPort(host, strconv.Itoa(port))
		if _, exists := n.bound[address]; exists {
			return nil, fmt.Errorf("address %s already in use", address)
		}
	}

	ln := &memListener{
		net:   n,
		addr:  &net.TCPAddr{IP: net.ParseIP(host), Port: port},
		key:   address,
		conns: make(chan net.Conn, 64),
		done:  make(chan struct{}),
	}
	n.bound[address] = ln
	return ln, nil
}

func (n *memNetwork) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	n.mu.Lock()
	ln, ok := n.bound[address]
	n.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("dial %s: connection refused", address)
	}

	cSide, sSide := newBufferedPipe()
	select {
	case <-ln.done:
		_ = cSide.Close()
		_ = sSide.Close()
		return nil, fmt.Errorf("dial %s: listener closed", address)
	case <-ctx.Done():
		_ = cSide.Close()
		_ = sSide.Close()
		return nil, ctx.Err()
	case ln.conns <- sSide:
		return cSide, nil
	}
}

type pipeHalf struct {
	mu           sync.Mutex
	buf          bytes.Buffer
	maxBuf       int
	writerClosed bool
	readerClosed bool
	readSignal   chan struct{}
	writeSignal  chan struct{}
	readDL       time.Time
	writeDL      time.Time
}

func newPipeHalf(capacity int) *pipeHalf {
	return &pipeHalf{
		maxBuf:      capacity,
		readSignal:  make(chan struct{}),
		writeSignal: make(chan struct{}),
	}
}

func (h *pipeHalf) notifyReadLocked() {
	close(h.readSignal)
	h.readSignal = make(chan struct{})
}

func (h *pipeHalf) notifyWriteLocked() {
	close(h.writeSignal)
	h.writeSignal = make(chan struct{})
}

func (h *pipeHalf) Read(p []byte) (int, error) {
	for {
		h.mu.Lock()
		if h.readerClosed {
			h.mu.Unlock()
			return 0, net.ErrClosed
		}
		if h.buf.Len() > 0 {
			n, _ := h.buf.Read(p)
			h.notifyWriteLocked()
			h.mu.Unlock()
			return n, nil
		}
		if h.writerClosed {
			h.mu.Unlock()
			return 0, io.EOF
		}
		dl := h.readDL
		sig := h.readSignal
		h.mu.Unlock()

		if !dl.IsZero() {
			rem := time.Until(dl)
			if rem <= 0 {
				return 0, osTimeoutErr{}
			}
			timer := time.NewTimer(rem)
			select {
			case <-sig:
				timer.Stop()
			case <-timer.C:
				return 0, osTimeoutErr{}
			}
		} else {
			<-sig
		}
	}
}

func (h *pipeHalf) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		h.mu.Lock()
		if h.writerClosed || h.readerClosed {
			h.mu.Unlock()
			return written, net.ErrClosed
		}
		avail := h.maxBuf - h.buf.Len()
		if avail > 0 {
			chunk := p
			if len(chunk) > avail {
				chunk = chunk[:avail]
			}
			_, _ = h.buf.Write(chunk)
			written += len(chunk)
			p = p[len(chunk):]
			h.notifyReadLocked()
			h.mu.Unlock()
			continue
		}
		dl := h.writeDL
		sig := h.writeSignal
		h.mu.Unlock()

		if !dl.IsZero() {
			rem := time.Until(dl)
			if rem <= 0 {
				return written, osTimeoutErr{}
			}
			timer := time.NewTimer(rem)
			select {
			case <-sig:
				timer.Stop()
			case <-timer.C:
				return written, osTimeoutErr{}
			}
		} else {
			<-sig
		}
	}
	return written, nil
}

type osTimeoutErr struct{}

func (osTimeoutErr) Error() string   { return "i/o timeout" }
func (osTimeoutErr) Timeout() bool   { return true }
func (osTimeoutErr) Temporary() bool { return true }

type bufferedPipeConn struct {
	r *pipeHalf
	w *pipeHalf
}

func newBufferedPipe() (net.Conn, net.Conn) {
	aToB := newPipeHalf(64 * 1024)
	bToA := newPipeHalf(64 * 1024)
	return &bufferedPipeConn{r: bToA, w: aToB}, &bufferedPipeConn{r: aToB, w: bToA}
}

func (c *bufferedPipeConn) Read(p []byte) (int, error)  { return c.r.Read(p) }
func (c *bufferedPipeConn) Write(p []byte) (int, error) { return c.w.Write(p) }
func (c *bufferedPipeConn) Close() error {
	c.w.mu.Lock()
	c.w.writerClosed = true
	c.w.notifyReadLocked()
	c.w.notifyWriteLocked()
	c.w.mu.Unlock()

	c.r.mu.Lock()
	c.r.readerClosed = true
	c.r.notifyReadLocked()
	c.r.notifyWriteLocked()
	c.r.mu.Unlock()
	return nil
}
func (c *bufferedPipeConn) LocalAddr() net.Addr  { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1} }
func (c *bufferedPipeConn) RemoteAddr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 2} }
func (c *bufferedPipeConn) SetDeadline(t time.Time) error {
	_ = c.SetReadDeadline(t)
	return c.SetWriteDeadline(t)
}
func (c *bufferedPipeConn) SetReadDeadline(t time.Time) error {
	c.r.mu.Lock()
	c.r.readDL = t
	c.r.notifyReadLocked()
	c.r.mu.Unlock()
	return nil
}
func (c *bufferedPipeConn) SetWriteDeadline(t time.Time) error {
	c.w.mu.Lock()
	c.w.writeDL = t
	c.w.notifyWriteLocked()
	c.w.mu.Unlock()
	return nil
}

type memListener struct {
	net       *memNetwork
	addr      net.Addr
	key       string
	conns     chan net.Conn
	done      chan struct{}
	closeOnce sync.Once
}

func (l *memListener) Accept() (net.Conn, error) {
	select {
	case <-l.done:
		return nil, net.ErrClosed
	case c := <-l.conns:
		return c, nil
	}
}

func (l *memListener) Close() error {
	l.closeOnce.Do(func() {
		close(l.done)
		l.net.mu.Lock()
		delete(l.net.bound, l.key)
		l.net.mu.Unlock()
	})
	return nil
}

func (l *memListener) Addr() net.Addr {
	return l.addr
}

// --- Mock StreamOpener & Protocol Helpers ---

type capturedOpen struct {
	NodeID   string
	AddrType uint8
	Host     string
	Port     uint16
	Kind     uint8
}

type mockStreamOpener struct {
	mu       sync.Mutex
	calls    []capturedOpen
	openFunc func(ctx context.Context, nodeID string, addrType uint8, host string, port uint16, kind uint8) (net.Conn, *protocol.StreamOpenResp, error)
}

func (m *mockStreamOpener) OpenStream(
	ctx context.Context,
	nodeID string,
	addrType uint8,
	host string,
	port uint16,
	kind uint8,
) (net.Conn, *protocol.StreamOpenResp, error) {
	m.mu.Lock()
	m.calls = append(m.calls, capturedOpen{
		NodeID:   nodeID,
		AddrType: addrType,
		Host:     host,
		Port:     port,
		Kind:     kind,
	})
	fn := m.openFunc
	m.mu.Unlock()

	if fn != nil {
		return fn(ctx, nodeID, addrType, host, port, kind)
	}
	clientSide, serverSide := net.Pipe()
	go func() {
		defer serverSide.Close()
		_, _ = io.Copy(serverSide, serverSide)
	}()
	return clientSide, &protocol.StreamOpenResp{
		Status:        protocol.StatusOK,
		DialLatencyMs: 12,
		BoundAddr:     "203.0.113.5:55555",
	}, nil
}

func (m *mockStreamOpener) CallCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.calls)
}

func (m *mockStreamOpener) LastCall() capturedOpen {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls[len(m.calls)-1]
}

func dialSOCKS5(
	t *testing.T,
	dialFn func(ctx context.Context, network, addr string) (net.Conn, error),
	proxyAddr string,
	useAuth bool,
	user, pass string,
	atyp byte,
	host string,
	port uint16,
) (net.Conn, byte, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := dialFn(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, 0, err
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	if useAuth {
		if _, err := conn.Write([]byte{0x05, 0x01, 0x02}); err != nil {
			conn.Close()
			return nil, 0, err
		}
	} else {
		if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
			conn.Close()
			return nil, 0, err
		}
	}

	var sel [2]byte
	if _, err := io.ReadFull(conn, sel[:]); err != nil {
		conn.Close()
		return nil, 0, err
	}
	if sel[0] != 0x05 {
		conn.Close()
		return nil, 0, fmt.Errorf("unexpected socks version %d", sel[0])
	}
	if sel[1] == 0xFF {
		conn.Close()
		return nil, 0xFF, errors.New("no acceptable auth method")
	}
	if sel[1] == 0x02 {
		authReq := make([]byte, 0, 3+len(user)+len(pass))
		authReq = append(authReq, 0x01, byte(len(user)))
		authReq = append(authReq, []byte(user)...)
		authReq = append(authReq, byte(len(pass)))
		authReq = append(authReq, []byte(pass)...)
		if _, err := conn.Write(authReq); err != nil {
			conn.Close()
			return nil, 0, err
		}
		var authResp [2]byte
		if _, err := io.ReadFull(conn, authResp[:]); err != nil {
			conn.Close()
			return nil, 0, err
		}
		if authResp[1] != 0x00 {
			conn.Close()
			return nil, authResp[1], errors.New("socks5 auth rejected")
		}
	}

	req := []byte{0x05, 0x01, 0x00, atyp}
	switch atyp {
	case protocol.AddrTypeIPv4:
		req = append(req, net.ParseIP(host).To4()...)
	case protocol.AddrTypeDomain:
		req = append(req, byte(len(host)))
		req = append(req, []byte(host)...)
	case protocol.AddrTypeIPv6:
		req = append(req, net.ParseIP(host).To16()...)
	}
	req = binary.BigEndian.AppendUint16(req, port)
	if _, err := conn.Write(req); err != nil {
		conn.Close()
		return nil, 0, err
	}

	var repHdr [4]byte
	if _, err := io.ReadFull(conn, repHdr[:]); err != nil {
		conn.Close()
		return nil, 0, err
	}
	switch repHdr[3] {
	case protocol.AddrTypeIPv4:
		var skip [6]byte
		_, _ = io.ReadFull(conn, skip[:])
	case protocol.AddrTypeIPv6:
		var skip [18]byte
		_, _ = io.ReadFull(conn, skip[:])
	case protocol.AddrTypeDomain:
		var dLen [1]byte
		_, _ = io.ReadFull(conn, dLen[:])
		skip := make([]byte, int(dLen[0])+2)
		_, _ = io.ReadFull(conn, skip)
	}

	_ = conn.SetDeadline(time.Time{})
	return conn, repHdr[1], nil
}

// --- Tests ---

func TestChannelStorePersistenceAnd1000Nodes(t *testing.T) {
	dir := t.TempDir()
	store, err := NewChannelStore(dir)
	if err != nil {
		t.Fatalf("NewChannelStore: %v", err)
	}

	const totalNodes = 1000
	for i := 0; i < totalNodes; i++ {
		store.UpsertNode(protocol.NodeInfo{
			ID:     fmt.Sprintf("node-%04d", i),
			Name:   fmt.Sprintf("Node #%04d", i),
			Status: protocol.NodeStatusOnline,
			ExitIP: fmt.Sprintf("198.51.%d.%d", i/250, 1+i%250),
			Tags:   []string{"agent-tag"},
			RTTMs:  30 + int64(i%50),
		})
	}
	if got := store.NodeCount(); got != totalNodes {
		t.Fatalf("NodeCount got %d want %d", got, totalNodes)
	}

	// Apply 25 metrics batches to verify 20-point sparkline cap and speed.
	deltas := make([]protocol.NodeMetricsDelta, totalNodes)
	for round := 1; round <= 25; round++ {
		for i := 0; i < totalNodes; i++ {
			deltas[i] = protocol.NodeMetricsDelta{
				ID:            fmt.Sprintf("node-%04d", i),
				Status:        protocol.NodeStatusOnline,
				RTTMs:         int64(20 + round),
				TxBytes:       int64(round * 1000),
				RxBytes:       int64(round * 2000),
				TxBps:         int64(round * 100),
				RxBps:         int64(round * 200),
				ActiveStreams: int32(round % 5),
				TotalStreams:  int64(round * 2),
				LastHeartbeat: time.Now().UnixMilli(),
			}
		}
		store.ApplyMetricsBatch(deltas)
	}

	n0, err := store.GetNode("node-0000")
	if err != nil {
		t.Fatalf("GetNode: %v", err)
	}
	if len(n0.HistoryRx) != MaxSparklinePoints || len(n0.HistoryTx) != MaxSparklinePoints {
		t.Fatalf("sparkline length got rx=%d tx=%d want %d", len(n0.HistoryRx), len(n0.HistoryTx), MaxSparklinePoints)
	}
	if n0.HistoryRx[0] != 6*200 || n0.HistoryRx[MaxSparklinePoints-1] != 25*200 {
		t.Fatalf("unexpected sparkline window: first=%d last=%d", n0.HistoryRx[0], n0.HistoryRx[MaxSparklinePoints-1])
	}

	// Persist per-node overrides and verify reload from channels.json.
	alias := "Tokyo VIP"
	group := "Production"
	notes := "Primary gateway"
	ks := true
	bw := int64(5000)
	lp := 20123
	updated, err := store.UpdateChannelConfig(protocol.ChannelConfigUpdate{
		NodeID:             "node-0042",
		Alias:              &alias,
		Group:              &group,
		Tags:               []string{"vip", "jp"},
		Notes:              &notes,
		KillSwitch:         &ks,
		BandwidthLimitKbps: &bw,
		LocalPort:          &lp,
	})
	if err != nil {
		t.Fatalf("UpdateChannelConfig: %v", err)
	}
	if updated.Alias != alias || updated.Group != group || !updated.KillSwitch || updated.BandwidthLimitKbps != bw || updated.LocalPort != lp {
		t.Fatalf("override not applied: %+v", updated)
	}

	reloaded, err := NewChannelStore(dir)
	if err != nil {
		t.Fatalf("reload NewChannelStore: %v", err)
	}
	reloaded.UpsertNode(protocol.NodeInfo{
		ID:     "node-0042",
		Name:   "Node #0042",
		Status: protocol.NodeStatusOnline,
		Tags:   []string{"original-agent-tag"},
	})
	got42, err := reloaded.GetNode("node-0042")
	if err != nil {
		t.Fatalf("reloaded GetNode: %v", err)
	}
	if got42.Alias != alias || got42.Group != group || got42.Notes != notes || !got42.KillSwitch || got42.BandwidthLimitKbps != bw || got42.LocalPort != lp {
		t.Fatalf("persisted override mismatch after reload: %+v", got42)
	}
	if len(got42.Tags) != 2 || got42.Tags[0] != "vip" {
		t.Fatalf("persisted tags mismatch: %+v", got42.Tags)
	}

	// Test stream log ring buffers (global 500, per-node 100).
	for i := 1; i <= 600; i++ {
		nid := "node-0001"
		if i <= 150 {
			nid = "node-0000"
		}
		store.AddStreamLog(protocol.StreamLogEntry{
			StreamID:   uint64(i),
			NodeID:     nid,
			TargetHost: "example.com",
			TargetPort: 443,
			Protocol:   "SOCKS5h",
			Status:     "active",
		})
	}
	store.UpdateStreamLog(protocol.StreamLogEntry{
		StreamID:   600,
		NodeID:     "node-0001",
		TargetHost: "example.com",
		TargetPort: 443,
		Protocol:   "SOCKS5h",
		Status:     "closed",
		RxBytes:    999,
	})

	allLogs := store.GetAllStreamLogs(0)
	if len(allLogs) != MaxGlobalStreamLogs {
		t.Fatalf("global logs len got %d want %d", len(allLogs), MaxGlobalStreamLogs)
	}
	if allLogs[0].StreamID != 600 || allLogs[0].Status != "closed" || allLogs[0].RxBytes != 999 {
		t.Fatalf("newest global log mismatch: %+v", allLogs[0])
	}
	if allLogs[len(allLogs)-1].StreamID != 101 {
		t.Fatalf("oldest retained global log got %d want 101", allLogs[len(allLogs)-1].StreamID)
	}

	node0Logs := store.GetNodeStreamLogs("node-0000", 0)
	if len(node0Logs) != MaxNodeStreamLogs {
		t.Fatalf("node-0000 logs len got %d want %d", len(node0Logs), MaxNodeStreamLogs)
	}
	if node0Logs[0].StreamID != 150 || node0Logs[len(node0Logs)-1].StreamID != 51 {
		t.Fatalf("node-0000 ring bounds mismatch: newest=%d oldest=%d", node0Logs[0].StreamID, node0Logs[len(node0Logs)-1].StreamID)
	}

	// Verify ReplaceRelaySnapshot removes stale nodes while retaining persistent overrides.
	store.ReplaceRelaySnapshot([]protocol.NodeInfo{
		{ID: "node-0000", Status: protocol.NodeStatusOnline},
		{ID: "node-0042", Status: protocol.NodeStatusOnline},
	})
	if store.NodeCount() != 2 {
		t.Fatalf("expected 2 nodes after ReplaceRelaySnapshot, got %d", store.NodeCount())
	}
	if _, err := store.GetNode("node-0001"); !errors.Is(err, ErrNodeNotFound) {
		t.Fatalf("expected stale node-0001 to be removed, got err=%v", err)
	}
	got42AfterSnap, err := store.GetNode("node-0042")
	if err != nil || got42AfterSnap.Alias != alias {
		t.Fatalf("expected node-0042 override preserved after snapshot: node=%+v err=%v", got42AfterSnap, err)
	}

	// Concurrent read/write stress test.
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				_ = store.ListNodes()
				var st protocol.ClusterStats
				store.FillClusterStats(&st)
				store.ApplyMetricsBatch([]protocol.NodeMetricsDelta{{
					ID:    "node-0000",
					RTTMs: int64(worker + i),
					RxBps: int64(i * 10),
				}})
				store.AddStreamLog(protocol.StreamLogEntry{
					StreamID: uint64(10000 + worker*100 + i),
					NodeID:   "node-0000",
					Status:   "closed",
				})
			}
		}(g)
	}
	wg.Wait()
}

func TestRealLoopbackPortBindingAndFallback(t *testing.T) {
	store, _ := NewChannelStore("")
	store.UpsertNode(protocol.NodeInfo{ID: "real-bind-1", Status: protocol.NodeStatusOnline})
	store.UpsertNode(protocol.NodeInfo{ID: "real-bind-2", Status: protocol.NodeStatusOnline})

	// Occupy a real loopback port to verify unified port auto-fallback.
	busyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("real loopback listen: %v", err)
	}
	defer busyLn.Close()
	busyPort := busyLn.Addr().(*net.TCPAddr).Port

	gw := NewProxyGateway(store, &mockStreamOpener{}, ProxyGatewayConfig{
		UnifiedPort:        busyPort,
		DedicatedPortStart: 27001,
		DedicatedPortEnd:   27100,
	})
	if err := gw.Start(context.Background()); err != nil {
		t.Fatalf("gateway Start with busy unified port: %v", err)
	}
	defer gw.Stop()

	if gw.UnifiedPort() == busyPort || gw.UnifiedPort() <= 0 {
		t.Fatalf("expected auto-fallback off busy port %d, got %d", busyPort, gw.UnifiedPort())
	}

	p1, err := gw.AllocateNodePort("real-bind-1", 0)
	if err != nil || p1 < 27001 || p1 > 27100 {
		t.Fatalf("AllocateNodePort real-bind-1: port=%d err=%v", p1, err)
	}
	p2, err := gw.AllocateNodePort("real-bind-2", 0)
	if err != nil || p2 == p1 || p2 < 27001 || p2 > 27100 {
		t.Fatalf("AllocateNodePort real-bind-2: port=%d err=%v", p2, err)
	}
	// Attempting to assign p1 to another node must fail cleanly.
	if _, err := gw.AllocateNodePort("real-bind-2", p1); err == nil {
		t.Fatalf("expected conflict when assigning already-used port %d", p1)
	}
	if err := gw.ReleaseNodePort("real-bind-1"); err != nil {
		t.Fatalf("ReleaseNodePort: %v", err)
	}
	if got := gw.GetNodePort("real-bind-1"); got != 0 {
		t.Fatalf("expected port 0 after release, got %d", got)
	}
}

func TestProxyGatewayUnifiedAuthSOCKS5hAndZeroDNSLeak(t *testing.T) {
	mn := newMemNetwork()
	store, err := NewChannelStore("")
	if err != nil {
		t.Fatalf("NewChannelStore: %v", err)
	}
	store.UpsertNode(protocol.NodeInfo{
		ID:     "node-tokyo-01",
		Status: protocol.NodeStatusOnline,
	})

	opener := &mockStreamOpener{}
	gw := NewProxyGateway(store, opener, ProxyGatewayConfig{
		UnifiedPort: -1,
		AuthToken:   "cluster-secret",
		ListenFunc:  mn.Listen,
	})
	if err := gw.Start(context.Background()); err != nil {
		t.Fatalf("gateway Start: %v", err)
	}
	defer gw.Stop()

	proxyAddr := fmt.Sprintf("127.0.0.1:%d", gw.UnifiedPort())

	// 1. Wrong token and empty token MUST be rejected before touching opener.
	_, _, authErr := dialSOCKS5(t, mn.DialContext, proxyAddr, true, "node-tokyo-01", "wrong-secret", protocol.AddrTypeDomain, "secret.invalid", 443)
	if authErr == nil {
		t.Fatalf("expected auth rejection for wrong token")
	}
	_, _, emptyPassErr := dialSOCKS5(t, mn.DialContext, proxyAddr, true, "node-tokyo-01", "", protocol.AddrTypeDomain, "secret.invalid", 443)
	if emptyPassErr == nil {
		t.Fatalf("expected auth rejection for empty token when AuthToken is set")
	}
	_, _, noAuthErr := dialSOCKS5(t, mn.DialContext, proxyAddr, false, "", "", protocol.AddrTypeDomain, "secret.invalid", 443)
	if noAuthErr == nil {
		t.Fatalf("expected rejection for unauthenticated SOCKS5 on unified port")
	}
	if opener.CallCount() != 0 {
		t.Fatalf("opener should not be called on auth failure")
	}

	// 2. Valid nodeID:token with unresolvable domain proves zero local DNS leak!
	fakeDomain := "never-resolve-locally.internal.invalid"
	conn, rep, err := dialSOCKS5(t, mn.DialContext, proxyAddr, true, "node-tokyo-01", "cluster-secret", protocol.AddrTypeDomain, fakeDomain, 8443)
	if err != nil || rep != 0x00 {
		t.Fatalf("SOCKS5h dial failed: rep=%d err=%v", rep, err)
	}
	payload := []byte("zero-dns-leak-payload")
	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	echoed := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, echoed); err != nil {
		t.Fatalf("read echoed payload: %v", err)
	}
	conn.Close()
	if !bytes.Equal(echoed, payload) {
		t.Fatalf("echo mismatch: got %q want %q", echoed, payload)
	}

	last := opener.LastCall()
	if last.NodeID != "node-tokyo-01" || last.AddrType != protocol.AddrTypeDomain || last.Host != fakeDomain || last.Port != 8443 {
		t.Fatalf("unexpected tunnel open args: %+v", last)
	}

	// 3. IPv4 literal target.
	conn4, rep4, err := dialSOCKS5(t, mn.DialContext, proxyAddr, true, "node-tokyo-01", "cluster-secret", protocol.AddrTypeIPv4, "93.184.216.34", 80)
	if err != nil || rep4 != 0x00 {
		t.Fatalf("SOCKS5 IPv4 failed: rep=%d err=%v", rep4, err)
	}
	conn4.Close()
	last4 := opener.LastCall()
	if last4.AddrType != protocol.AddrTypeIPv4 || last4.Host != "93.184.216.34" || last4.Port != 80 {
		t.Fatalf("unexpected IPv4 call: %+v", last4)
	}

	// 4. IPv6 literal target.
	conn6, rep6, err := dialSOCKS5(t, mn.DialContext, proxyAddr, true, "node-tokyo-01", "cluster-secret", protocol.AddrTypeIPv6, "2001:db8::1", 443)
	if err != nil || rep6 != 0x00 {
		t.Fatalf("SOCKS5 IPv6 failed: rep=%d err=%v", rep6, err)
	}
	conn6.Close()
	last6 := opener.LastCall()
	if last6.AddrType != protocol.AddrTypeIPv6 || last6.Host != "2001:db8::1" || last6.Port != 443 {
		t.Fatalf("unexpected IPv6 call: %+v", last6)
	}
}

func TestProxyGatewayUnifiedAuthHTTPConnectAndPlainHTTP(t *testing.T) {
	mn := newMemNetwork()
	store, _ := NewChannelStore("")
	store.UpsertNode(protocol.NodeInfo{
		ID:     "node-sg-02",
		Status: protocol.NodeStatusOnline,
	})

	var (
		mu                sync.Mutex
		receivedReqLine   string
		receivedProxyAuth string
	)
	opener := &mockStreamOpener{
		openFunc: func(ctx context.Context, nodeID string, addrType uint8, host string, port uint16, kind uint8) (net.Conn, *protocol.StreamOpenResp, error) {
			cSide, sSide := net.Pipe()
			go func() {
				defer sSide.Close()
				if port == 443 {
					_, _ = io.Copy(sSide, sSide)
					return
				}
				br := bufio.NewReader(sSide)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				mu.Lock()
				receivedReqLine = req.Method + " " + req.URL.RequestURI()
				receivedProxyAuth = req.Header.Get("Proxy-Authorization")
				mu.Unlock()
				body := "hello-from-remote-exit"
				_, _ = fmt.Fprintf(sSide, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
			}()
			return cSide, &protocol.StreamOpenResp{Status: protocol.StatusOK}, nil
		},
	}

	gw := NewProxyGateway(store, opener, ProxyGatewayConfig{
		UnifiedPort: -1,
		AuthToken:   "tok-123",
		ListenFunc:  mn.Listen,
	})
	if err := gw.Start(context.Background()); err != nil {
		t.Fatalf("gateway Start: %v", err)
	}
	defer gw.Stop()

	proxyAddr := fmt.Sprintf("127.0.0.1:%d", gw.UnifiedPort())

	// 1. Missing Proxy-Authorization -> 407.
	c407, err := mn.DialContext(context.Background(), "tcp", proxyAddr)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	_, _ = io.WriteString(c407, "CONNECT example.invalid:443 HTTP/1.1\r\nHost: example.invalid:443\r\n\r\n")
	resp407, err := http.ReadResponse(bufio.NewReader(c407), nil)
	c407.Close()
	if err != nil || resp407.StatusCode != http.StatusProxyAuthRequired {
		t.Fatalf("expected 407, got resp=%v err=%v", resp407, err)
	}

	// 1b. Wrong token in Proxy-Authorization -> 407.
	cBadTok, err := mn.DialContext(context.Background(), "tcp", proxyAddr)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	badHdr := base64.StdEncoding.EncodeToString([]byte("node-sg-02:wrong-tok"))
	_, _ = fmt.Fprintf(cBadTok, "CONNECT example.invalid:443 HTTP/1.1\r\nHost: example.invalid:443\r\nProxy-Authorization: Basic %s\r\n\r\n", badHdr)
	respBadTok, err := http.ReadResponse(bufio.NewReader(cBadTok), nil)
	cBadTok.Close()
	if err != nil || respBadTok.StatusCode != http.StatusProxyAuthRequired {
		t.Fatalf("expected 407 for wrong token, got resp=%v err=%v", respBadTok, err)
	}
	if opener.CallCount() != 0 {
		t.Fatalf("expected 0 opener calls on HTTP proxy auth failure")
	}

	// 2. Valid HTTP CONNECT with Basic base64(nodeID:token) + unresolvable domain.
	cConn, err := mn.DialContext(context.Background(), "tcp", proxyAddr)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	authHdr := base64.StdEncoding.EncodeToString([]byte("node-sg-02:tok-123"))
	_, _ = fmt.Fprintf(cConn, "CONNECT remote-only.invalid:443 HTTP/1.1\r\nHost: remote-only.invalid:443\r\nProxy-Authorization: Basic %s\r\n\r\n", authHdr)
	br := bufio.NewReader(cConn)
	resp200, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil || resp200.StatusCode != http.StatusOK {
		cConn.Close()
		t.Fatalf("expected 200 Connection Established, got resp=%v err=%v", resp200, err)
	}
	const connectPayload = "tunnel-connect-bytes"
	_, _ = io.WriteString(cConn, connectPayload)
	gotConnect := make([]byte, len(connectPayload))
	if _, err := io.ReadFull(br, gotConnect); err != nil {
		cConn.Close()
		t.Fatalf("read CONNECT echo: %v", err)
	}
	cConn.Close()
	if string(gotConnect) != connectPayload {
		t.Fatalf("CONNECT echo mismatch: got %q", gotConnect)
	}
	if last := opener.LastCall(); last.Host != "remote-only.invalid" || last.AddrType != protocol.AddrTypeDomain || last.NodeID != "node-sg-02" {
		t.Fatalf("CONNECT opener mismatch: %+v", last)
	}

	// 3. Plain HTTP GET via Go http.Client through unified proxy.
	proxyURL, _ := url.Parse(fmt.Sprintf("http://node-sg-02:tok-123@%s", proxyAddr))
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyURL(proxyURL),
			DialContext:       mn.DialContext,
			DisableKeepAlives: true,
		},
		Timeout: 5 * time.Second,
	}
	resp, err := client.Get("http://plain-remote.invalid/v1/check?ok=1")
	if err != nil {
		t.Fatalf("plain HTTP proxy GET failed: %v", err)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(bodyBytes) != "hello-from-remote-exit" {
		t.Fatalf("plain HTTP response mismatch: status=%d body=%q", resp.StatusCode, bodyBytes)
	}
	mu.Lock()
	gotLine := receivedReqLine
	gotAuth := receivedProxyAuth
	mu.Unlock()
	if gotLine != "GET /v1/check?ok=1" {
		t.Fatalf("expected origin-form request line, got %q", gotLine)
	}
	if gotAuth != "" {
		t.Fatalf("Proxy-Authorization header leaked upstream: %q", gotAuth)
	}
}

func TestProxyGatewayDedicatedPortDualModeNoAuth(t *testing.T) {
	mn := newMemNetwork()
	store, _ := NewChannelStore("")
	store.UpsertNode(protocol.NodeInfo{
		ID:     "node-ded-01",
		Status: protocol.NodeStatusOnline,
	})

	opener := &mockStreamOpener{}
	gw := NewProxyGateway(store, opener, ProxyGatewayConfig{
		UnifiedPort:        -1,
		DedicatedPortStart: 24001,
		DedicatedPortEnd:   24500,
		AuthToken:          "must-not-be-required-on-dedicated",
		ListenFunc:         mn.Listen,
	})
	if err := gw.Start(context.Background()); err != nil {
		t.Fatalf("gateway Start: %v", err)
	}
	defer gw.Stop()

	port, err := gw.AllocateNodePort("node-ded-01", 0)
	if err != nil {
		t.Fatalf("AllocateNodePort: %v", err)
	}
	if port < 24001 || port > 24500 {
		t.Fatalf("allocated port %d out of configured range", port)
	}
	// Idempotent re-allocation returns same port.
	portAgain, err := gw.AllocateNodePort("node-ded-01", 0)
	if err != nil || portAgain != port {
		t.Fatalf("expected idempotent port %d, got %d err=%v", port, portAgain, err)
	}

	dedAddr := fmt.Sprintf("127.0.0.1:%d", port)

	// 1. No-auth SOCKS5h on dedicated port.
	cSocks, rep, err := dialSOCKS5(t, mn.DialContext, dedAddr, false, "", "", protocol.AddrTypeDomain, "browser-tab.invalid", 443)
	if err != nil || rep != 0x00 {
		t.Fatalf("dedicated no-auth SOCKS5h failed: rep=%d err=%v", rep, err)
	}
	const socksMsg = "socks5-no-auth"
	_, _ = io.WriteString(cSocks, socksMsg)
	outSocks := make([]byte, len(socksMsg))
	if _, err := io.ReadFull(cSocks, outSocks); err != nil {
		t.Fatalf("dedicated SOCKS5 read echo: %v", err)
	}
	cSocks.Close()
	if string(outSocks) != socksMsg {
		t.Fatalf("dedicated SOCKS5 echo mismatch: %q", outSocks)
	}
	if last := opener.LastCall(); last.NodeID != "node-ded-01" || last.Host != "browser-tab.invalid" {
		t.Fatalf("dedicated SOCKS5 routed wrong: %+v", last)
	}

	// 2. No-auth HTTP CONNECT on the exact same dedicated port.
	cHTTP, err := mn.DialContext(context.Background(), "tcp", dedAddr)
	if err != nil {
		t.Fatalf("dial dedicated HTTP CONNECT: %v", err)
	}
	_, _ = io.WriteString(cHTTP, "CONNECT browser-https.invalid:443 HTTP/1.1\r\nHost: browser-https.invalid:443\r\n\r\n")
	br := bufio.NewReader(cHTTP)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil || resp.StatusCode != 200 {
		cHTTP.Close()
		t.Fatalf("dedicated no-auth CONNECT failed: resp=%v err=%v", resp, err)
	}
	const httpMsg = "http-connect-no-auth"
	_, _ = io.WriteString(cHTTP, httpMsg)
	outHTTP := make([]byte, len(httpMsg))
	if _, err := io.ReadFull(br, outHTTP); err != nil {
		cHTTP.Close()
		t.Fatalf("dedicated CONNECT read echo: %v", err)
	}
	cHTTP.Close()
	if string(outHTTP) != httpMsg {
		t.Fatalf("dedicated CONNECT echo mismatch: %q", outHTTP)
	}
	if last := opener.LastCall(); last.NodeID != "node-ded-01" || last.Host != "browser-https.invalid" {
		t.Fatalf("dedicated CONNECT routed wrong: %+v", last)
	}

	// 3. Release port -> listener stops accepting connections.
	if err := gw.ReleaseNodePort("node-ded-01"); err != nil {
		t.Fatalf("ReleaseNodePort: %v", err)
	}
	if cAfter, err := mn.DialContext(context.Background(), "tcp", dedAddr); err == nil {
		cAfter.Close()
		t.Fatalf("expected released dedicated port %d to refuse connections", port)
	}
}

func TestKillSwitchBlocksOfflineAndSeversActiveStreams(t *testing.T) {
	mn := newMemNetwork()
	store, _ := NewChannelStore("")
	store.UpsertNode(protocol.NodeInfo{ID: "node-offline", Status: protocol.NodeStatusOffline})
	store.UpsertNode(protocol.NodeInfo{ID: "node-ks", Status: protocol.NodeStatusOnline, KillSwitch: true})
	store.UpsertNode(protocol.NodeInfo{ID: "node-live", Status: protocol.NodeStatusOnline})

	streamOpened := make(chan struct{}, 1)
	opener := &mockStreamOpener{
		openFunc: func(ctx context.Context, nodeID string, addrType uint8, host string, port uint16, kind uint8) (net.Conn, *protocol.StreamOpenResp, error) {
			cSide, sSide := net.Pipe()
			select {
			case streamOpened <- struct{}{}:
			default:
			}
			go func() {
				defer sSide.Close()
				buf := make([]byte, 128)
				for {
					if _, err := sSide.Read(buf); err != nil {
						return
					}
				}
			}()
			return cSide, &protocol.StreamOpenResp{Status: protocol.StatusOK}, nil
		},
	}

	gw := NewProxyGateway(store, opener, ProxyGatewayConfig{
		UnifiedPort: -1,
		ListenFunc:  mn.Listen,
	})
	if err := gw.Start(context.Background()); err != nil {
		t.Fatalf("gateway Start: %v", err)
	}
	defer gw.Stop()

	proxyAddr := fmt.Sprintf("127.0.0.1:%d", gw.UnifiedPort())

	// 1. Offline node blocked by SOCKS5 (0x04 Host Unreachable) & HTTP (503).
	cOff, repOff, err := dialSOCKS5(t, mn.DialContext, proxyAddr, true, "node-offline", "x", protocol.AddrTypeDomain, "target.com", 443)
	if err != nil {
		t.Fatalf("unexpected transport err: %v", err)
	}
	cOff.Close()
	if repOff != 0x04 {
		t.Fatalf("offline node SOCKS5 reply got 0x%02x want 0x04", repOff)
	}

	cOffHTTP, err := mn.DialContext(context.Background(), "tcp", proxyAddr)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	authOff := base64.StdEncoding.EncodeToString([]byte("node-offline:x"))
	_, _ = fmt.Fprintf(cOffHTTP, "CONNECT target.com:443 HTTP/1.1\r\nHost: target.com:443\r\nProxy-Authorization: Basic %s\r\n\r\n", authOff)
	respOff, err := http.ReadResponse(bufio.NewReader(cOffHTTP), &http.Request{Method: http.MethodConnect})
	cOffHTTP.Close()
	if err != nil || respOff.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("offline node HTTP CONNECT got resp=%v err=%v want 503", respOff, err)
	}

	// 2. Per-node KillSwitch blocks online node.
	cKS, repKS, err := dialSOCKS5(t, mn.DialContext, proxyAddr, true, "node-ks", "x", protocol.AddrTypeDomain, "target.com", 443)
	if err != nil {
		t.Fatalf("unexpected transport err: %v", err)
	}
	cKS.Close()
	if repKS != 0x04 {
		t.Fatalf("per-node kill switch SOCKS5 reply got 0x%02x want 0x04", repKS)
	}

	// Verify opener was NEVER called for blocked attempts (strict zero-fallback).
	if opener.CallCount() != 0 {
		t.Fatalf("expected 0 opener calls on blocked nodes, got %d", opener.CallCount())
	}

	// Verify "blocked" StreamLogEntry recorded.
	blockedLogs := store.GetNodeStreamLogs("node-offline", 10)
	if len(blockedLogs) < 2 || blockedLogs[0].Status != "blocked" {
		t.Fatalf("expected blocked stream logs for node-offline, got %+v", blockedLogs)
	}

	// 3. Open an active stream on node-live, then engage GlobalKillSwitch -> active stream severed immediately!
	liveConn, repLive, err := dialSOCKS5(t, mn.DialContext, proxyAddr, true, "node-live", "x", protocol.AddrTypeDomain, "long-lived.invalid", 443)
	if err != nil || repLive != 0x00 {
		t.Fatalf("live stream dial failed: rep=%d err=%v", repLive, err)
	}
	defer liveConn.Close()
	<-streamOpened

	readDone := make(chan error, 1)
	go func() {
		buf := make([]byte, 32)
		_, rErr := liveConn.Read(buf)
		readDone <- rErr
	}()

	gw.SetGlobalKillSwitch(true)

	select {
	case rErr := <-readDone:
		if rErr == nil {
			t.Fatalf("expected severed active stream read error")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("active stream was not severed promptly by GlobalKillSwitch")
	}

	// Subsequent attempt on node-live is also blocked.
	cPostKS, repPostKS, err := dialSOCKS5(t, mn.DialContext, proxyAddr, true, "node-live", "x", protocol.AddrTypeDomain, "blocked-now.invalid", 443)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	cPostKS.Close()
	if repPostKS != 0x04 {
		t.Fatalf("expected 0x04 after GlobalKillSwitch, got 0x%02x", repPostKS)
	}
}

func TestBuildControlWSURLDefaultsToWSSAndStripsToken(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"relay.example.com:33000", "wss://relay.example.com:33000/ws/control"},
		{"https://relay.example.com:33000", "wss://relay.example.com:33000/ws/control"},
		{"wss://relay.example.com:33000/custom?token=secret&foo=bar", "wss://relay.example.com:33000/custom?foo=bar"},
		{"http://127.0.0.1:8443", "ws://127.0.0.1:8443/ws/control"},
		{"ws://127.0.0.1:8443/ws/control?token=leaked", "ws://127.0.0.1:8443/ws/control"},
	}
	for _, tc := range cases {
		got, err := buildControlWSURL(tc.raw)
		if err != nil {
			t.Fatalf("buildControlWSURL(%q) unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("buildControlWSURL(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
	if _, err := buildControlWSURL("ftp://bad.host:1234"); err == nil {
		t.Fatalf("expected error for unsupported scheme")
	}
}

func TestTunnelClientEndToEndV2HMACWSSAndDynamicPinning(t *testing.T) {
	mn := newMemNetwork()

	// 1. Start mock TLS 1.3 + Yamux Relay Data Plane validating v2 HMAC-SHA256 anti-replay.
	tlsCfg, certFP, err := rmcrypto.ServerTLSConfig("", "")
	if err != nil {
		t.Fatalf("ServerTLSConfig: %v", err)
	}
	rawDataLn, err := mn.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("mem Listen data: %v", err)
	}
	dataLn := tls.NewListener(rawDataLn, tlsCfg)
	defer dataLn.Close()

	const clusterToken = "relay-v2-secret-token"
	replayGuard := rmcrypto.NewReplayGuard(5 * time.Minute)

	go func() {
		for {
			conn, err := dataLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()

				var req protocol.HandshakeReq
				if err := protocol.ReadJSONFrame(c, &req); err != nil {
					return
				}
				if req.Magic != protocol.MagicString || req.Role != protocol.RoleClient {
					_ = protocol.WriteJSONFrame(c, protocol.HandshakeResp{OK: false, Error: "invalid role/magic"})
					return
				}
				if err := replayGuard.CheckAndRecord(req.Nonce); err != nil {
					_ = protocol.WriteJSONFrame(c, protocol.HandshakeResp{OK: false, Error: err.Error()})
					return
				}
				if err := rmcrypto.VerifyHandshakeProof(clusterToken, req.Role, req.Identity(), req.Timestamp, req.Nonce, req.AuthProof, rmcrypto.DefaultMaxClockSkew); err != nil {
					_ = protocol.WriteJSONFrame(c, protocol.HandshakeResp{OK: false, Error: err.Error()})
					return
				}
				_ = protocol.WriteJSONFrame(c, protocol.HandshakeResp{
					OK:              true,
					AssignedID:      req.ClientID,
					RelayID:         "relay-v2-01",
					CertFingerprint: certFP,
					ServerTime:      time.Now().Unix(),
				})

				ymCfg := yamux.DefaultConfig()
				ymCfg.LogOutput = io.Discard
				sess, err := yamux.Server(c, ymCfg)
				if err != nil {
					return
				}
				defer sess.Close()

				for {
					stream, err := sess.AcceptStream()
					if err != nil {
						return
					}
					go func(s net.Conn) {
						defer s.Close()
						openReq, err := protocol.ReadStreamOpenReq(s)
						if err != nil {
							return
						}
						if openReq.Kind == protocol.StreamKindPing {
							_ = protocol.WriteStreamOpenResp(s, &protocol.StreamOpenResp{
								Status:        protocol.StatusOK,
								DialLatencyMs: 14,
							})
							return
						}
						_ = protocol.WriteStreamOpenResp(s, &protocol.StreamOpenResp{
							Status:        protocol.StatusOK,
							DialLatencyMs: 9,
							BoundAddr:     "198.51.100.2:44321",
						})
						_, _ = io.Copy(s, s)
					}(stream)
				}
			}(conn)
		}
	}()

	// 2. Start mock TLS 1.3 WSS Control Plane enforcing Authorization: Bearer ONLY (NO ?token= query).
	rawWSLn, err := mn.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("mem Listen ws: %v", err)
	}
	wsLn := tls.NewListener(rawWSLn, tlsCfg)
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	cmdReceived := make(chan protocol.ControlMessage, 1)
	wsSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/ws/control" {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			// Token MUST NEVER be sent in URL query string!
			if r.URL.Query().Get("token") != "" {
				http.Error(w, "token must not be in query string", http.StatusBadRequest)
				return
			}
			if r.Header.Get("Authorization") != "" || rmcrypto.VerifyControlHTTPHeaders(clusterToken, r.Method, r.URL.Path, r.Header, nil, rmcrypto.DefaultMaxClockSkew) != nil {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			ws, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer ws.Close()

			_ = ws.WriteJSON(protocol.ControlMessage{
				Type: protocol.CtrlMsgSnapshot,
				Nodes: []protocol.NodeInfo{
					{ID: "real-node-1", Name: "Frankfurt Real", Status: protocol.NodeStatusOnline, RTTMs: 42},
				},
			})
			_ = ws.WriteJSON(protocol.ControlMessage{
				Type: protocol.CtrlMsgNodeUpsert,
				Node: &protocol.NodeInfo{
					ID: "real-node-2", Name: "London Real", Status: protocol.NodeStatusOnline, RTTMs: 55,
				},
			})
			_ = ws.WriteJSON(protocol.ControlMessage{
				Type: protocol.CtrlMsgMetricsBatch,
				Metrics: []protocol.NodeMetricsDelta{
					{ID: "real-node-1", Status: protocol.NodeStatusOnline, RTTMs: 39, RxBps: 500000, TxBps: 120000},
				},
			})
			_ = ws.WriteJSON(protocol.ControlMessage{
				Type:   protocol.CtrlMsgNodeRemove,
				NodeID: "real-node-2",
			})

			for {
				var incoming protocol.ControlMessage
				if err := ws.ReadJSON(&incoming); err != nil {
					return
				}
				if incoming.Type == protocol.CtrlMsgCommand {
					select {
					case cmdReceived <- incoming:
					default:
					}
				}
			}
		}),
	}
	go func() { _ = wsSrv.Serve(wsLn) }()
	defer wsSrv.Close()

	// 3. Connect TunnelClient passing bare host:port for ControlAddr (defaults to TLS 1.3 WSS!) + dynamic PinnedSHA256!
	store, _ := NewChannelStore("")
	statusCh := make(chan TunnelStatus, 32)
	snapshotCh := make(chan int, 1)
	upsertCh := make(chan string, 1)
	removeCh := make(chan string, 1)
	metricsCh := make(chan int, 1)

	tc := NewTunnelClient(store, TunnelClientConfig{
		InitialBackoff: 40 * time.Millisecond,
		MaxBackoff:     150 * time.Millisecond,
		DialContext:    mn.DialContext,
	}, TunnelCallbacks{
		OnRelayStatusChange: func(status TunnelStatus) {
			select {
			case statusCh <- status:
			default:
			}
		},
		OnSnapshot: func(nodes []protocol.NodeInfo) {
			select {
			case snapshotCh <- len(nodes):
			default:
			}
		},
		OnNodeUpsert: func(node protocol.NodeInfo) {
			select {
			case upsertCh <- node.ID:
			default:
			}
		},
		OnNodeRemove: func(nodeID string) {
			select {
			case removeCh <- nodeID:
			default:
			}
		},
		OnMetricsBatch: func(metrics []protocol.NodeMetricsDelta) {
			select {
			case metricsCh <- len(metrics):
			default:
			}
		},
	})

	// Pass bare host:port for ControlAddr -> automatically upgrades to wss://<addr>/ws/control!
	if err := tc.Connect(context.Background(), protocol.RelayConnectionConfig{
		TunnelAddr:   dataLn.Addr().String(),
		ControlAddr:  rawWSLn.Addr().String(),
		Token:        clusterToken,
		PinnedSHA256: certFP,
	}); err != nil {
		t.Fatalf("TunnelClient.Connect: %v", err)
	}
	defer tc.Disconnect()

	// Wait for connecting -> connected transitions.
	var sawConnecting, sawConnected bool
	deadline := time.After(5 * time.Second)
	for !sawConnected {
		select {
		case st := <-statusCh:
			if st.ConnectionState == protocol.ConnStateConnecting {
				sawConnecting = true
			}
			if st.ConnectionState == protocol.ConnStateConnected && st.Connected {
				sawConnected = true
				if st.RelayID != "relay-v2-01" || st.CertFingerprint != certFP || st.TLSMode != "pinned" {
					t.Fatalf("unexpected connected TunnelStatus: %+v", st)
				}
			}
		case <-deadline:
			t.Fatalf("timed out waiting for connected state (sawConnecting=%v)", sawConnecting)
		}
	}
	if !sawConnecting {
		t.Fatalf("expected explicit ConnStateConnecting transition before ConnStateConnected")
	}

	select {
	case count := <-snapshotCh:
		if count != 1 {
			t.Fatalf("snapshot count got %d want 1", count)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for TLS 1.3 WSS control snapshot")
	}

	select {
	case id := <-upsertCh:
		if id != "real-node-2" {
			t.Fatalf("unexpected upsert node %q", id)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for node upsert")
	}

	select {
	case <-metricsCh:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for metrics batch")
	}

	select {
	case id := <-removeCh:
		if id != "real-node-2" {
			t.Fatalf("unexpected removed node %q", id)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for node remove")
	}

	if _, err := store.GetNode("real-node-2"); !errors.Is(err, ErrNodeNotFound) {
		t.Fatalf("expected real-node-2 removed from store, got err=%v", err)
	}

	// Test OpenStream over TLS 1.3 + Yamux.
	stream, resp, err := tc.OpenStream(context.Background(), "real-node-1", protocol.AddrTypeDomain, "echo.example.com", 443, protocol.StreamKindTCP)
	if err != nil {
		t.Fatalf("OpenStream: %v", err)
	}
	if resp.BoundAddr != "198.51.100.2:44321" {
		t.Fatalf("unexpected BoundAddr %q", resp.BoundAddr)
	}
	_, _ = io.WriteString(stream, "yamux-tls13-v2-ok")
	buf := make([]byte, len("yamux-tls13-v2-ok"))
	if _, err := io.ReadFull(stream, buf); err != nil {
		t.Fatalf("read yamux echo: %v", err)
	}
	stream.Close()
	if string(buf) != "yamux-tls13-v2-ok" {
		t.Fatalf("yamux echo mismatch: %q", buf)
	}

	// Test PingNode.
	rtt, err := tc.PingNode(context.Background(), "real-node-1")
	if err != nil || rtt <= 0 {
		t.Fatalf("PingNode failed: rtt=%d err=%v", rtt, err)
	}

	// Test SendControlCommand over TLS 1.3 WSS.
	if err := tc.SendControlCommand("disconnect_node", map[string]any{"nodeId": "real-node-1"}); err != nil {
		t.Fatalf("SendControlCommand: %v", err)
	}
	select {
	case cmd := <-cmdReceived:
		if cmd.Command != "disconnect_node" || cmd.Payload["nodeId"] != "real-node-1" {
			t.Fatalf("unexpected control command: %+v", cmd)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("relay did not receive control command")
	}

	// 4. Test Dynamic TLS Pinning switch: wrong SHA-256 pin MUST fail TLS handshake & surface LastError!
	wrongPin := strings.Repeat("a", 64)
	if err := tc.Connect(context.Background(), protocol.RelayConnectionConfig{
		TunnelAddr:   dataLn.Addr().String(),
		Token:        clusterToken,
		PinnedSHA256: wrongPin,
	}); err != nil {
		t.Fatalf("Connect with wrong pin returned sync error: %v", err)
	}
	pinFailDeadline := time.After(3 * time.Second)
	sawPinMismatch := false
	for !sawPinMismatch {
		select {
		case st := <-statusCh:
			if st.ConnectionState == protocol.ConnStateReconnecting && strings.Contains(st.LastError, "fingerprint mismatch") {
				sawPinMismatch = true
			}
		case <-pinFailDeadline:
			t.Fatalf("expected fingerprint mismatch reconnecting status, current=%+v", tc.Status())
		}
	}

	tc.Disconnect()
	if st := tc.Status(); st.ConnectionState != protocol.ConnStateDisconnected || st.Connected {
		t.Fatalf("expected disconnected status after Disconnect(), got %+v", st)
	}
}

func TestTunnelClientDeadPeerWatchdogAndStreamRetry(t *testing.T) {
	mn := newMemNetwork()
	tlsCfg, certFP, err := rmcrypto.ServerTLSConfig("", "")
	if err != nil {
		t.Fatalf("ServerTLSConfig: %v", err)
	}
	rawLn, err := mn.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("mem Listen: %v", err)
	}
	dataLn := tls.NewListener(rawLn, tlsCfg)
	defer dataLn.Close()

	const tok = "watchdog-tok"
	var acceptCount atomic.Int32
	dropSecond := make(chan struct{}, 1)
	zombieRelease := make(chan struct{})
	defer close(zombieRelease)

	go func() {
		for {
			conn, err := dataLn.Accept()
			if err != nil {
				return
			}
			n := acceptCount.Add(1)
			go func(c net.Conn, attempt int32) {
				defer c.Close()
				var req protocol.HandshakeReq
				if err := protocol.ReadJSONFrame(c, &req); err != nil {
					return
				}
				if err := rmcrypto.VerifyHandshakeProof(tok, req.Role, req.Identity(), req.Timestamp, req.Nonce, req.AuthProof, rmcrypto.DefaultMaxClockSkew); err != nil {
					_ = protocol.WriteJSONFrame(c, protocol.HandshakeResp{OK: false, Error: err.Error()})
					return
				}
				_ = protocol.WriteJSONFrame(c, protocol.HandshakeResp{
					OK:              true,
					RelayID:         fmt.Sprintf("relay-attempt-%d", attempt),
					CertFingerprint: certFP,
					ServerTime:      time.Now().Unix(),
				})

				if attempt == 1 {
					// Simulate a frozen zombie TCP peer: NEVER start Yamux or reply to pings!
					<-zombieRelease
					return
				}

				ymCfg := yamux.DefaultConfig()
				ymCfg.LogOutput = io.Discard
				sess, err := yamux.Server(c, ymCfg)
				if err != nil {
					return
				}
				defer sess.Close()

				if attempt == 2 {
					<-dropSecond
					_ = sess.Close()
					return
				}

				// Attempt 3: healthy server echoing streams!
				for {
					stream, err := sess.AcceptStream()
					if err != nil {
						return
					}
					go func(s net.Conn) {
						defer s.Close()
						if _, err := protocol.ReadStreamOpenReq(s); err != nil {
							return
						}
						_ = protocol.WriteStreamOpenResp(s, &protocol.StreamOpenResp{
							Status:        protocol.StatusOK,
							DialLatencyMs: 5,
							BoundAddr:     "198.51.100.9:12345",
						})
						_, _ = io.Copy(s, s)
					}(stream)
				}
			}(conn, n)
		}
	}()

	store, _ := NewChannelStore("")
	store.UpsertNode(protocol.NodeInfo{ID: "real-reconn-1", Status: protocol.NodeStatusOnline})

	statusCh := make(chan TunnelStatus, 32)
	tc := NewTunnelClient(store, TunnelClientConfig{
		InitialBackoff:  30 * time.Millisecond,
		MaxBackoff:      80 * time.Millisecond,
		PingInterval:    35 * time.Millisecond,
		PingTimeout:     45 * time.Millisecond,
		MaxPingFailures: 2,
		DialContext:     mn.DialContext,
	}, TunnelCallbacks{
		OnRelayStatusChange: func(status TunnelStatus) {
			select {
			case statusCh <- status:
			default:
			}
		},
	})

	if err := tc.Connect(context.Background(), protocol.RelayConnectionConfig{
		TunnelAddr:   dataLn.Addr().String(),
		Token:        tok,
		PinnedSHA256: certFP,
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer tc.Disconnect()

	waitForRelayID := func(want string) {
		t.Helper()
		dl := time.After(5 * time.Second)
		for {
			select {
			case st := <-statusCh:
				if st.Connected && st.RelayID == want {
					return
				}
			case <-dl:
				t.Fatalf("timed out waiting for %s (current=%+v)", want, tc.Status())
			}
		}
	}

	// 1. Connect to zombie attempt 1.
	waitForRelayID("relay-attempt-1")

	// 2. Dead-peer watchdog MUST detect 2 ping timeouts, mark nodes offline, and auto-reconnect to attempt 2!
	sawWatchdogDrop := false
	dlDrop := time.After(5 * time.Second)
	for !sawWatchdogDrop {
		select {
		case st := <-statusCh:
			if st.ConnectionState == protocol.ConnStateReconnecting && strings.Contains(st.LastError, "watchdog") {
				sawWatchdogDrop = true
			}
		case <-dlDrop:
			t.Fatalf("dead-peer watchdog did not trigger within timeout (current=%+v)", tc.Status())
		}
	}

	node, err := store.GetNode("real-reconn-1")
	if err != nil || node.Status != protocol.NodeStatusOffline {
		t.Fatalf("expected real-reconn-1 offline on watchdog drop, got %+v err=%v", node, err)
	}

	waitForRelayID("relay-attempt-2")

	// 3. Trigger drop of attempt 2 and immediately invoke OpenStream -> verify OpenStream retries once onto attempt 3!
	dropSecond <- struct{}{}
	time.Sleep(15 * time.Millisecond)

	stream, resp, err := tc.OpenStream(context.Background(), "real-reconn-1", protocol.AddrTypeDomain, "retry.invalid", 443, protocol.StreamKindTCP)
	if err != nil {
		t.Fatalf("expected OpenStream retry across reconnect to succeed, got err=%v", err)
	}
	if resp.BoundAddr != "198.51.100.9:12345" {
		t.Fatalf("unexpected BoundAddr after stream retry: %q", resp.BoundAddr)
	}
	_, _ = io.WriteString(stream, "retry-ok")
	got := make([]byte, len("retry-ok"))
	if _, err := io.ReadFull(stream, got); err != nil {
		t.Fatalf("read retried stream: %v", err)
	}
	stream.Close()
	if string(got) != "retry-ok" {
		t.Fatalf("retried stream echo mismatch: %q", got)
	}
}

func TestEngineV2IntegrationConnectProbeAllAndHTTPSChannelTest(t *testing.T) {
	mn := newMemNetwork()

	// 1. Start mock HTTPS target server (self-signed TLS) over memNetwork.
	targetTLSCfg, _, err := rmcrypto.ServerTLSConfig("", "")
	if err != nil {
		t.Fatalf("target ServerTLSConfig: %v", err)
	}
	rawTargetLn, err := mn.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("target listen: %v", err)
	}
	targetLn := tls.NewListener(rawTargetLn, targetTLSCfg)
	targetSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "203.0.113.77\n")
		}),
	}
	go func() { _ = targetSrv.Serve(targetLn) }()
	defer targetSrv.Close()
	httpsTargetURL := "https://" + rawTargetLn.Addr().String() + "/ip"

	// 2. Start mock v2 Relay Server (TLS 1.3 Data Plane + TLS 1.3 WSS Control Plane) with 35 online nodes.
	relayTLSCfg, relayCertFP, err := rmcrypto.ServerTLSConfig("", "")
	if err != nil {
		t.Fatalf("relay ServerTLSConfig: %v", err)
	}
	rawDataLn, err := mn.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("relay data listen: %v", err)
	}
	dataLn := tls.NewListener(rawDataLn, relayTLSCfg)
	defer dataLn.Close()

	const clusterToken = "engine-v2-secret"
	var (
		inFlightProbes atomic.Int32
		maxInFlight    atomic.Int32
	)
	go func() {
		for {
			conn, err := dataLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				var req protocol.HandshakeReq
				if err := protocol.ReadJSONFrame(c, &req); err != nil {
					return
				}
				if err := rmcrypto.VerifyHandshakeProof(clusterToken, req.Role, req.Identity(), req.Timestamp, req.Nonce, req.AuthProof, rmcrypto.DefaultMaxClockSkew); err != nil {
					_ = protocol.WriteJSONFrame(c, protocol.HandshakeResp{OK: false, Error: err.Error()})
					return
				}
				_ = protocol.WriteJSONFrame(c, protocol.HandshakeResp{
					OK:              true,
					AssignedID:      req.ClientID,
					RelayID:         "relay-eng-v2",
					CertFingerprint: relayCertFP,
					ServerTime:      time.Now().Unix(),
				})
				ymCfg := yamux.DefaultConfig()
				ymCfg.LogOutput = io.Discard
				sess, err := yamux.Server(c, ymCfg)
				if err != nil {
					return
				}
				defer sess.Close()
				for {
					stream, err := sess.AcceptStream()
					if err != nil {
						return
					}
					go func(s net.Conn) {
						defer s.Close()
						openReq, err := protocol.ReadStreamOpenReq(s)
						if err != nil {
							return
						}
						if openReq.Kind == protocol.StreamKindPing {
							cur := inFlightProbes.Add(1)
							for {
								prev := maxInFlight.Load()
								if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
									break
								}
							}
							time.Sleep(15 * time.Millisecond)
							inFlightProbes.Add(-1)
							_ = protocol.WriteStreamOpenResp(s, &protocol.StreamOpenResp{
								Status:        protocol.StatusOK,
								DialLatencyMs: 15,
							})
							return
						}
						// Forward TCP stream to target inside memNetwork!
						dst, err := mn.DialContext(context.Background(), "tcp", net.JoinHostPort(openReq.Host, strconv.Itoa(int(openReq.Port))))
						if err != nil {
							_ = protocol.WriteStreamOpenResp(s, &protocol.StreamOpenResp{
								Status: protocol.StatusErrDialFailed,
								ErrMsg: err.Error(),
							})
							return
						}
						defer dst.Close()
						_ = protocol.WriteStreamOpenResp(s, &protocol.StreamOpenResp{
							Status:        protocol.StatusOK,
							DialLatencyMs: 6,
							BoundAddr:     "203.0.113.77:54321",
						})
						var wg sync.WaitGroup
						wg.Add(2)
						go func() { defer wg.Done(); _, _ = io.Copy(dst, s) }()
						go func() { defer wg.Done(); _, _ = io.Copy(s, dst) }()
						wg.Wait()
					}(stream)
				}
			}(conn)
		}
	}()

	const totalNodes = 35
	initialNodes := make([]protocol.NodeInfo, totalNodes)
	for i := 0; i < totalNodes; i++ {
		initialNodes[i] = protocol.NodeInfo{
			ID:      fmt.Sprintf("node-%02d", i),
			Name:    fmt.Sprintf("Exit #%02d", i),
			Status:  protocol.NodeStatusOnline,
			ExitIP:  "203.0.113.77",
			Country: "JP",
		}
	}

	rawWSLn, err := mn.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("relay ws listen: %v", err)
	}
	wsLn := tls.NewListener(rawWSLn, relayTLSCfg)
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	wsSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" || r.URL.Query().Get("token") != "" || rmcrypto.VerifyControlHTTPHeaders(clusterToken, r.Method, r.URL.Path, r.Header, nil, rmcrypto.DefaultMaxClockSkew) != nil {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			ws, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer ws.Close()
			_ = ws.WriteJSON(protocol.ControlMessage{
				Type:  protocol.CtrlMsgSnapshot,
				Nodes: initialNodes,
			})
			for {
				var m protocol.ControlMessage
				if err := ws.ReadJSON(&m); err != nil {
					return
				}
			}
		}),
	}
	go func() { _ = wsSrv.Serve(wsLn) }()
	defer wsSrv.Close()

	// 3. Boot Engine with NO initial auth token, then call ConnectRelay dynamically!
	engine, err := NewEngine(Config{
		DataDir:            t.TempDir(),
		UnifiedProxyPort:   -1,
		DedicatedPortStart: 25001,
		DedicatedPortEnd:   25500,
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	engine.gateway.cfg.ListenFunc = mn.Listen
	engine.tunnel.cfg.DialContext = mn.DialContext
	engine.tunnel.cfg.InitialBackoff = 40 * time.Millisecond
	engine.httpTestDialContext = mn.DialContext
	engine.httpTestTLSConfig = &tls.Config{InsecureSkipVerify: true}

	snapshotReady := make(chan struct{}, 1)
	connectedReady := make(chan struct{}, 1)
	unsub := engine.SubscribeEvents(func(eventType string, payload any) {
		switch eventType {
		case "snapshot":
			select {
			case snapshotReady <- struct{}{}:
			default:
			}
		case "relay_status":
			if m, ok := payload.(map[string]any); ok && m["connected"] == true {
				select {
				case connectedReady <- struct{}{}:
				default:
				}
			}
		}
	})
	defer unsub()

	if err := engine.Start(context.Background()); err != nil {
		t.Fatalf("engine.Start: %v", err)
	}
	defer engine.Stop()

	relayCfg := protocol.RelayConnectionConfig{
		TunnelAddr:   rawDataLn.Addr().String(),
		ControlAddr:  rawWSLn.Addr().String(),
		Token:        clusterToken,
		PinnedSHA256: relayCertFP,
	}
	if err := engine.ConnectRelay(relayCfg); err != nil {
		t.Fatalf("engine.ConnectRelay: %v", err)
	}

	gotCfg := engine.GetRelayConfig()
	if gotCfg.TunnelAddr != relayCfg.TunnelAddr || gotCfg.ControlAddr != relayCfg.ControlAddr || gotCfg.PinnedSHA256 != relayCertFP {
		t.Fatalf("GetRelayConfig mismatch: %+v", gotCfg)
	}
	// Unified proxy port MUST now enforce the cluster token!
	if engine.Gateway().AuthToken() != clusterToken {
		t.Fatalf("expected unified proxy AuthToken synced to %q, got %q", clusterToken, engine.Gateway().AuthToken())
	}

	select {
	case <-connectedReady:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for engine relay connection")
	}
	select {
	case <-snapshotReady:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for engine node snapshot")
	}

	stats := engine.GetClusterStats(3, 19800)
	if !stats.RelayConnected || stats.ConnectionState != protocol.ConnStateConnected ||
		stats.CertFingerprint != relayCertFP || stats.TLSMode != "pinned" ||
		stats.Version != buildinfo.Version || stats.TotalNodes != totalNodes ||
		stats.OnlineNodes != totalNodes || stats.RunningApps != 3 || stats.ExtensionAPIPort != 19800 {
		t.Fatalf("unexpected v2 ClusterStats: %+v", stats)
	}

	// 4. ProbeAllNodes across 35 online nodes -> bounded concurrency <= 20!
	probed := engine.ProbeAllNodes(context.Background())
	if probed != totalNodes {
		t.Fatalf("ProbeAllNodes got %d want %d", probed, totalNodes)
	}
	if peak := maxInFlight.Load(); peak > probeAllConcurrency {
		t.Fatalf("ProbeAllNodes exceeded concurrency bound %d: peak=%d", probeAllConcurrency, peak)
	}

	// 5. TestChannelHTTP with HTTPS over unified auth-routing port!
	resUnified, err := engine.TestChannelHTTP(context.Background(), "node-00", httpsTargetURL)
	if err != nil {
		t.Fatalf("TestChannelHTTP unified error: %v", err)
	}
	if !resUnified.OK || resUnified.StatusCode != 200 || resUnified.BodyPreview != "203.0.113.77" {
		t.Fatalf("TestChannelHTTP HTTPS unified failed: %+v", resUnified)
	}

	// 6. Allocate dedicated port and verify TestChannelHTTP switches to dedicated port for HTTPS!
	dedPort, err := engine.AllocateNodePort("node-00", 0)
	if err != nil {
		t.Fatalf("AllocateNodePort: %v", err)
	}
	resDed, err := engine.TestChannelHTTP(context.Background(), "node-00", httpsTargetURL)
	if err != nil {
		t.Fatalf("TestChannelHTTP dedicated error: %v", err)
	}
	if !resDed.OK || resDed.StatusCode != 200 || !strings.Contains(resDed.ProxyUsed, fmt.Sprintf(":%d", dedPort)) {
		t.Fatalf("TestChannelHTTP HTTPS dedicated failed: %+v", resDed)
	}

	logs := engine.GetNodeStreamLogs("node-00", 10)
	if len(logs) < 2 {
		t.Fatalf("expected >=2 stream logs on node-00, got %d", len(logs))
	}

	// 7. Disconnect node -> subsequent TestChannelHTTP MUST fail (blocked by kill switch/offline).
	if err := engine.DisconnectNode("node-00"); err != nil {
		t.Fatalf("DisconnectNode: %v", err)
	}
	resBlocked, err := engine.TestChannelHTTP(context.Background(), "node-00", httpsTargetURL)
	if err != nil {
		t.Fatalf("TestChannelHTTP blocked unexpected err: %v", err)
	}
	if resBlocked.OK {
		t.Fatalf("expected blocked HTTPS channel test after DisconnectNode, got %+v", resBlocked)
	}
}

func TestPerChannelBandwidthRateLimiting(t *testing.T) {
	mn := newMemNetwork()
	store, _ := NewChannelStore("")
	// 256 kbps = 32 KB/s (burst cap = 32 KB); transferring 48 KB requires >= ~500ms wait.
	store.UpsertNode(protocol.NodeInfo{
		ID:                 "node-limited",
		Status:             protocol.NodeStatusOnline,
		BandwidthLimitKbps: 256,
	})

	payload := bytes.Repeat([]byte("A"), 48*1024)
	opener := &mockStreamOpener{
		openFunc: func(ctx context.Context, nodeID string, addrType uint8, host string, port uint16, kind uint8) (net.Conn, *protocol.StreamOpenResp, error) {
			cSide, sSide := net.Pipe()
			go func() {
				defer sSide.Close()
				_, _ = sSide.Write(payload)
			}()
			return cSide, &protocol.StreamOpenResp{Status: protocol.StatusOK}, nil
		},
	}

	gw := NewProxyGateway(store, opener, ProxyGatewayConfig{
		UnifiedPort: -1,
		ListenFunc:  mn.Listen,
	})
	if err := gw.Start(context.Background()); err != nil {
		t.Fatalf("gateway Start: %v", err)
	}
	defer gw.Stop()

	proxyAddr := fmt.Sprintf("127.0.0.1:%d", gw.UnifiedPort())
	start := time.Now()
	conn, rep, err := dialSOCKS5(t, mn.DialContext, proxyAddr, true, "node-limited", "x", protocol.AddrTypeDomain, "download.invalid", 443)
	if err != nil || rep != 0x00 {
		t.Fatalf("dialSOCKS5: rep=%d err=%v", rep, err)
	}
	got, err := io.ReadAll(conn)
	conn.Close()
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if len(got) != len(payload) {
		t.Fatalf("download size got %d want %d", len(got), len(payload))
	}
	if elapsed < 250*time.Millisecond {
		t.Fatalf("expected rate limiting delay >= 250ms, completed too fast in %v", elapsed)
	}
}

func BenchmarkChannelStoreApplyMetrics1000Nodes(b *testing.B) {
	store, err := NewChannelStore("")
	if err != nil {
		b.Fatalf("NewChannelStore: %v", err)
	}
	const n = 1000
	deltas := make([]protocol.NodeMetricsDelta, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("bench-node-%04d", i)
		store.UpsertNode(protocol.NodeInfo{
			ID:     id,
			Status: protocol.NodeStatusOnline,
		})
		deltas[i] = protocol.NodeMetricsDelta{
			ID:            id,
			Status:        protocol.NodeStatusOnline,
			RTTMs:         42,
			TxBytes:       102400,
			RxBytes:       204800,
			TxBps:         12000,
			RxBps:         56000,
			ActiveStreams: 4,
			TotalStreams:  100,
			LastHeartbeat: 1700000000000,
		}
	}
	// Warm up sparkline slices to 20 points so steady-state allocations are measured.
	for i := 0; i < MaxSparklinePoints; i++ {
		store.ApplyMetricsBatch(deltas)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store.ApplyMetricsBatch(deltas)
	}
}
