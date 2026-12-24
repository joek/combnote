package server

import (
	"net/http"
	"testing"
)

func TestAPIDocs(t *testing.T) {
	e := newEnv(t)
	c := e.browser()
	if got := c.expect(http.StatusTemporaryRedirect, "GET", "/api/docs", nil, nil).Header.Get("Location"); got != "/api/docs/" {
		t.Errorf("redirected to %q", got)
	}
	if c.expect(http.StatusOK, "GET", "/api/docs/", nil, nil).Header.Get("Content-Security-Policy") == "" {
		t.Error("the page has no content security policy")
	}
	c.expect(http.StatusOK, "GET", "/api/docs/swagger-ui/swagger-ui-bundle.js", nil, nil)
	var spec struct {
		Paths   map[string]any
		Servers []struct{ URL string }
	}
	c.expect(http.StatusOK, "GET", "/api/docs/openapi.json", nil, &spec)
	if spec.Paths["/api/v1/me"] == nil || len(spec.Servers) != 1 || spec.Servers[0].URL != "/" {
		t.Error("the spec is incomplete")
	}

	e.app.config.APIDocs = false
	handler, err := e.app.Handler()
	if err != nil {
		t.Fatal(err)
	}
	e.handler = handler
	c.fails(http.StatusNotFound, "not_found", "GET", "/api/docs/", nil)
}
