package api

import (
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const rateWindow = time.Minute

// rateLimiter counts requests per client in a window shared by all clients.
// shortcut: a client can use two windows' worth around a reset, switch to a token bucket if such bursts matter.
type rateLimiter struct {
	limit int

	mu     sync.Mutex
	resets time.Time
	counts map[netip.Prefix]int
}

// allow counts a request. If the client is over the limit, it returns how long to wait.
func (l *rateLimiter) allow(client netip.Prefix, now time.Time) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.resets) {
		l.resets = now.Add(rateWindow)
		l.counts = map[netip.Prefix]int{}
	}
	if l.counts[client] >= l.limit {
		return l.resets.Sub(now), false
	}
	l.counts[client]++
	return 0, true
}

// clientOf identifies the client by IPv4 address or IPv6 /64 network.
func clientOf(r *http.Request, trusted []netip.Prefix) netip.Prefix {
	var addr netip.Addr
	if remote, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		addr = remote.Addr().Unmap()
	}
	// Each proxy appends the address it saw, so only entries added by trusted
	// proxies are reliable. Read from the right and stop at the first other one.
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && isTrusted(addr, trusted); i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		addr = hop.Unmap().WithZone("")
	}
	bits := 64
	if addr.Is4() {
		bits = 32
	}
	// An unparsable address yields the zero Prefix, which is limited like any client.
	client, _ := addr.WithZone("").Prefix(bits)
	return client
}

func isTrusted(addr netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}
