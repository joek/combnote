package server

import (
	"bytes"
	"image"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/joek/combnote/internal/api"
)

func TestLogoutAtProvider(t *testing.T) {
	e := newEnv(t)
	var result api.LogoutResult
	e.login("u1", "a@example.com").expect(http.StatusOK, "POST", "/auth/logout", nil, &result)
	if result.ProviderLogoutUrl == nil {
		t.Fatal("no address")
	}
	got, err := url.Parse(*result.ProviderLogoutUrl)
	if err != nil {
		t.Fatal(err)
	}
	if q := got.Query(); got.Path != "/logout" || q.Get("client_id") != "client" || q.Get("post_logout_redirect_uri") != e.url+"/" {
		t.Errorf("got %s", got)
	}

	e.app.config.OIDCLogout = false
	result = api.LogoutResult{}
	e.login("u1", "a@example.com").expect(http.StatusOK, "POST", "/auth/logout", nil, &result)
	if result.ProviderLogoutUrl != nil {
		t.Errorf("turned off, but got %s", *result.ProviderLogoutUrl)
	}
}

func TestDisplayName(t *testing.T) {
	e := newEnv(t)
	path, c := e.tenant("T", "anna")
	var me api.Me
	c.expect(http.StatusOK, "PUT", "/api/v1/me", M{"displayName": " Anna B. "}, &me)
	if me.User.Name != "Anna B." || *me.DisplayName != "Anna B." || me.LoginName != "Name of anna" || len(me.Memberships) != 1 {
		t.Errorf("unexpected user: %+v", me)
	}
	var members []api.Member
	c.expect(http.StatusOK, "GET", path+"/members", nil, &members)
	if members[0].User.Name != "Anna B." {
		t.Errorf("other members see %q", members[0].User.Name)
	}
	if me = e.login("anna", "anna@example.com").me(); me.User.Name != "Anna B." {
		t.Errorf("a login must keep the chosen name, got %q", me.User.Name)
	}
	c.fails(http.StatusUnprocessableEntity, "invalid", "PUT", "/api/v1/me", M{"displayName": "  "})
	c.expect(http.StatusOK, "PUT", "/api/v1/me", M{}, nil)
	if me = c.me(); me.User.Name != "Name of anna" || me.DisplayName != nil {
		t.Errorf("the name was not reset: %+v", me)
	}

	var token api.ApiTokenCreated
	c.expect(http.StatusCreated, "POST", path+"/api-tokens", M{"name": "x", "role": "owner"}, &token)
	e.script(token.Secret).fails(http.StatusForbidden, "session_required", "PUT", "/api/v1/me", M{})
}

func TestAvatar(t *testing.T) {
	const path = "/api/v1/me/avatar"
	e := newEnv(t)
	c, other := e.login("u1", "a@example.com"), e.login("u2", "b@example.com")
	c.fails(http.StatusNotFound, "not_found", "GET", path, nil)
	c.expect(http.StatusNoContent, "DELETE", path, nil, nil)

	for _, shade := range []uint8{50, 200} { // the second replaces the first
		if status, _, body := c.send("PUT", path, testImage(t, shade)); status != http.StatusOK {
			t.Fatalf("got %d: %s", status, body)
		}
	}
	tag := *c.me().Avatar
	status, header, body := c.send("GET", path, nil)
	if status != http.StatusOK || header.Get("Content-Type") != "image/jpeg" || header.Get("ETag") != `"`+tag+`"` {
		t.Fatalf("got %d %v", status, header)
	}
	if config, _, err := image.DecodeConfig(bytes.NewReader(body)); err != nil || config.Width != 480 || config.Height != 240 {
		t.Errorf("stored %dx%d, %v", config.Width, config.Height, err)
	}
	if status, _, _ := c.send("GET", path, nil, "If-None-Match", `"`+tag+`"`); status != http.StatusNotModified {
		t.Errorf("an unchanged image is sent again: %d", status)
	}
	other.fails(http.StatusNotFound, "not_found", "GET", path, nil)

	if status, _, _ := c.send("PUT", path, []byte("text")); status != http.StatusUnsupportedMediaType {
		t.Errorf("text as image: got %d", status)
	}
	if *c.me().Avatar != tag {
		t.Error("a refused image must not change the profile")
	}

	c.expect(http.StatusNoContent, "DELETE", path, nil, nil)
	if c.me().Avatar != nil {
		t.Error("still has an image")
	}
	if files, _ := os.ReadDir(filepath.Join(e.blobs, "avatars")); len(files) != 0 {
		t.Error("the file was not deleted")
	}
}
