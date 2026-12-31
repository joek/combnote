package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTooManyInvalidTokens(t *testing.T) {
	e := newEnv(t)
	start := time.Now()
	e.app.now = func() time.Time { return start }
	tenant, owner := e.tenant("Bees", "olga")
	valid := e.script(owner.newToken(tenant, M{"name": "Scale", "role": "viewer"}))
	status := func(path, forwarded string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("POST", e.url+path, strings.NewReader("{}"))
		if path != "/mcp" {
			req.Method = "GET"
		}
		req.Header.Set("Authorization", "Bearer cn_wrong")
		if forwarded != "" {
			req.Header.Set("X-Forwarded-For", forwarded)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode, res.Header.Get("Retry-After")
	}
	for i := range maxFailures {
		path := []string{"/mcp", tenant}[i%2] // both count together
		if got, _ := status(path, "198.51.100.7"); got != http.StatusUnauthorized {
			t.Fatalf("attempt %d: got %d", i, got)
		}
	}
	for _, path := range []string{"/mcp", tenant} {
		// The client cannot escape by adding an address of its own.
		if got, wait := status(path, "203.0.113.1, 198.51.100.7"); got != http.StatusTooManyRequests || wait != "60" {
			t.Errorf("%s: got %d, wait %q", path, got, wait)
		}
	}
	if got, _ := status(tenant, "198.51.100.8"); got != http.StatusUnauthorized {
		t.Errorf("another client: got %d", got)
	}
	for range maxFailures + 1 {
		status(tenant, "")
	}
	if got, _ := status(tenant, ""); got != http.StatusTooManyRequests {
		t.Errorf("without a proxy: got %d", got)
	}
	valid.expect(http.StatusOK, "GET", tenant, nil, nil) // from the same address
	e.app.now = func() time.Time { return start.Add(failureWindow) }
	if got, _ := status(tenant, "198.51.100.7"); got != http.StatusUnauthorized {
		t.Errorf("after the window: got %d", got)
	}
}

func TestFailuresAreBounded(t *testing.T) {
	var f failures
	now := time.Now()
	for i := range maxClients + 100 {
		f.add(t.Context(), fmt.Sprint(i), now)
	}
	if len(f.clients) > maxClients+1 {
		t.Errorf("remembers %d clients", len(f.clients))
	}
}

func TestClientAddress(t *testing.T) {
	for _, test := range []struct{ remote, forwarded, want string }{
		{"198.51.100.7:1234", "", "198.51.100.7"},
		{"198.51.100.7:1234", "203.0.113.1", "198.51.100.7"}, // not from a proxy
		{"127.0.0.1:1234", "203.0.113.1", "203.0.113.1"},
		{"172.18.0.1:1234", "10.0.0.1, 203.0.113.1", "203.0.113.1"},
		{"127.0.0.1:1234", "nonsense", "127.0.0.1"},
		{"[::1]:1234", "2001:db8:1:2:3::4", "2001:db8:1:2::/64"},
		{"[::ffff:198.51.100.7]:1234", "", "198.51.100.7"},
		{"@", "", "unknown"},
	} {
		r := &http.Request{RemoteAddr: test.remote, Header: http.Header{}}
		if test.forwarded != "" {
			r.Header.Set("X-Forwarded-For", test.forwarded)
		}
		if got := clientAddress(r); got != test.want {
			t.Errorf("%+v: got %s", test, got)
		}
	}
}
