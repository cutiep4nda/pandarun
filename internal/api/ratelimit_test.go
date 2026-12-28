package api

import (
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestRateLimiterWindow(t *testing.T) {
	l := &rateLimiter{limit: 1}
	client := netip.MustParsePrefix("192.0.2.1/32")
	now := time.Now()
	if _, ok := l.allow(client, now); !ok {
		t.Error("first request rejected")
	}
	if wait, ok := l.allow(client, now.Add(20*time.Second)); ok || wait != 40*time.Second {
		t.Errorf("got %s, %v; want 40s, false", wait, ok)
	}
	if _, ok := l.allow(client, now.Add(time.Minute)); !ok {
		t.Error("request in the next window rejected")
	}
}

func TestClientOf(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("10.0.0.0/8")}
	tests := []struct {
		name, remote string
		forwarded    []string
		want         string
	}{
		{"direct", "192.0.2.1:5", nil, "192.0.2.1/32"},
		{"untrusted header", "192.0.2.1:5", []string{"203.0.113.9"}, "192.0.2.1/32"},
		{"proxy", "127.0.0.1:5", []string{"203.0.113.9"}, "203.0.113.9/32"},
		{"proxy without header", "127.0.0.1:5", nil, "127.0.0.1/32"},
		{"spoofed entry", "127.0.0.1:5", []string{"1.1.1.1, 203.0.113.9"}, "203.0.113.9/32"},
		{"proxy chain", "127.0.0.1:5", []string{"1.1.1.1, 203.0.113.9", "10.1.2.3"}, "203.0.113.9/32"},
		{"garbage", "127.0.0.1:5", []string{"203.0.113.9, nonsense"}, "127.0.0.1/32"},
		{"IPv6 network", "[2001:db8:1:2:3:4:5:6]:5", nil, "2001:db8:1:2::/64"},
		{"mapped IPv4", "[::ffff:127.0.0.1]:5", []string{"::ffff:203.0.113.9"}, "203.0.113.9/32"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tt.remote
			for _, v := range tt.forwarded {
				r.Header.Add("X-Forwarded-For", v)
			}
			if got := clientOf(r, trusted).String(); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
