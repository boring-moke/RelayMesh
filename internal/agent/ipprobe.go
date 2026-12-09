package agent

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/relaymesh/relaymesh/pkg/buildinfo"
)

var defaultIPProbeEndpoints = []string{
	"https://api.ipify.org",
	"https://ifconfig.me/ip",
}

// exitIPResolver maintains the agent's current exit IP with non-blocking public IP discovery
// and change notification for live residential PPPoE IP refresh.
type exitIPResolver struct {
	current    atomic.Value // stores string
	override   string
	disabled   bool
	endpoints  []string
	httpClient *http.Client
	changed    chan struct{}
}

func newExitIPResolver(override string, disableProbe bool) *exitIPResolver {
	r := &exitIPResolver{
		override:   strings.TrimSpace(override),
		disabled:   disableProbe,
		endpoints:  defaultIPProbeEndpoints,
		httpClient: &http.Client{Timeout: 2500 * time.Millisecond},
		changed:    make(chan struct{}, 1),
	}
	if r.override != "" {
		r.current.Store(r.override)
	} else {
		r.current.Store(localOutboundIP())
	}
	return r
}

// Enabled reports whether dynamic public IP probing is active.
func (r *exitIPResolver) Enabled() bool {
	return r.override == "" && !r.disabled
}

// Current returns the best currently known exit IP without blocking.
func (r *exitIPResolver) Current() string {
	v, _ := r.current.Load().(string)
	return v
}

// Changed returns a notification channel signaled whenever the probed exit IP changes.
func (r *exitIPResolver) Changed() <-chan struct{} {
	return r.changed
}

// StartAsyncProbe launches a lightweight, bounded, non-blocking background probe
// for the remote public exit IP unless disabled or overridden.
func (r *exitIPResolver) StartAsyncProbe(ctx context.Context) {
	if !r.Enabled() {
		return
	}
	go func() {
		_, _ = r.ProbeNow(ctx)
	}()
}

// ProbeNow performs a single bounded public IP lookup and updates Current() if a valid IP is returned.
// Returns (currentIP, changed).
func (r *exitIPResolver) ProbeNow(ctx context.Context) (string, bool) {
	if !r.Enabled() {
		return r.Current(), false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	ip := r.probeEndpoints(probeCtx)
	if ip == "" {
		return r.Current(), false
	}
	prev := r.Current()
	if ip != prev {
		r.current.Store(ip)
		select {
		case r.changed <- struct{}{}:
		default:
		}
		return ip, true
	}
	return ip, false
}

func (r *exitIPResolver) probeEndpoints(ctx context.Context) string {
	client := r.httpClient
	if client == nil {
		client = &http.Client{Timeout: 2500 * time.Millisecond}
	}
	ua := "RelayMesh-Node/" + buildinfo.Version
	for _, endpoint := range r.endpoints {
		if ctx.Err() != nil {
			return ""
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", ua)

		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 128))
		_ = resp.Body.Close()
		if readErr != nil || resp.StatusCode != http.StatusOK {
			continue
		}
		candidate := strings.TrimSpace(string(body))
		if ip := net.ParseIP(candidate); ip != nil {
			return ip.String()
		}
	}
	return ""
}

// localOutboundIP determines the preferred local outbound interface IP without sending packets.
func localOutboundIP() string {
	conn, err := net.DialTimeout("udp", "1.1.1.1:53", 500*time.Millisecond)
	if err == nil {
		defer conn.Close()
		if udpAddr, ok := conn.LocalAddr().(*net.UDPAddr); ok && udpAddr.IP != nil && !udpAddr.IP.IsUnspecified() {
			return udpAddr.IP.String()
		}
	}

	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP != nil && !ipNet.IP.IsLoopback() {
				if ip4 := ipNet.IP.To4(); ip4 != nil {
					return ip4.String()
				}
			}
		}
	}
	return "127.0.0.1"
}
