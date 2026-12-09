package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
)

var (
	// ErrPrivateTargetBlocked is returned when anti-SSRF blocks a private/LAN destination.
	ErrPrivateTargetBlocked = errors.New("destination resolves to private or reserved IP address")

	reservedCIDRs []*net.IPNet
)

func init() {
	cidrs := []string{
		"0.0.0.0/8",
		"10.0.0.0/8",
		"100.64.0.0/10",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"172.16.0.0/12",
		"192.0.0.0/24",
		"192.168.0.0/16",
		"198.18.0.0/15",
		"224.0.0.0/4",
		"240.0.0.0/4",
		"::/128",
		"::1/128",
		"fc00::/7",
		"fe80::/10",
		"ff00::/8",
	}
	for _, c := range cidrs {
		_, ipNet, err := net.ParseCIDR(c)
		if err == nil {
			reservedCIDRs = append(reservedCIDRs, ipNet)
		}
	}
}

// IsPrivateOrReservedIP returns true if ip is loopback, RFC1918, link-local, CGNAT, or reserved.
func IsPrivateOrReservedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	for _, cidr := range reservedCIDRs {
		if cidr.Contains(ip) {
			return true
		}
	}
	return false
}

// ResolveAndValidate resolves host on the exit node and enforces anti-SSRF unless allowPrivate is true.
// Returning the resolved IP prevents DNS rebinding TOCTOU between validation and net.Dial.
func ResolveAndValidate(ctx context.Context, host string, allowPrivate bool) (net.IP, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, errors.New("empty destination host")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !allowPrivate && IsPrivateOrReservedIP(ip) {
			return nil, fmt.Errorf("%w: %s", ErrPrivateTargetBlocked, ip.String())
		}
		return ip, nil
	}

	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("remote dns resolve %q: %w", host, err)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("remote dns resolve %q: no records", host)
	}

	// Prefer IPv4 when available for higher compatibility across residential ISPs.
	var chosen net.IP
	for _, ip := range ips {
		if !allowPrivate && IsPrivateOrReservedIP(ip) {
			return nil, fmt.Errorf("%w: %s -> %s", ErrPrivateTargetBlocked, host, ip.String())
		}
		if chosen == nil || (chosen.To4() == nil && ip.To4() != nil) {
			chosen = ip
		}
	}
	return chosen, nil
}
