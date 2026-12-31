package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/joek/combnote/internal/api"
)

// caller uses the API with the token of one MCP request.
type caller struct {
	api           http.Handler
	authorization string
	membership    api.Membership
}

// response collects what the API answers.
type response struct {
	status int
	header http.Header
	body   bytes.Buffer
}

func (r *response) Header() http.Header { return r.header }

func (r *response) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

func (r *response) Write(b []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	return r.body.Write(b)
}

// The API extends the time limits of connections that transfer images. There is no
// connection here.
func (r *response) SetReadDeadline(time.Time) error  { return nil }
func (r *response) SetWriteDeadline(time.Time) error { return nil }

func (r *response) ok() bool { return r.status >= 200 && r.status < 300 }

// apiError is a refusal by the API that the AI can read and react to.
type apiError struct {
	api.Problem
	retryAfter string
}

func (e *apiError) Error() string {
	var text strings.Builder
	text.WriteString(e.Code)
	if e.Detail != nil {
		text.WriteString(": " + *e.Detail)
	}
	if e.Errors != nil {
		for _, field := range *e.Errors {
			fmt.Fprintf(&text, "\n%s: %s (%s)", field.Pointer, field.Detail, field.Code)
		}
	}
	return text.String()
}

func (r *response) problem() error {
	e := &apiError{retryAfter: r.header.Get("Retry-After")}
	if err := json.Unmarshal(r.body.Bytes(), &e.Problem); err != nil || e.Code == "" {
		return fmt.Errorf("the server answered with status %d", r.status)
	}
	return e
}

// call sends a request to the API within this process. The API checks the token, the
// role and the content, as it does for every other client.
func (c *caller) call(ctx context.Context, method, path string, query url.Values, body any, ifMatch string) (*response, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	r, err := http.NewRequestWithContext(ctx, method, path, reader)
	if err != nil {
		return nil, err
	}
	r.URL.RawQuery = query.Encode()
	r.Header.Set("Authorization", c.authorization)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if ifMatch != "" {
		r.Header.Set("If-Match", ifMatch)
	}
	w := &response{header: http.Header{}}
	c.api.ServeHTTP(w, r)
	if w.status >= http.StatusInternalServerError {
		slog.WarnContext(ctx, "API request of an MCP tool failed", "method", method, "path", path, "status", w.status)
	}
	return w, nil
}

// tenantPath returns the path of data in the tenant of the token.
func (c *caller) tenantPath(parts ...string) string {
	return "/api/v1/tenants/" + c.membership.Tenant.Id.String() + "/" + strings.Join(parts, "/")
}

// get reads from the tenant and returns the JSON text of the response.
func (c *caller) get(ctx context.Context, query url.Values, parts ...string) (json.RawMessage, error) {
	r, err := c.call(ctx, http.MethodGet, c.tenantPath(parts...), query, nil, "")
	if err != nil {
		return nil, err
	}
	if !r.ok() {
		return nil, r.problem()
	}
	return json.RawMessage(bytes.TrimSpace(r.body.Bytes())), nil
}

// all reads all pages of a list.
func all[T any](ctx context.Context, c *caller, path string) ([]T, error) {
	items := []T{}
	query := url.Values{"limit": {"500"}}
	for {
		data, err := c.get(ctx, query, path)
		if err != nil {
			return nil, err
		}
		var page struct {
			Items      []T
			NextCursor string
		}
		if err := json.Unmarshal(data, &page); err != nil {
			return nil, err
		}
		items = append(items, page.Items...)
		if page.NextCursor == "" {
			return items, nil
		}
		query.Set("cursor", page.NextCursor)
	}
}
