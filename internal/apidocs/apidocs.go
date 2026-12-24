// Package apidocs serves Swagger UI for the API. All files are embedded, so it
// works without internet access.
package apidocs

import (
	"embed"
	"net/http"
)

// Path is the address of the documentation.
const Path = "/api/docs/"

//go:embed index.html docs.css docs.js swagger-ui
var files embed.FS

// Handler serves the documentation of the given spec below Path.
func Handler(spec []byte) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+Path+"openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(spec) //nolint:errcheck // the client is gone
	})
	static := http.StripPrefix(Path, http.FileServerFS(files))
	mux.HandleFunc("GET "+Path, func(w http.ResponseWriter, r *http.Request) {
		// Swagger UI sets inline styles and uses data: images.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		static.ServeHTTP(w, r)
	})
	return mux
}
