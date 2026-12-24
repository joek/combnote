package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"beekeeper/internal/api"
	"beekeeper/internal/auth"
	"beekeeper/internal/store"
	"beekeeper/internal/store/db"
)

const loginTTL = 10 * time.Minute

// loginState is kept in a cookie while the user is at the OIDC provider. It ties
// the callback to the browser that started the login.
type loginState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	ReturnTo string `json:"r"`
}

func (s *Server) loginCookieName() string {
	if s.config.SecureCookies() {
		return "__Host-beekeeper_login" // cannot be set by other subdomains
	}
	return "beekeeper_login"
}

func (s *Server) cookie(name, value string, maxAge time.Duration) *http.Cookie {
	c := &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: int(maxAge.Seconds()),
		HttpOnly: true, Secure: s.config.SecureCookies(), SameSite: http.SameSiteLaxMode,
	}
	if value == "" {
		c.MaxAge = -1
	}
	return c
}

// redirect is a 302 response that also sets cookies.
type redirect struct {
	location string
	cookies  []*http.Cookie
}

func (r redirect) visit(w http.ResponseWriter) error {
	for _, c := range r.cookies {
		http.SetCookie(w, c)
	}
	w.Header().Set("Location", r.location)
	w.WriteHeader(http.StatusFound)
	return nil
}

func (r redirect) VisitLoginResponse(w http.ResponseWriter) error         { return r.visit(w) }
func (r redirect) VisitLoginCallbackResponse(w http.ResponseWriter) error { return r.visit(w) }

type loggedOut struct{ cookie *http.Cookie }

func (l loggedOut) VisitLogoutResponse(w http.ResponseWriter) error {
	http.SetCookie(w, l.cookie)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) Login(ctx context.Context, request api.LoginRequestObject) (api.LoginResponseObject, error) {
	state := loginState{State: auth.NewSecret(), Nonce: auth.NewSecret(), Verifier: oauth2.GenerateVerifier(), ReturnTo: "/"}
	if request.Params.ReturnTo != nil {
		state.ReturnTo = *request.Params.ReturnTo
	}
	if !isLocalPath(state.ReturnTo) {
		return nil, newProblem(http.StatusBadRequest, "bad_request", "returnTo must be a path.")
	}
	location, err := s.oidc.AuthURL(state.State, state.Nonce, state.Verifier)
	if err != nil {
		slog.ErrorContext(ctx, "login unavailable", "error", err)
		return nil, newProblem(http.StatusServiceUnavailable, "login_unavailable", "The login service cannot be reached. Please try again later.")
	}
	value, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(value)
	if len(encoded) > 3500 { // browsers drop cookies above 4 KB
		return nil, newProblem(http.StatusBadRequest, "bad_request", "returnTo is too long.")
	}
	return redirect{location, []*http.Cookie{s.cookie(s.loginCookieName(), encoded, loginTTL)}}, nil
}

func (s *Server) LoginCallback(ctx context.Context, request api.LoginCallbackRequestObject) (api.LoginCallbackResponseObject, error) {
	expired := newProblem(http.StatusBadRequest, "login_expired", "The login has expired or was started in another browser. Please try again.")
	var state loginState
	cookie, err := ctx.Value(requestKey).(*http.Request).Cookie(s.loginCookieName())
	if err != nil {
		return nil, expired
	}
	value, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil || json.Unmarshal(value, &state) != nil {
		return nil, expired
	}
	p := request.Params
	if state.State == "" || p.State == nil || *p.State != state.State || !isLocalPath(state.ReturnTo) {
		return nil, expired
	}
	if p.Error != nil || p.Code == nil {
		return nil, newProblem(http.StatusBadRequest, "login_failed", "The login was cancelled or refused.")
	}
	identity, err := s.oidc.Exchange(ctx, *p.Code, state.Nonce, state.Verifier)
	if err != nil {
		slog.WarnContext(ctx, "login failed", "error", err)
		return nil, newProblem(http.StatusBadRequest, "login_failed", "The login could not be completed. Please try again.")
	}
	secret, err := s.startSession(ctx, identity)
	if err != nil {
		return nil, err
	}
	return redirect{state.ReturnTo, []*http.Cookie{
		s.cookie(sessionCookie, secret, s.config.SessionTTL),
		s.cookie(s.loginCookieName(), "", 0),
	}}, nil
}

// startSession stores the user, accepts open invitations and returns the session secret.
func (s *Server) startSession(ctx context.Context, identity auth.Identity) (string, error) {
	secret, now := auth.NewSecret(), s.now()
	err := s.store.InTx(ctx, func(q db.Querier) error {
		var email *string
		if _, err := api.Email(identity.Email); err == nil {
			email = &identity.Email
		}
		user, err := q.UpsertUser(ctx, db.UpsertUserParams{
			ID: newID(), Issuer: identity.Issuer, Subject: identity.Subject, Name: identity.Name,
			Email: email, EmailVerified: email != nil && identity.EmailVerified, Now: store.Millis(now),
		})
		if err != nil {
			return err
		}
		// The subject is needed to configure super admins.
		slog.InfoContext(ctx, "user logged in", "user", user.ID, "subject", user.Subject)
		if user.EmailVerified {
			if err := acceptInvitations(ctx, q, user, store.Millis(now)); err != nil {
				return err
			}
		}
		return q.CreateSession(ctx, db.CreateSessionParams{
			TokenHash: auth.Hash(secret), UserID: user.ID,
			CreatedAt: store.Millis(now), ExpiresAt: store.Millis(now.Add(s.config.SessionTTL)),
		})
	})
	return secret, err
}

func acceptInvitations(ctx context.Context, q db.Querier, user db.User, now int64) error {
	invitations, err := q.TakeInvitations(ctx, *user.Email)
	if err != nil {
		return err
	}
	for _, i := range invitations {
		role := api.Role(i.Role)
		current, err := q.GetMemberRole(ctx, db.GetMemberRoleParams{TenantID: i.TenantID, UserID: user.ID})
		if err == nil {
			role = auth.Higher(role, api.Role(current)) // an invitation never takes rights away
		} else if !isNoRows(err) {
			return err
		}
		if err := q.SetMembership(ctx, db.SetMembershipParams{TenantID: i.TenantID, UserID: user.ID, Role: string(role), JoinedAt: now}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) Logout(ctx context.Context, _ api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	if err := s.store.DeleteSession(ctx, caller(ctx).sessionHash); err != nil {
		return nil, err
	}
	return loggedOut{s.cookie(sessionCookie, "", 0)}, nil
}

func (s *Server) GetMe(ctx context.Context, _ api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	p := caller(ctx)
	rows, err := s.store.ListUserMemberships(ctx, p.user.ID)
	if err != nil {
		return nil, err
	}
	me := api.GetMe200JSONResponse{User: toUser(p.user), SuperAdmin: p.superAdmin, Memberships: []api.Membership{}}
	for _, row := range rows {
		role := api.Role(row.Role)
		if p.token != nil {
			if p.token.TenantID != row.Tenant.ID {
				continue
			}
			role = auth.Lower(role, api.Role(p.token.Role))
		}
		me.Memberships = append(me.Memberships, api.Membership{Tenant: toTenant(row.Tenant), Role: role})
	}
	return me, nil
}

// isLocalPath reports whether a browser stays on this site when redirected to path.
// Browsers treat // and /\ as the start of another host and ignore control characters.
func isLocalPath(path string) bool {
	return strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") &&
		!strings.ContainsFunc(path, func(r rune) bool { return r < 0x20 || r == 0x7f || r == '\\' })
}

func newID() string { return uuid.Must(uuid.NewV7()).String() }
