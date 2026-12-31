// Package server implements the HTTP API.
package server

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/joek/combnote/internal/api"
	"github.com/joek/combnote/internal/apidocs"
	"github.com/joek/combnote/internal/auth"
	"github.com/joek/combnote/internal/blob"
	"github.com/joek/combnote/internal/config"
	"github.com/joek/combnote/internal/mcpserver"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/internal/webapp"
)

// Server implements api.StrictServerInterface.
type Server struct {
	config config.Config
	store  *store.Store
	oidc   *auth.OIDC
	now    func() time.Time
	blobs  blob.Store
	// uploads limits the number of images processed at the same time.
	uploads  chan struct{}
	failures failures
	app      fs.FS  // the built web app
	Version  string // reported to AI tools; set it before calling Handler
}

var _ api.StrictServerInterface = (*Server)(nil)

func New(c config.Config, s *store.Store, blobs blob.Store, app fs.FS) *Server {
	return &Server{
		config: c, store: s, now: time.Now, blobs: blobs, uploads: make(chan struct{}, 1), app: app,
		oidc: auth.NewOIDC(c.OIDCIssuer, c.OIDCClientID, c.OIDCClientSecret, c.PublicURL+"/auth/callback"),
	}
}

// Handler returns the handler for all requests.
func (s *Server) Handler() (http.Handler, error) {
	malformed := func(w http.ResponseWriter, r *http.Request, err error) {
		writeError(w, r, newProblem(http.StatusBadRequest, "bad_request", "The request is malformed."))
	}
	handlers := api.HandlerWithOptions(
		api.NewStrictHandlerWithOptions(s, nil, api.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  malformed,
			ResponseErrorHandlerFunc: writeError,
		}),
		api.StdHTTPServerOptions{ErrorHandlerFunc: malformed},
	)
	spec, err := api.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("load API spec: %w", err)
	}
	// The spec may name a development server, but this server answers under any address.
	spec.Servers = openapi3.Servers{{URL: "/"}}
	checked, err := newAccess(s, spec, handlers)
	if err != nil {
		return nil, err
	}
	app, err := webapp.New(s.app)
	if err != nil {
		return nil, fmt.Errorf("load web app: %w", err)
	}
	if !app.Built() {
		slog.Warn("this build does not contain the web app; run make web")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if app.Built() && (r.Method == http.MethodGet || r.Method == http.MethodHead) && !isServerPath(r.URL.Path) {
			app.ServeHTTP(w, r)
			return
		}
		checked.ServeHTTP(w, r)
	})
	if s.config.APIDocs {
		data, err := spec.MarshalJSON()
		if err != nil {
			return nil, err
		}
		mux.Handle(apidocs.Path, apidocs.Handler(data)) // also redirects from the path without a slash
	}
	if s.config.MCP {
		handler, err := mcpserver.New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			checked.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), mcpKey, true)))
		}), spec, s.Version)
		if err != nil {
			return nil, fmt.Errorf("prepare MCP server: %w", err)
		}
		mux.Handle(mcpserver.Path, handler)
	}
	return logRequests(mux), nil
}

// isServerPath reports whether a path belongs to the API and not to the web app.
func isServerPath(path string) bool {
	return path == "/healthz" || path == "/readyz" || path == "/api" || path == mcpserver.Path || strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/auth/")
}

// CleanUp removes expired sessions and the files of deleted photos until ctx ends.
func (s *Server) CleanUp(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := s.store.DeleteExpiredSessions(ctx, store.Millis(s.now())); err != nil && ctx.Err() == nil {
			slog.Error("could not delete expired sessions", "error", err)
		}
		if err := s.deletePhotoFiles(ctx); err != nil && ctx.Err() == nil {
			slog.Error("could not delete the files of photos", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// logRequests logs requests, sets common headers and turns panics into errors.
// It does not log the query, which contains the authorization code during login.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		defer func() {
			if v := recover(); v != nil {
				slog.Error("panic", "value", v, "stack", string(debug.Stack()))
				if rec.status == 0 {
					writeError(rec, r, newProblem(http.StatusInternalServerError, "internal", "An unexpected error occurred."))
				}
			}
			level := slog.LevelInfo
			if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
				level = slog.LevelDebug
			}
			slog.Log(r.Context(), level, "request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "duration", time.Since(start))
		}()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), clientKey, clientAddress(r))))
	})
}
