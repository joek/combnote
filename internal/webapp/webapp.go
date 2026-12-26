// Package webapp serves the files of the web app.
package webapp

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

const index = "index.html"

// The app loads everything from this server.
const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' blob: data:; connect-src 'self'; " +
	"manifest-src 'self'; worker-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

type file struct {
	contentType string
	etag        string
	data        []byte
	compressed  []byte // nil if compression does not help
}

// Handler serves the app. It keeps all files in memory.
type Handler struct{ files map[string]file }

// New reads the files of the app.
func New(app fs.FS) (*Handler, error) {
	h := &Handler{files: map[string]file{}}
	err := fs.WalkDir(app, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return err
		}
		data, err := fs.ReadFile(app, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		h.files[name] = file{contentTypeOf(name), `"` + hex.EncodeToString(sum[:16]) + `"`, data, compress(data)}
		return nil
	})
	return h, err
}

// Built reports whether there is an app to serve.
func (h *Handler) Built() bool { _, ok := h.files[index]; return ok }

// The system's list of types is not used, because the container has none.
func contentTypeOf(name string) string {
	switch ext := path.Ext(name); ext {
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".webmanifest":
		return "application/manifest+json"
	default:
		if t := mime.TypeByExtension(ext); t != "" {
			return t
		}
		return "application/octet-stream"
	}
}

func compress(data []byte) []byte {
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, gzip.BestCompression) // the level is valid
	w.Write(data)                                         //nolint:errcheck // a buffer accepts everything
	w.Close()                                             //nolint:errcheck
	if b.Len() > len(data)*9/10 {
		return nil
	}
	return b.Bytes()
}

// ServeHTTP answers GET and HEAD. Addresses of pages return the app, which then
// shows the page; a missing file is an error.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	f, ok := h.files[name]
	if !ok {
		if path.Ext(name) != "" || strings.HasPrefix(name, "assets/") {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte("Not found.\n")) //nolint:errcheck // the client is gone
			return
		}
		name = index
		f = h.files[index]
	}
	header := w.Header()
	header.Set("Content-Type", f.contentType)
	header.Set("Content-Security-Policy", contentSecurityPolicy)
	header.Set("Referrer-Policy", "same-origin")
	header.Set("Vary", "Accept-Encoding")
	header.Set("ETag", f.etag)
	if strings.HasPrefix(name, "assets/") {
		header.Set("Cache-Control", "public, max-age=31536000, immutable") // the names contain a checksum
	} else {
		header.Set("Cache-Control", "no-cache") // ask every time, so that updates arrive
	}
	// Reverse proxies turn tags into weak ones when they compress a response.
	if match := r.Header.Get("If-None-Match"); strings.TrimPrefix(match, "W/") == f.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	data := f.data
	if f.compressed != nil && acceptsGzip(r.Header.Get("Accept-Encoding")) {
		data = f.compressed
		header.Set("Content-Encoding", "gzip")
		header.Set("ETag", "W/"+f.etag)
	}
	header.Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		w.Write(data) //nolint:errcheck // the client is gone
	}
}

func acceptsGzip(accept string) bool {
	for part := range strings.SplitSeq(accept, ",") {
		coding, params, _ := strings.Cut(part, ";")
		if strings.TrimSpace(coding) == "gzip" {
			q := strings.ReplaceAll(params, " ", "")
			return !strings.HasPrefix(q, "q=0") || strings.Trim(q, "q=0.") != ""
		}
	}
	return false
}
