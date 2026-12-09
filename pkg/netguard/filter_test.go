package netguard

import (
	"context"
	"net"
	"testing"
)

func TestIsPrivateOrReservedIP(t *testing.T) {
	cases := []struct {
		ip      string
		private bool
	}{
		{"127.0.0.1", true},
		{"10.0.0.5", true},
		{"172.16.1.1", true},
		{"192.168.1.100", true},
		{"100.64.0.1", true},
		{"169.254.10.20", true},
		{"::1", true},
		{"fc00::1", true},
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"203.0.113.5", false},
	}
	for _, tc := range cases {
		got := IsPrivateOrReservedIP(net.ParseIP(tc.ip))
		if got != tc.private {
			t.Errorf("ip %s: got %v want %v", tc.ip, got, tc.private)
		}
	}
}

func TestResolveAndValidatePrivateBlock(t *testing.T) {
	ctx := context.Background()
	if _, err := ResolveAndValidate(ctx, "127.0.0.1", false); err == nil {
		t.Fatal("expected 127.0.0.1 to be blocked when allowPrivate=false")
	}
	ip, err := ResolveAndValidate(ctx, "127.0.0.1", true)
	if err != nil || !ip.Equal(net.ParseIP("127.0.0.1")) {
		t.Fatalf("expected 127.0.0.1 allowed when allowPrivate=true, got %v %v", ip, err)
	}
}
