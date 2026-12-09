package relay

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/yamux"

	"github.com/relaymesh/relaymesh/pkg/crypto"
	"github.com/relaymesh/relaymesh/pkg/protocol"
)

// Config defines Relay Server runtime settings.
type Config struct {
	RelayID           string
	TunnelListenAddr  string
	ControlListenAddr string
	AuthToken         string
	CertFile          string
	KeyFile           string
	DataDir           string
	CertCN            string
	AllowPlainHTTP    bool
	MetricsInterval   time.Duration
	MaxNodes          int
}

// Server orchestrates the Relay Cluster's TLS 1.3 Data Plane and TLS 1.3 HTTPS/WSS Control Plane.
type Server struct {
	cfg         Config
	tlsCfg      *tls.Config
	certFP      string
	ctrl        *Controller
	replayGuard *crypto.ReplayGuard
	authGuard   *AuthGuard

	pingInterval    time.Duration
	pingTimeout     time.Duration
	maxPingFailures int

	mu          sync.RWMutex
	started     bool
	tunnelAddr  string
	controlAddr string
	tunnelLn    net.Listener
	controlLn   net.Listener
	demux       *singlePortDemux
	httpSrv     *http.Server
	cancel      context.CancelFunc

	clientMu       sync.Mutex
	clientSessions map[*yamux.Session]struct{}

	stopOnce sync.Once
	wg       sync.WaitGroup
}

// NewServer validates configuration, loads or persists the TLS 1.3 server identity,
// initializes anti-replay & brute-force guards, and prepares the Controller.
func NewServer(cfg Config) (*Server, error) {
	if strings.TrimSpace(cfg.RelayID) == "" {
		cfg.RelayID = "relay-" + uuid.NewString()[:8]
	}
	if strings.TrimSpace(cfg.TunnelListenAddr) == "" {
		cfg.TunnelListenAddr = ":33000"
	}
	if strings.TrimSpace(cfg.ControlListenAddr) == "" {
		cfg.ControlListenAddr = cfg.TunnelListenAddr
	}
	if strings.TrimSpace(cfg.AuthToken) == "" {
		cfg.AuthToken = loadOrPersistClusterSecret(cfg.DataDir)
	}
	if cfg.MetricsInterval <= 0 {
		cfg.MetricsInterval = time.Second
	}
	if cfg.MaxNodes < 0 {
		cfg.MaxNodes = 0
	}

	tlsCfg, fp, err := crypto.LoadOrCreateServerTLS(cfg.CertFile, cfg.KeyFile, cfg.DataDir, cfg.CertCN)
	if err != nil {
		return nil, fmt.Errorf("init relay tls config: %w", err)
	}

	replayGuard := crypto.NewReplayGuard(5 * time.Minute)
	authGuard := NewAuthGuard(8, 5*time.Minute, 5*time.Minute)

	s := &Server{
		cfg:             cfg,
		tlsCfg:          tlsCfg,
		certFP:          fp,
		replayGuard:     replayGuard,
		authGuard:       authGuard,
		pingInterval:    agentPingInterval,
		pingTimeout:     agentPingTimeout,
		maxPingFailures: agentMaxPingFailures,
		tunnelAddr:      cfg.TunnelListenAddr,
		controlAddr:     cfg.ControlListenAddr,
		clientSessions:  make(map[*yamux.Session]struct{}),
	}

	s.ctrl = NewController(ControllerOptions{
		RelayID:            cfg.RelayID,
		AuthToken:          cfg.AuthToken,
		MaxNodes:           cfg.MaxNodes,
		DataDir:            cfg.DataDir,
		AuthGuard:          authGuard,
		ReplayGuard:        replayGuard,
		TunnelAddrFn:       s.TunnelAddr,
		ControlAddrFn:      s.ControlAddr,
		CertFingerprintFn:  s.CertFingerprint,
		ProbeNodeFn:        s.probeNode,
		OnCatalogUpdatedFn: s.broadcastCatalogToAgents,
	})

	return s, nil
}

func loadOrPersistClusterSecret(dataDir string) string {
	if strings.TrimSpace(dataDir) != "" {
		secretPath := filepath.Join(dataDir, "cluster.secret")
		if raw, err := os.ReadFile(secretPath); err == nil {
			if tok := strings.TrimSpace(string(raw)); len(tok) >= 24 {
				return tok
			}
		}
		tok := "rm_sec_" + crypto.GenerateRandomToken(32)
		_ = os.MkdirAll(dataDir, 0o700)
		_ = os.WriteFile(secretPath, []byte(tok+"\n"), 0o600)
		return tok
	}
	return "rm_sec_" + crypto.GenerateRandomToken(32)
}

