package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/blob"
	"github.com/joek/combnote/internal/config"
	"github.com/joek/combnote/internal/store"
)

type testEnv struct {
	t        *testing.T
	provider *fakeProvider
	app      *Server
	url      string
	handler  http.Handler
	blobs    string // directory
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	e := &testEnv{t: t, provider: newFakeProvider(t)}
	dir := t.TempDir()
	db, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	e.blobs = filepath.Join(dir, "blobs")
	blobs, err := blob.Open(e.blobs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { blobs.Close() })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { e.handler.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	e.url = srv.URL
	e.app = New(config.Config{
		PublicURL: srv.URL, OIDCIssuer: e.provider.URL, OIDCClientID: "client", OIDCClientSecret: "secret",
		SuperAdmins: []string{"admin"}, SessionTTL: time.Hour, APIDocs: true, MCP: true, OIDCLogout: true,
	}, db, blobs, fstest.MapFS{})
	if e.handler, err = e.app.Handler(); err != nil {
		t.Fatal(err)
	}
	return e
}

// client is a browser with its own cookies, or a script with an API token.
type client struct {
	e      *testEnv
	http   *http.Client
	token  string
	origin string
	match  string // If-Match header of the next request
}

func (e *testEnv) browser() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, origin: e.url, http: &http.Client{Jar: jar, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		if strings.HasPrefix(r.URL.String(), e.url) && r.URL.Path != "/auth/callback" {
			return http.ErrUseLastResponse // the tests are not about the frontend
		}
		return nil
	}}}
}

func (e *testEnv) script(token string) *client {
	return &client{e: e, token: token, http: &http.Client{}}
}

// login logs in a new browser. The email address is verified unless empty.
func (e *testEnv) login(subject, email string) *client {
	e.t.Helper()
	e.provider.mu.Lock()
	e.provider.claims = map[string]any{"sub": subject, "name": "Name of " + subject, "email": email, "email_verified": true}
	e.provider.mu.Unlock()
	c := e.browser()
	c.expect(http.StatusFound, "GET", "/auth/login?returnTo=/hives", nil, nil)
	return c
}

// expect sends a request, checks the status and decodes the response into out.
func (c *client) expect(status int, method, path string, body, out any) *http.Response {
	c.e.t.Helper()
	var reader io.Reader
	if s, ok := body.(string); ok {
		reader = strings.NewReader(s)
	} else if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.e.t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.e.url+path, reader)
	if err != nil {
		c.e.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.origin != "" {
		req.Header.Set("Origin", c.origin)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.match != "" {
		req.Header.Set("If-Match", c.match)
		c.match = ""
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode != status {
		c.e.t.Fatalf("%s %s: got %d, want %d: %s", method, path, res.StatusCode, status, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			c.e.t.Fatalf("%s %s: %v: %s", method, path, err, data)
		}
	}
	return res
}

// fails is expect for errors and also checks the error code.
func (c *client) fails(status int, code, method, path string, body any) api.Problem {
	c.e.t.Helper()
	var p api.Problem
	res := c.expect(status, method, path, body, &p)
	if p.Code != code || p.Status != status || res.Header.Get("Content-Type") != "application/problem+json" {
		c.e.t.Fatalf("%s %s: got problem %+v (%s), want code %s", method, path, p, res.Header.Get("Content-Type"), code)
	}
	return p
}

type M = map[string]any

// tenant creates a tenant and returns its path and the logged-in owner.
func (e *testEnv) tenant(name, owner string) (string, *client) {
	e.t.Helper()
	var tenant api.Tenant
	e.login("admin", "admin@example.com").expect(http.StatusCreated, "POST", "/api/v1/admin/tenants", M{"name": name, "ownerEmail": owner + "@example.com"}, &tenant)
	return "/api/v1/tenants/" + tenant.Id.String(), e.login(owner, owner+"@example.com")
}

// member invites and logs in a user.
func (e *testEnv) member(tenant string, owner *client, name string, role api.Role) *client {
	e.t.Helper()
	owner.expect(http.StatusCreated, "POST", tenant+"/invitations", M{"email": name + "@example.com", "role": role}, nil)
	return e.login(name, name+"@example.com")
}

func (c *client) me() api.Me {
	c.e.t.Helper()
	var me api.Me
	c.expect(http.StatusOK, "GET", "/api/v1/me", nil, &me)
	return me
}

// at sets the version that the next request is based on.
func (c *client) at(version string) *client {
	c.match = `"` + version + `"`
	return c
}
