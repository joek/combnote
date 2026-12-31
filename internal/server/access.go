package server

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/google/uuid"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/auth"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/store/db"
)

const (
	sessionCookie   = "combnote_session"
	schemeSession   = "session"
	schemeToken     = "apiToken"
	roleExtension   = "x-required-role"
	roleSuperAdmin  = "superAdmin"
	tenantPrefix    = "/api/v1/tenants/"
	maxBodySize     = 1 << 20
	maxImageSize    = 20 << 20
	imageTimeout    = 10 * time.Minute // for slow mobile connections
	imageType       = "image/*"
	tokenTouchEvery = time.Minute
)

// principal is the caller of a request.
type principal struct {
	user        db.User
	superAdmin  bool
	sessionHash string       // set for sessions
	token       *db.ApiToken // set for API tokens
	role        api.Role     // role in the tenant of the request, if it has one
}

type contextKey struct{ name string }

var (
	principalKey = contextKey{"principal"}
	requestKey   = contextKey{"request"}
	clientKey    = contextKey{"client"} // address, for failed attempts
	mcpKey       = contextKey{"mcp"}    // set if the request comes from the MCP server
)

// caller returns the principal. It must only be used in operations that require authentication.
func caller(ctx context.Context) *principal { return ctx.Value(principalKey).(*principal) }

// access checks every request against the API spec before it reaches a handler:
// authentication, origin, role and the format of parameters and body.
type access struct {
	*Server
	spec   *openapi3.T
	router routers.Router
	next   http.Handler
}

func newAccess(s *Server, spec *openapi3.T, next http.Handler) (*access, error) {
	openapi3.DefineStringFormatValidator("uuid", openapi3.NewCallbackValidator(func(v string) error {
		if len(v) != 36 {
			return errors.New("must have 36 characters")
		}
		_, err := uuid.Parse(v)
		return err
	}))
	openapi3.DefineStringFormatValidator("email", openapi3.NewCallbackValidator(func(v string) error {
		_, err := api.Email(v)
		return err
	}))
	// Fail at startup instead of serving an operation without protection.
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			required, _ := op.Extensions[roleExtension].(string)
			known := required == roleSuperAdmin || auth.Allows(api.Owner, api.Role(required))
			if strings.HasPrefix(path, "/api/") && path != "/api/v1/me" && !strings.HasPrefix(path, "/api/v1/me/") && !known {
				return nil, fmt.Errorf("%s %s: %s is missing or unknown", method, path, roleExtension)
			}
		}
	}
	router, err := gorillamux.NewRouter(spec)
	if err != nil {
		return nil, fmt.Errorf("build router from API spec: %w", err)
	}
	return &access{Server: s, spec: spec, router: router, next: next}, nil
}

func (a *access) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route, params, err := a.router.FindRoute(r)
	switch {
	case errors.Is(err, routers.ErrMethodNotAllowed):
		writeError(w, r, newProblem(http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed."))
		return
	case err != nil:
		writeError(w, r, errNotFound)
		return
	}
	ctx := context.WithValue(r.Context(), requestKey, r)
	security := a.spec.Security
	if route.Operation.Security != nil {
		security = *route.Operation.Security
	}
	if len(security) > 0 {
		p, err := a.authenticate(r, security)
		if err == nil {
			err = a.authorize(ctx, p, route, params)
		}
		if err != nil {
			writeError(w, r, err)
			return
		}
		ctx = context.WithValue(ctx, principalKey, p)
	}
	r = r.WithContext(ctx)
	if transfersImage(route.Operation) {
		// The server's own limits are meant for small requests.
		deadline := time.Now().Add(imageTimeout)
		c := http.NewResponseController(w)
		if err := errors.Join(c.SetReadDeadline(deadline), c.SetWriteDeadline(deadline)); err != nil {
			slog.WarnContext(ctx, "could not extend the time limit", "error", err)
		}
	}
	if err := validate(w, r, route, params); err != nil {
		writeError(w, r, err)
		return
	}
	a.next.ServeHTTP(w, r)
}

func (a *access) authenticate(r *http.Request, security openapi3.SecurityRequirements) (*principal, error) {
	accepts := func(scheme string) bool {
		return slices.ContainsFunc(security, func(s openapi3.SecurityRequirement) bool { _, ok := s[scheme]; return ok })
	}
	ctx, now := r.Context(), a.now()

	if header := r.Header.Get("Authorization"); header != "" {
		scheme, secret, _ := strings.Cut(header, " ")
		if !strings.EqualFold(scheme, "Bearer") {
			return nil, errUnauthorized
		}
		nowMillis := store.Millis(now)
		row, err := a.store.GetApiTokenByHash(ctx, db.GetApiTokenByHashParams{TokenHash: auth.Hash(strings.TrimSpace(secret)), Now: &nowMillis})
		if errors.Is(err, sql.ErrNoRows) {
			client, _ := ctx.Value(clientKey).(string)
			if wait := a.failures.add(ctx, client, now); wait > 0 {
				return nil, &tooManyAttempts{wait}
			}
			return nil, errUnauthorized
		}
		if err != nil {
			return nil, err
		}
		if row.ApiToken.Access == string(api.Mcp) && ctx.Value(mcpKey) == nil {
			return nil, newProblem(http.StatusForbidden, "mcp_only", "This token can only be used by AI tools at /mcp.")
		}
		if !accepts(schemeToken) {
			return nil, newProblem(http.StatusForbidden, "session_required", "This operation cannot be used with an API token.")
		}
		token := row.ApiToken
		if token.LastUsedAt == nil || now.Sub(store.Time(*token.LastUsedAt)) >= tokenTouchEvery {
			if err := a.store.TouchApiToken(ctx, db.TouchApiTokenParams{Now: &nowMillis, ID: token.ID}); err != nil {
				slog.WarnContext(ctx, "could not record API token use", "error", err)
			}
		}
		return &principal{user: row.User, token: &token}, nil
	}

	cookie, err := r.Cookie(sessionCookie)
	if err != nil || !accepts(schemeSession) {
		return nil, errUnauthorized
	}
	hash := auth.Hash(cookie.Value)
	user, err := a.store.GetSessionUser(ctx, db.GetSessionUserParams{TokenHash: hash, Now: store.Millis(now)})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errUnauthorized
	}
	if err != nil {
		return nil, err
	}
	// Browsers attach the cookie to requests from other sites, so changes must
	// come from our own pages. Browsers send Origin with all of these methods.
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != a.config.PublicURL {
		return nil, newProblem(http.StatusForbidden, "wrong_origin", "The request does not come from the CombNote app.")
	}
	return &principal{
		user:        user,
		sessionHash: hash,
		superAdmin:  user.Issuer == a.config.OIDCIssuer && slices.Contains(a.config.SuperAdmins, user.Subject),
	}, nil
}