// Start binds the TLS 1.3 data-plane listener and HTTPS/WSS control-plane listener
// (or shares a single TLS 1.3 multiplexed port when TunnelListenAddr == ControlListenAddr),
// starts background loops, and returns once ready to accept connections.
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return errors.New("relay server already started")
	}

	rawTunnelLn, err := net.Listen("tcp", s.cfg.TunnelListenAddr)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("listen tunnel %s: %w", s.cfg.TunnelListenAddr, err)
	}

	var baseTunnelLn net.Listener = rawTunnelLn
	if tcpLn, ok := rawTunnelLn.(*net.TCPListener); ok {
		baseTunnelLn = tcpKeepAliveListener{TCPListener: tcpLn}
	}

	runCtx, cancel := context.WithCancel(ctx)

	var (
		tunnelLn  net.Listener
		controlLn net.Listener
		demux     *singlePortDemux
	)

	isSinglePort := s.cfg.ControlListenAddr == s.cfg.TunnelListenAddr ||
		strings.EqualFold(strings.TrimSpace(s.cfg.ControlListenAddr), "same")

	if isSinglePort {
		// Full TLS 1.3 single-port multiplexing: HTTPS + WSS + Yamux share one encrypted TCP port.
		demux = newSinglePortDemux(runCtx, baseTunnelLn, s.tlsCfg, s.cfg.AllowPlainHTTP)
		demux.start()
		tunnelLn = demux.tunnelLn
		controlLn = demux.httpLn
	} else {
		tunnelLn = tls.NewListener(baseTunnelLn, s.tlsCfg)
		rawControlLn, err := net.Listen("tcp", s.cfg.ControlListenAddr)
		if err != nil {
			_ = tunnelLn.Close()
			cancel()
			s.mu.Unlock()
			return fmt.Errorf("listen control %s: %w", s.cfg.ControlListenAddr, err)
		}
		var baseControlLn net.Listener = rawControlLn
		if tcpLn, ok := rawControlLn.(*net.TCPListener); ok {
			baseControlLn = tcpKeepAliveListener{TCPListener: tcpLn}
		}
		if s.cfg.AllowPlainHTTP {
			controlLn = baseControlLn
		} else {
			controlLn = tls.NewListener(baseControlLn, s.tlsCfg)
		}
	}

	httpSrv := &http.Server{
		Handler:           s.ctrl.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	s.started = true
	s.tunnelLn = tunnelLn
	s.controlLn = controlLn
	s.demux = demux
	s.tunnelAddr = rawTunnelLn.Addr().String()
	s.controlAddr = controlLn.Addr().String()
	s.httpSrv = httpSrv
	s.cancel = cancel
	s.mu.Unlock()

	s.wg.Add(4)
	go s.serveTunnel(runCtx, tunnelLn)

	go func() {
		defer s.wg.Done()
		if err := httpSrv.Serve(controlLn); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			_ = err
		}
	}()

	go func() {
		defer s.wg.Done()
		s.ctrl.RunMetricsLoop(runCtx, s.cfg.MetricsInterval)
	}()

	go func() {
		defer s.wg.Done()
		<-runCtx.Done()
		s.shutdownResources()
	}()

	return nil
}

func (s *Server) shutdownResources() {
	s.stopOnce.Do(func() {
		s.mu.RLock()
		cancel := s.cancel
		tunnelLn := s.tunnelLn
		controlLn := s.controlLn
		demux := s.demux
		httpSrv := s.httpSrv
		s.mu.RUnlock()

		if cancel != nil {
			cancel()
		}
		if demux != nil {
			demux.close()
		}
		if tunnelLn != nil {
			_ = tunnelLn.Close()
		}

		// Close all active agent and client Yamux sessions so stream handlers unblock immediately.
		s.ctrl.CloseAllAgents()
		s.closeAllClientSessions()

		// Close hijacked WebSocket subscribers before shutting down HTTP server.
		s.ctrl.Close()

		if httpSrv != nil {
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer shutdownCancel()
			_ = httpSrv.Shutdown(shutdownCtx)
		}
		if controlLn != nil {
			_ = controlLn.Close()
		}
	})
}

// Stop gracefully shuts down all listeners, active tunnels, WebSocket subscribers, and background loops.
func (s *Server) Stop() error {
	s.shutdownResources()
	s.wg.Wait()
	return nil
}

// TunnelAddr returns the bound host:port of the TLS 1.3 data-plane listener.
func (s *Server) TunnelAddr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tunnelAddr
}

// ControlAddr returns the bound host:port of the HTTPS/WSS control-plane listener.
func (s *Server) ControlAddr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.controlAddr
}

// CertFingerprint returns the lowercase hex SHA-256 fingerprint of the server TLS certificate.
func (s *Server) CertFingerprint() string {
	return s.certFP
}

// AuthToken returns the cluster authentication token configured on the server.
func (s *Server) AuthToken() string {
	return s.cfg.AuthToken
}

// RelayID returns the unique identifier of this relay instance.
func (s *Server) RelayID() string {
	return s.cfg.RelayID
}

// AuthGuard returns the server's per-IP brute-force protection guard.
func (s *Server) AuthGuard() *AuthGuard {
	return s.authGuard
}

// SnapshotNodes returns a thread-safe snapshot of all currently online remote exit agents.
func (s *Server) SnapshotNodes() []protocol.NodeInfo {
	return s.ctrl.SnapshotNodes()
}

// ClusterStats returns aggregate telemetry across all online nodes.
func (s *Server) ClusterStats() protocol.ClusterStats {
	return s.ctrl.ClusterStats()
}

// DisconnectNode forcibly closes a connected exit agent session by NodeID.
func (s *Server) DisconnectNode(nodeID string) error {
	return s.ctrl.DisconnectNode(nodeID)
}

func (s *Server) trackClientSession(sess *yamux.Session) {
	s.clientMu.Lock()
	s.clientSessions[sess] = struct{}{}
	s.clientMu.Unlock()
}

func (s *Server) untrackClientSession(sess *yamux.Session) {
	s.clientMu.Lock()
	delete(s.clientSessions, sess)
	s.clientMu.Unlock()
}

func (s *Server) closeAllClientSessions() {
	s.clientMu.Lock()
	sessions := make([]*yamux.Session, 0, len(s.clientSessions))
	for sess := range s.clientSessions {
		sessions = append(sessions, sess)
		delete(s.clientSessions, sess)
	}
	s.clientMu.Unlock()

	for _, sess := range sessions {
		_ = sess.Close()
	}
}
