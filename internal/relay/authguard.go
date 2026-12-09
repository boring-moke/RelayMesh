package relay

import (
	"net"
	"strings"
	"sync"
	"time"
)

const (
	defaultAuthGuardMaxFailures = 20
	defaultAuthGuardWindow      = 5 * time.Minute
	defaultAuthGuardCooldown    = 60 * time.Second
	defaultAuthGuardMaxEntries  = 16384
)

type authGuardEntry struct {
	failures     []time.Time
	blockedUntil time.Time
	lastSeen     time.Time
}

// AuthGuard provides per-IP brute-force and scanner protection across both the
// TLS tunnel handshake path and HTTP/WebSocket control-plane authentication.
// Failed attempts are tracked in a sliding window; exceeding maxFailures within
// window places the client IP into a cooldown rejection period. Map cardinality
// is strictly bounded so distributed scans cannot exhaust memory.
type AuthGuard struct {
	mu          sync.Mutex
	maxFailures int
	window      time.Duration
	cooldown    time.Duration
	maxEntries  int
	entries     map[string]*authGuardEntry
	nowFn       func() time.Time
}

// NewAuthGuard creates a bounded sliding-window per-IP AuthGuard.
// Non-positive parameters fall back to production defaults (20 failures / 5m -> 60s cooldown).
func NewAuthGuard(maxFailures int, window, cooldown time.Duration) *AuthGuard {
	if maxFailures <= 0 {
		maxFailures = defaultAuthGuardMaxFailures
	}
	if window <= 0 {
		window = defaultAuthGuardWindow
	}
	if cooldown <= 0 {
		cooldown = defaultAuthGuardCooldown
	}
	return &AuthGuard{
		maxFailures: maxFailures,
		window:      window,
		cooldown:    cooldown,
		maxEntries:  defaultAuthGuardMaxEntries,
		entries:     make(map[string]*authGuardEntry, 256),
		nowFn:       time.Now,
	}
}

func (g *AuthGuard) now() time.Time {
	if g.nowFn != nil {
		return g.nowFn()
	}
	return time.Now()
}

// extractClientIP normalizes a host:port or bare IP string into a canonical client IP key.
// IPv4-mapped IPv6 addresses (e.g. ::ffff:192.0.2.1) collapse to their IPv4 form.
func extractClientIP(remoteAddr string) string {
	s := strings.TrimSpace(remoteAddr)
	if s == "" {
		return ""
	}
	host, _, err := net.SplitHostPort(s)
	if err != nil {
		host = s
	}
	host = strings.TrimSpace(host)
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return host
}

// IsBlocked reports whether remoteIP is currently in cooldown rejection.
func (g *AuthGuard) IsBlocked(remoteIP string) bool {
	if g == nil {
		return false
	}
	ip := extractClientIP(remoteIP)
	if ip == "" {
		return false
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	entry, exists := g.entries[ip]
	if !exists {
		return false
	}

	now := g.now()
	if !entry.blockedUntil.IsZero() && now.Before(entry.blockedUntil) {
		return true
	}

	// Clean up fully expired entries lazily on lookup.
	cutoff := now.Add(-g.window)
	if g.pruneEntryFailures(entry, cutoff) == 0 && (entry.blockedUntil.IsZero() || !now.Before(entry.blockedUntil)) {
		delete(g.entries, ip)
	}
	return false
}

// RecordFailure records an authentication failure for remoteIP and returns true
// if the IP is now blocked in cooldown.
func (g *AuthGuard) RecordFailure(remoteIP string) bool {
	if g == nil {
		return false
	}
	ip := extractClientIP(remoteIP)
	if ip == "" {
		return false
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	now := g.now()
	cutoff := now.Add(-g.window)

	entry, exists := g.entries[ip]
	if !exists {
		if len(g.entries) >= g.maxEntries {
			g.evictLocked(now, cutoff)
		}
		entry = &authGuardEntry{
			failures: make([]time.Time, 0, min(g.maxFailures, 8)),
		}
		g.entries[ip] = entry
	}

	entry.lastSeen = now
	if !entry.blockedUntil.IsZero() && now.Before(entry.blockedUntil) {
		return true
	}
	entry.blockedUntil = time.Time{}

	g.pruneEntryFailures(entry, cutoff)
	entry.failures = append(entry.failures, now)

	if len(entry.failures) >= g.maxFailures {
		entry.blockedUntil = now.Add(g.cooldown)
		entry.failures = entry.failures[:0]
		return true
	}
	return false
}

// EntryCount returns the current number of tracked client IPs.
func (g *AuthGuard) EntryCount() int {
	if g == nil {
		return 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.entries)
}

func (g *AuthGuard) pruneEntryFailures(entry *authGuardEntry, cutoff time.Time) int {
	if len(entry.failures) == 0 {
		return 0
	}
	keep := 0
	for _, ts := range entry.failures {
		if ts.After(cutoff) {
			entry.failures[keep] = ts
			keep++
		}
	}
	entry.failures = entry.failures[:keep]
	return keep
}

// evictLocked bounds map cardinality under distributed scanner / DoS floods.
func (g *AuthGuard) evictLocked(now, cutoff time.Time) {
	// Pass 1: drop expired entries.
	for ip, entry := range g.entries {
		blocked := !entry.blockedUntil.IsZero() && now.Before(entry.blockedUntil)
		if !blocked && g.pruneEntryFailures(entry, cutoff) == 0 {
			delete(g.entries, ip)
		}
	}
	if len(g.entries) < g.maxEntries {
		return
	}

	target := g.maxEntries / 2
	if target < 1 {
		target = 1
	}

	// Pass 2: evict unblocked entries first so active bans stay intact.
	for ip, entry := range g.entries {
		if len(g.entries) <= target {
			return
		}
		if entry.blockedUntil.IsZero() || !now.Before(entry.blockedUntil) {
			delete(g.entries, ip)
		}
	}

	// Pass 3: hard cap eviction if table is saturated with banned IPs.
	for ip := range g.entries {
		if len(g.entries) <= target {
			return
		}
		delete(g.entries, ip)
	}
}