func (a *access) authorize(ctx context.Context, p *principal, route *routers.Route, params map[string]string) error {
	required, _ := route.Operation.Extensions[roleExtension].(string)
	if required == roleSuperAdmin {
		if !p.superAdmin {
			return errForbidden
		}
		return nil
	}
	if !strings.HasPrefix(route.Path, tenantPrefix) {
		return nil
	}
	id, err := uuid.Parse(params["tenantId"])
	if err != nil {
		return errNotFound
	}
	role, err := a.roleIn(ctx, p, id.String())
	if err != nil {
		return err
	}
	if !auth.Allows(role, api.Role(required)) {
		return errForbidden
	}
	p.role = role
	return nil
}

// roleIn returns the role of the caller in a tenant, or errNotFound for non-members.
func (a *access) roleIn(ctx context.Context, p *principal, tenantID string) (api.Role, error) {
	if p.token != nil && p.token.TenantID != tenantID {
		return "", errNotFound
	}
	stored, err := a.store.GetMemberRole(ctx, db.GetMemberRoleParams{TenantID: tenantID, UserID: p.user.ID})
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNotFound
	}
	if err != nil {
		return "", err
	}
	if p.token != nil {
		return auth.Lower(api.Role(stored), api.Role(p.token.Role)), nil
	}
	return api.Role(stored), nil
}

func transfersImage(op *openapi3.Operation) bool {
	if receivesImage(op) {
		return true
	}
	ok := op.Responses.Status(http.StatusOK)
	return ok != nil && ok.Value.Content[imageType] != nil
}

func receivesImage(op *openapi3.Operation) bool {
	return op.RequestBody != nil && op.RequestBody.Value.Content[imageType] != nil
}

// validate checks parameters and JSON body against the spec. Images are only limited
// in size here; their handler reads and checks them.
func validate(w http.ResponseWriter, r *http.Request, route *routers.Route, params map[string]string) error {
	checked := r
	if receivesImage(route.Operation) {
		r.Body = http.MaxBytesReader(w, r.Body, maxImageSize)
		// The validator would read the whole image, even if told to exclude the body.
		withoutBody := *r
		withoutBody.Body = nil
		checked = &withoutBody
	} else if route.Operation.RequestBody != nil {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodySize))
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return errTooLarge
		}
		if err != nil {
			return newProblem(http.StatusBadRequest, "bad_request", "The request body could not be read.")
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	err := openapi3filter.ValidateRequest(r.Context(), &openapi3filter.RequestValidationInput{
		Request: checked, PathParams: params, Route: route,
		Options: &openapi3filter.Options{MultiError: true, ExcludeRequestBody: checked != r, AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
	})
	if err == nil {
		return nil
	}
	if fields := bodyErrors(err); len(fields) > 0 {
		return &problem{http.StatusUnprocessableEntity, "invalid", "One or more fields are invalid.", fields}
	}
	detail := "The request is malformed."
	var requestErr *openapi3filter.RequestError
	if errors.As(err, &requestErr) && requestErr.Parameter != nil {
		detail = fmt.Sprintf("The parameter %s is invalid.", requestErr.Parameter.Name)
	}
	return newProblem(http.StatusBadRequest, "bad_request", detail)
}

// bodyErrors collects the invalid fields of a request body.
func bodyErrors(err error) []api.FieldError {
	switch e := err.(type) {
	case openapi3.MultiError:
		var fields []api.FieldError
		for _, inner := range e {
			fields = append(fields, bodyErrors(inner)...)
		}
		return fields
	case *openapi3filter.RequestError:
		if e.Parameter != nil {
			return nil
		}
		return bodyErrors(e.Err)
	case *openapi3.SchemaError:
		if e.Origin != nil {
			if fields := bodyErrors(e.Origin); len(fields) > 0 {
				return fields
			}
		}
		var pointer strings.Builder
		for _, part := range e.JSONPointer() {
			pointer.WriteString("/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(part))
		}
		return []api.FieldError{{Pointer: pointer.String(), Code: e.SchemaField, Detail: e.Reason}}
	}
	// Schemas combined with allOf hide the errors of their parts in wrappers.
	if inner := errors.Unwrap(err); inner != nil {
		return bodyErrors(inner)
	}
	return nil
}
