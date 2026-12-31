package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/joek/combnote/internal/api"
)

// problem is an error that is reported to the client.
type problem struct {
	status int
	code   string
	detail string
	fields []api.FieldError
}

func (p *problem) Error() string { return p.code + ": " + p.detail }

func newProblem(status int, code, detail string) *problem {
	return &problem{status: status, code: code, detail: detail}
}

func invalidField(pointer, code, detail string) *problem {
	return &problem{http.StatusUnprocessableEntity, "invalid", "One or more fields are invalid.", []api.FieldError{{Pointer: pointer, Code: code, Detail: detail}}}
}

var (
	errNotFound     = newProblem(http.StatusNotFound, "not_found", "Not found.")
	errUnauthorized = newProblem(http.StatusUnauthorized, "unauthorized", "Log in or send a valid API token.")
	errForbidden    = newProblem(http.StatusForbidden, "forbidden", "Your role does not allow this.")
)

// tooManyAttempts replaces errUnauthorized for clients that keep sending invalid tokens.
type tooManyAttempts struct{ wait time.Duration }

func (*tooManyAttempts) Error() string { return "too many attempts" }

// writeError reports err. Errors other than problems are logged and hidden from the client.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var p *problem
	var attempts *tooManyAttempts
	if errors.As(err, &attempts) {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(attempts.wait.Seconds()))))
		p = newProblem(http.StatusTooManyRequests, "too_many_attempts", "Too many requests with invalid API tokens. Check the token and try again later.")
	} else if !errors.As(err, &p) {
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		p = newProblem(http.StatusInternalServerError, "internal", "An unexpected error occurred.")
	}
	if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/auth/") && strings.Contains(r.Header.Get("Accept"), "text/html") {
		// A person is waiting, so let the app explain the error.
		w.Header().Set("Location", "/?"+url.Values{"loginError": {p.code}}.Encode())
		w.WriteHeader(http.StatusFound)
		return
	}
	body := api.Problem{Type: "about:blank", Title: http.StatusText(p.status), Status: p.status, Code: p.code, Detail: &p.detail}
	if len(p.fields) > 0 {
		body.Errors = &p.fields
	}
	if p.status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.status)
	json.NewEncoder(w).Encode(body) //nolint:errcheck // the client is gone
}
