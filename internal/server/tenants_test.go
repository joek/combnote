package server

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/joek/combnote/internal/api"
)

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

func TestSuperAdmin(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("First", "olga")
	e.tenant("Second", "otto")
	admin := e.login("admin", "admin@example.com")

	if me := admin.me(); !me.SuperAdmin || len(me.Memberships) != 0 {
		t.Errorf("unexpected admin: %+v", me)
	}
	admin.fails(http.StatusNotFound, "not_found", "GET", tenant, nil) // no access to the data
	owner.fails(http.StatusForbidden, "forbidden", "GET", "/api/v1/admin/tenants", nil)

	var page api.TenantPage
	admin.expect(http.StatusOK, "GET", "/api/v1/admin/tenants?limit=1", nil, &page)
	if len(page.Items) != 1 || page.Items[0].Name != "First" || page.NextCursor == nil {
		t.Fatalf("unexpected first page: %+v", page)
	}
	next := *page.NextCursor
	page = api.TenantPage{}
	admin.expect(http.StatusOK, "GET", "/api/v1/admin/tenants?limit=1&cursor="+next, nil, &page)
	if len(page.Items) != 1 || page.Items[0].Name != "Second" || page.NextCursor != nil {
		t.Fatalf("unexpected last page: %+v", page)
	}
	admin.fails(http.StatusBadRequest, "bad_request", "GET", "/api/v1/admin/tenants?limit=0", nil)
	admin.fails(http.StatusBadRequest, "bad_cursor", "GET", "/api/v1/admin/tenants?cursor=x", nil)

	admin.expect(http.StatusCreated, "POST", "/api/v1/admin/tenants/"+tenant[len("/api/v1/tenants/"):]+"/owner-invitations", M{"email": "paul@example.com"}, nil)
	if me := e.login("paul", "paul@example.com").me(); len(me.Memberships) != 1 || me.Memberships[0].Role != api.Owner {
		t.Errorf("unexpected second owner: %+v", me)
	}
	admin.fails(http.StatusNotFound, "not_found", "POST", "/api/v1/admin/tenants/00000000-0000-7000-8000-000000000000/owner-invitations", M{"email": "x@example.com"})
}

func TestTenantDetails(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	var got api.Tenant
	owner.expect(http.StatusOK, "PUT", tenant, M{"name": " Bees & Co ", "address": "Street 1", "email": "info@example.com", "registrationNumber": "123"}, &got)
	if got.Name != "Bees & Co" || *got.Address != "Street 1" || *got.RegistrationNumber != "123" || got.Phone != nil {
		t.Errorf("unexpected tenant: %+v", got)
	}
	got = api.Tenant{}
	owner.expect(http.StatusOK, "PUT", tenant, M{"name": "Bees"}, &got)
	if got.Address != nil {
		t.Error("an omitted field must be cleared")
	}
}

func TestValidation(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	p := owner.fails(http.StatusUnprocessableEntity, "invalid", "POST", tenant+"/invitations", M{"email": "nonsense", "role": "king"})
	codes := map[string]string{}
	for _, f := range *p.Errors {
		codes[f.Pointer] = f.Code
	}
	if codes["/email"] != "format" || codes["/role"] != "enum" {
		t.Errorf("unexpected fields: %+v", *p.Errors)
	}
	p = owner.fails(http.StatusUnprocessableEntity, "invalid", "PUT", tenant, M{})
	if (*p.Errors)[0].Pointer != "/name" || (*p.Errors)[0].Code != "required" {
		t.Errorf("unexpected fields: %+v", *p.Errors)
	}
	owner.fails(http.StatusUnprocessableEntity, "invalid", "PUT", tenant, M{"name": "  "})
	owner.fails(http.StatusBadRequest, "bad_request", "PUT", tenant, "{")
	owner.fails(http.StatusNotFound, "not_found", "GET", "/api/v1/tenants/nonsense", nil)
}

func TestRoles(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	viewer := e.member(tenant, owner, "vera", api.Viewer)
	editor := e.member(tenant, owner, "emil", api.Editor)
	_, stranger := e.tenant("Other", "otto")

	for _, c := range []*client{viewer, editor} {
		c.expect(http.StatusOK, "GET", tenant, nil, nil)
		c.expect(http.StatusOK, "GET", tenant+"/members", nil, nil)
		c.fails(http.StatusForbidden, "forbidden", "PUT", tenant, M{"name": "x"})
		c.fails(http.StatusForbidden, "forbidden", "GET", tenant+"/invitations", nil)
		c.fails(http.StatusForbidden, "forbidden", "POST", tenant+"/api-tokens", M{"name": "x", "role": "viewer"})
		c.fails(http.StatusForbidden, "forbidden", "DELETE", tenant+"/members/"+owner.me().User.Id.String(), nil)
	}
	stranger.fails(http.StatusNotFound, "not_found", "GET", tenant, nil)
	stranger.fails(http.StatusNotFound, "not_found", "PUT", tenant, M{}) // before any validation
	e.browser().fails(http.StatusUnauthorized, "unauthorized", "GET", tenant, nil)
}

