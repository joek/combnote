package server

import (
	"net/http"
	"testing"
	"testing/fstest"
)

func TestWebApp(t *testing.T) {
	e := newEnv(t)
	c := e.browser()
	c.fails(http.StatusNotFound, "not_found", "GET", "/", nil) // a build without the app

	e.app.app = fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}
	handler, err := e.app.Handler()
	if err != nil {
		t.Fatal(err)
	}
	e.handler = handler
	for _, path := range []string{"/", "/settings", "/t/0190/hives", "/apiaries"} {
		if got := c.expect(http.StatusOK, "GET", path, nil, nil).Header.Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Errorf("%s: got %s", path, got)
		}
	}
	// Unknown addresses of the API are errors, and the app does not hide its responses.
	c.fails(http.StatusNotFound, "not_found", "GET", "/api/v1/nothing", nil)
	c.fails(http.StatusNotFound, "not_found", "GET", "/api", nil)
	c.fails(http.StatusNotFound, "not_found", "GET", "/auth/nothing", nil)
	c.fails(http.StatusNotFound, "not_found", "POST", "/settings", nil)
	c.fails(http.StatusUnauthorized, "unauthorized", "GET", "/api/v1/me", nil)
	c.expect(http.StatusOK, "GET", "/healthz", nil, nil)
}

func TestLoginErrorsLeadToTheApp(t *testing.T) {
	e := newEnv(t)
	get := func(path string) string {
		req, _ := http.NewRequest("GET", e.url+path, nil)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
		res, err := e.browser().http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.Header.Get("Location")
	}
	if got := get("/auth/callback?code=x&state=y"); got != "/?loginError=login_expired" {
		t.Errorf("redirected to %q", got)
	}
	e.provider.Close()
	if got := get("/auth/login"); got != "/?loginError=login_unavailable" {
		t.Errorf("redirected to %q", got)
	}
}
