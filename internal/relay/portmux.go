package relay

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"sync"
	"time"
)

const (
	demuxPeekTimeout      = 5 * time.Second
	demuxHandshakeTimeout = 5 * time.Second
	demuxMaxPending       = 4096
)

// peekedConn replays buffered peek bytes before switching to direct reads
// from the underlying net.Conn (allowing the peek buffer to be garbage-collected).
type peekedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *peekedConn) Read(p []byte) (int, error) {
	if c.r != nil {
		if c.r.Buffered() > 0 {
			return c.r.Read(p)
		}
		c.r = nil
	}
	return c.Conn.Read(p)
}

// chanListener presents a channel of accepted net.Conns as a standard net.Listener.
type chanListener struct {
	addr   net.Addr
	ch     chan net.Conn
	done   chan struct{}
	closed sync.Once
}

func newChanListener(addr net.Addr) *chanListener {
	return &chanListener{
		addr: addr,
		ch:   make(chan net.Conn, 256),
		done: make(chan struct{}),
	}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *chanListener) Close() error {
	l.closed.Do(func() {
		close(l.done)
	})
	return nil
}

func (l *chanListener) Addr() net.Addr {
	return l.addr
}

func (l *chanListener) enqueue(c net.Conn) bool {
	select {
	case <-l.done:
		return false
	default:
	}
	select {
	case l.ch <- c:
		return true
	case <-l.done:
		return false
	}
}

func (l *chanListener) drain() {
	for {
		select {
		case c := <-l.ch:
			if c != nil {
				_ = c.Close()
			}
		default:
			return
		}
	}
}

// isHTTPMethodPrefix returns true if the first 4 bytes of a decrypted stream
// match an HTTP/1.1 request method prefix (GET, POST, HEAD, OPTIONS, PUT, DELETE, PATCH).
func isHTTPMethodPrefix(b []byte) bool {
	if len(b) < 4 {
		return false
	}
	switch {
	case bytes.Equal(b[:4], []byte("GET ")),
		bytes.Equal(b[:4], []byte("POST")),
		bytes.Equal(b[:4], []byte("HEAD")),
		bytes.Equal(b[:4], []byte("PUT ")),
		bytes.Equal(b[:3], []byte("OPT")),
		bytes.Equal(b[:3], []byte("DEL")),
		bytes.Equal(b[:3], []byte("PAT")):
		return true
	default:
		return false
	}
}

// singlePortDemux provides full TLS 1.3 single-port multiplexing for RelayMesh v2:
//   - Raw connections starting with 0x16 (TLS ClientHello) undergo TLS 1.3 server handshake;
//     the first 4 decrypted bytes are then inspected:
//       * HTTP method bytes -> httpLn (100% TLS 1.3 encrypted HTTPS + WSS Control Plane)
//       * All other payloads -> tunnelLn (Yamux Data Plane)
//   - Non-TLS raw connections (first byte != 0x16) are closed immediately unless
//     allowPlainHTTP is explicitly enabled for legacy reverse-proxy termination.
type singlePortDemux struct {
	ctx            context.Context
	cancel         context.CancelFunc
	base           net.Listener
	tlsCfg         *tls.Config
	allowPlainHTTP bool

	tunnelLn   *chanListener
	httpLn     *chanListener
	pendingSem chan struct{}

	wg      sync.WaitGroup
	stopped sync.Once
}

func newSinglePortDemux(parentCtx context.Context, base net.Listener, tlsCfg *tls.Config, allowPlainHTTP bool) *singlePortDemux {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	return &singlePortDemux{
		ctx:            ctx,
		cancel:         cancel,
		base:           base,
		tlsCfg:         tlsCfg,
		allowPlainHTTP: allowPlainHTTP,
		tunnelLn:       newChanListener(base.Addr()),
		httpLn:         newChanListener(base.Addr()),
		pendingSem:     make(chan struct{}, demuxMaxPending),
	}
}

func (d *singlePortDemux) start() {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		defer d.tunnelLn.Close()
		defer d.httpLn.Close()
		for {
			conn, err := d.base.Accept()
			if err != nil {
				if d.ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
					return
				}
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					time.Sleep(10 * time.Millisecond)
					continue
				}
				return
			}

			select {
			case d.pendingSem <- struct{}{}:
				d.wg.Add(1)
				go func(c net.Conn) {
					defer d.wg.Done()
					defer func() { <-d.pendingSem }()
					d.dispatch(c)
				}(conn)
			default:
				// Protect against massive pending-handshake floods.
				_ = conn.Close()
			}
		}
	}()
}

func (d *singlePortDemux) dispatch(conn net.Conn) {
	// Cancel any blocked Peek or TLS handshake immediately on server shutdown.
	stopWatch := context.AfterFunc(d.ctx, func() {
		_ = conn.SetDeadline(time.Now())
		_ = conn.Close()
	})

	_ = conn.SetReadDeadline(time.Now().Add(demuxPeekTimeout))
	rawBr := bufio.NewReaderSize(conn, 512)
	firstByte, err := rawBr.Peek(1)
	_ = conn.SetReadDeadline(time.Time{})
	if err != nil {
		stopWatch()
		_ = conn.Close()
		return
	}

	rawWrapped := &peekedConn{Conn: conn, r: rawBr}

	// Non-TLS connection (first byte != 0x16 TLS Handshake record).
	if firstByte[0] != 0x16 {
		if !d.allowPlainHTTP {
			stopWatch()
			_ = conn.Close()
			return
		}
		if !stopWatch() {
			_ = conn.Close()
			return
		}
		if !d.httpLn.enqueue(rawWrapped) {
			_ = conn.Close()
		}
		return
	}

	// TLS 1.3 handshake on the shared port.
	tlsConn := tls.Server(rawWrapped, d.tlsCfg)
	hsCtx, hsCancel := context.WithTimeout(d.ctx, demuxHandshakeTimeout)
	err = tlsConn.HandshakeContext(hsCtx)
	hsCancel()
	if err != nil {
		stopWatch()
		_ = tlsConn.Close()
		return
	}

	// Peek first 4 bytes of the decrypted TLS stream to distinguish HTTP/WSS vs Yamux tunnel.
	_ = tlsConn.SetReadDeadline(time.Now().Add(demuxPeekTimeout))
	tlsBr := bufio.NewReaderSize(tlsConn, 4096)
	prefix, err := tlsBr.Peek(4)
	_ = tlsConn.SetReadDeadline(time.Time{})
	if err != nil {
		stopWatch()
		_ = tlsConn.Close()
		return
	}

	if !stopWatch() {
		_ = tlsConn.Close()
		return
	}

	decrypted := &peekedConn{Conn: tlsConn, r: tlsBr}
	var target *chanListener
	if isHTTPMethodPrefix(prefix) {
		target = d.httpLn
	} else {
		target = d.tunnelLn
	}
	if !target.enqueue(decrypted) {
		_ = tlsConn.Close()
	}
}

func (d *singlePortDemux) close() {
	d.stopped.Do(func() {
		d.cancel()
		_ = d.base.Close()
		_ = d.tunnelLn.Close()
		_ = d.httpLn.Close()
		d.wg.Wait()
		d.tunnelLn.drain()
		d.httpLn.drain()
	})
}