func TestInvitations(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	invite := func(status int, email string) *http.Response {
		t.Helper()
		return owner.expect(status, "POST", tenant+"/invitations", M{"email": email, "role": "editor"}, nil)
	}
	invite(http.StatusCreated, "Emil@Example.com")
	invite(http.StatusConflict, "emil@example.com")
	invite(http.StatusConflict, "olga@example.com") // already a member

	// An unverified address must not accept the invitation.
	e.provider.claims = M{"sub": "thief", "name": "T", "email": "emil@example.com", "email_verified": false}
	thief := e.browser()
	thief.expect(http.StatusFound, "GET", "/auth/login", nil, nil)
	if len(thief.me().Memberships) != 0 {
		t.Fatal("an unverified address accepted the invitation")
	}
	if me := e.login("emil", "emil@example.com").me(); len(me.Memberships) != 1 || me.Memberships[0].Role != api.Editor {
		t.Fatalf("unexpected memberships: %+v", me.Memberships)
	}

	// A revoked invitation has no effect.
	var revoked api.Invitation
	owner.expect(http.StatusCreated, "POST", tenant+"/invitations", M{"email": "rosa@example.com", "role": "viewer"}, &revoked)
	owner.expect(http.StatusNoContent, "DELETE", tenant+"/invitations/"+revoked.Id.String(), nil, nil)
	owner.fails(http.StatusNotFound, "not_found", "DELETE", tenant+"/invitations/"+revoked.Id.String(), nil)
	if len(e.login("rosa", "rosa@example.com").me().Memberships) != 0 {
		t.Error("a revoked invitation was accepted")
	}
	var open []api.Invitation
	owner.expect(http.StatusOK, "GET", tenant+"/invitations", nil, &open)
	if len(open) != 0 {
		t.Errorf("unexpected open invitations: %+v", open)
	}
}

func TestLastOwnerStays(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	vera := e.member(tenant, owner, "vera", api.Viewer)
	ownerPath := tenant + "/members/" + owner.me().User.Id.String()
	veraPath := tenant + "/members/" + vera.me().User.Id.String()

	owner.fails(http.StatusConflict, "last_owner", "DELETE", ownerPath, nil)
	owner.fails(http.StatusConflict, "last_owner", "PUT", ownerPath, M{"role": "editor"})
	owner.expect(http.StatusOK, "PUT", ownerPath, M{"role": "owner"}, nil)
	owner.expect(http.StatusOK, "PUT", veraPath, M{"role": "owner"}, nil)
	owner.expect(http.StatusOK, "PUT", ownerPath, M{"role": "viewer"}, nil)
	owner.expect(http.StatusNoContent, "DELETE", ownerPath, nil, nil) // members can leave
	owner.fails(http.StatusNotFound, "not_found", "GET", tenant, nil)
	vera.fails(http.StatusConflict, "last_owner", "DELETE", veraPath, nil)
}

func TestApiTokens(t *testing.T) {
	e := newEnv(t)
	tenant, owner := e.tenant("Bees", "olga")
	other, _ := e.tenant("Other", "otto")
	olga := tenant + "/members/" + owner.me().User.Id.String()
	paul := e.member(tenant, owner, "paul", api.Owner)

	create := func(body M) (api.ApiTokenCreated, *client) {
		t.Helper()
		var token api.ApiTokenCreated
		owner.expect(http.StatusCreated, "POST", tenant+"/api-tokens", body, &token)
		return token, e.script(token.Secret)
	}
	token, script := create(M{"name": "Scale", "role": "owner"})
	if me := script.me(); me.SuperAdmin || len(me.Memberships) != 1 || me.Memberships[0].Role != api.Owner {
		t.Errorf("unexpected token user: %+v", me)
	}
	script.expect(http.StatusOK, "PUT", tenant, M{"name": "By script"}, nil) // needs no Origin
	script.fails(http.StatusForbidden, "session_required", "GET", tenant+"/api-tokens", nil)
	script.fails(http.StatusForbidden, "session_required", "POST", tenant+"/invitations", M{"email": "x@example.com", "role": "owner"})
	script.fails(http.StatusNotFound, "not_found", "GET", other, nil)
	e.script("cn_wrong").fails(http.StatusUnauthorized, "unauthorized", "GET", tenant, nil)

	var list []api.ApiToken
	owner.expect(http.StatusOK, "GET", tenant+"/api-tokens", nil, &list)
	if len(list) != 1 || list[0].LastUsedAt == nil {
		t.Errorf("unexpected tokens: %+v", list)
	}

	// The token never has more rights than its role or its creator.
	_, viewer := create(M{"name": "Reader", "role": "viewer"})
	viewer.expect(http.StatusOK, "GET", tenant, nil, nil)
	viewer.fails(http.StatusForbidden, "forbidden", "PUT", tenant, M{"name": "x"})
	paul.expect(http.StatusOK, "PUT", olga, M{"role": "editor"}, nil)
	script.fails(http.StatusForbidden, "forbidden", "PUT", tenant, M{"name": "x"})
	paul.expect(http.StatusOK, "PUT", olga, M{"role": "owner"}, nil)

	// Expiry and revocation.
	owner.fails(http.StatusUnprocessableEntity, "invalid", "POST", tenant+"/api-tokens", M{"name": "x", "role": "viewer", "expiresAt": "2020-01-01T00:00:00Z"})
	_, short := create(M{"name": "Short", "role": "viewer", "expiresAt": time.Now().Add(time.Minute)})
	short.me()
	e.app.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	short.fails(http.StatusUnauthorized, "unauthorized", "GET", tenant, nil)
	owner.expect(http.StatusNoContent, "DELETE", tenant+"/api-tokens/"+token.Id.String(), nil, nil)
	script.fails(http.StatusUnauthorized, "unauthorized", "GET", tenant, nil)

	// Removing the creator removes the tokens for good.
	paul.expect(http.StatusNoContent, "DELETE", olga, nil, nil)
	viewer.fails(http.StatusUnauthorized, "unauthorized", "GET", tenant, nil)
}
