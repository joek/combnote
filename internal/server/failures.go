package server

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	failureWindow = time.Minute
	maxFailures   = 20    // invalid tokens per client and window
	maxClients    = 10000 // remembered per window
)

// failures counts requests with invalid API tokens. Guessing a token is hopeless anyway;
// the limit makes attempts visible in the log and tells broken clients to slow down.
// It must never refuse a valid token, because clients behind a proxy that does not
// forward addresses look the same.
type failures struct {
	mu      sync.Mutex
	since   time.Time
	clients map[string]int
}

// add records a failure and returns how long the client should wait, or 0 if it has not
// reached the limit.
func (f *failures) add(ctx context.Context, client string, now time.Time) time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.clients == nil || now.Sub(f.since) >= failureWindow {
		f.since, f.clients = now, map[string]int{}
	}
	if _, known := f.clients[client]; !known && len(f.clients) >= maxClients {
		client = "others"
	}
	f.clients[client]++
	n := f.clients[client]
	if n <= maxFailures {
		return 0
	}
	if n == maxFailures+1 {
		slog.WarnContext(ctx, "too many invalid API tokens", "client", client)
	}
	return f.since.Add(failureWindow).Sub(now)
}

// clientAddress returns the address of the client, for IPv6 only the network. A reverse
// proxy is trusted to name it if it connects from a private address, as it does on the
// same machine, in Docker or in the home network.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	if address = address.Unmap(); address.IsLoopback() || address.IsPrivate() {
		// Clients can send this header themselves; only the last entry is from the proxy.
		if values := r.Header.Values("X-Forwarded-For"); len(values) > 0 {
			entries := strings.Split(values[len(values)-1], ",")
			if forwarded, err := netip.ParseAddr(strings.TrimSpace(entries[len(entries)-1])); err == nil {
				address = forwarded.Unmap()
			}
		}
	}
	if address.Is6() {
		if network, err := address.WithZone("").Prefix(64); err == nil {
			return network.String()
		}
	}
	return address.String()
}
