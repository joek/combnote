package server

import (
	"net/http"
	"testing"
	"time"
)

func TestHealth(t *testing.T) {
	c := newEnv(t).browser()
	c.expect(http.StatusOK, "GET", "/healthz", nil, nil)
	c.expect(http.StatusOK, "GET", "/readyz", nil, nil)
	c.fails(http.StatusNotFound, "not_found", "GET", "/nothing", nil)
	c.fails(http.StatusMethodNotAllowed, "method_not_allowed", "DELETE", "/healthz", nil)
}

func TestLoginAndLogout(t *testing.T) {
	e := newEnv(t)
	e.browser().fails(http.StatusUnauthorized, "unauthorized", "GET", "/api/v1/me", nil)

	c := e.browser()
	e.provider.claims = M{"sub": "u1", "name": "Anna", "email": "Anna@Example.com", "email_verified": true}
	res := c.expect(http.StatusFound, "GET", "/auth/login?returnTo=/hives", nil, nil)
	if got := res.Header.Get("Location"); got != "/hives" {
		t.Errorf("redirected to %q", got)
	}
	for _, cookie := range res.Cookies() {
		if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
			t.Errorf("unsafe cookie: %v", cookie)
		}
	}
	me := c.me()
	if me.User.Name != "Anna" || *me.User.Email != "anna@example.com" || me.SuperAdmin || len(me.Memberships) != 0 {
		t.Errorf("unexpected user: %+v", me)
	}
	if again := e.login("u1", "new@example.com").me(); again.User.Id != me.User.Id || *again.User.Email != "new@example.com" {
		t.Errorf("a second login must update the same user: %+v", again)
	}

	before := *c.http.Jar.Cookies(mustURL(e.url))[0]
	c.expect(http.StatusNoContent, "POST", "/auth/logout", nil, nil)
	c.fails(http.StatusUnauthorized, "unauthorized", "GET", "/api/v1/me", nil)
	c.http.Jar.SetCookies(mustURL(e.url), []*http.Cookie{&before})
	c.fails(http.StatusUnauthorized, "unauthorized", "GET", "/api/v1/me", nil) // the old cookie is dead
}

func TestSessionExpires(t *testing.T) {
	e := newEnv(t)
	c := e.login("u1", "a@example.com")
	c.me()
	e.app.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	c.fails(http.StatusUnauthorized, "unauthorized", "GET", "/api/v1/me", nil)
}

func TestLoginUsesUserInfo(t *testing.T) {
	e := newEnv(t)
	e.provider.claims = M{"sub": "u1"}
	e.provider.userinfo = M{"sub": "u1", "preferred_username": "anna", "email": "a@example.com", "email_verified": "true"}
	c := e.browser()
	c.expect(http.StatusFound, "GET", "/auth/login", nil, nil)
	if me := c.me(); me.User.Name != "anna" || me.User.Email == nil {
		t.Errorf("unexpected user: %+v", me)
	}

	e.provider.userinfo["sub"] = "someone-else"
	e.browser().fails(http.StatusBadRequest, "login_failed", "GET", "/auth/login", nil)
}

func TestLoginRejectsForgery(t *testing.T) {
	e := newEnv(t)
	e.provider.claims = M{"sub": "u1", "name": "A", "email": "a@example.com"}

	// A callback without a login started in this browser.
	e.browser().fails(http.StatusBadRequest, "login_expired", "GET", "/auth/callback?code=x&state=y", nil)

	// A callback with the wrong state.
	c := e.browser()
	c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.expect(http.StatusFound, "GET", "/auth/login", nil, nil)
	c.fails(http.StatusBadRequest, "login_expired", "GET", "/auth/callback?code=x&state=y", nil)

	// An ID token issued for another login.
	e.provider.nonce = "other"
	e.browser().fails(http.StatusBadRequest, "login_failed", "GET", "/auth/login", nil)
	e.provider.nonce = ""

	// An ID token for another client.
	e.provider.claims["aud"] = "other-client"
	e.browser().fails(http.StatusBadRequest, "login_failed", "GET", "/auth/login", nil)
}

func TestReturnToStaysOnSite(t *testing.T) {
	c := newEnv(t).browser()
	for _, target := range []string{"https://evil.example", "//evil.example", "/%5Cevil.example", "/%09/evil.example", "evil"} {
		c.fails(http.StatusBadRequest, "bad_request", "GET", "/auth/login?returnTo="+target, nil)
	}
}

func TestChangesRequireSameOrigin(t *testing.T) {
	e := newEnv(t)
	c := e.login("u1", "a@example.com")
	for _, origin := range []string{"", "null", "https://evil.example"} {
		c.origin = origin
		c.fails(http.StatusForbidden, "wrong_origin", "POST", "/auth/logout", nil)
	}
	c.me() // reading works, and the session still exists
}

func TestProviderOutage(t *testing.T) {
	e := newEnv(t)
	e.provider.Close()
	c := e.browser()
	c.expect(http.StatusOK, "GET", "/readyz", nil, nil)
	c.fails(http.StatusServiceUnavailable, "login_unavailable", "GET", "/auth/login", nil)
}
