package webapp

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestHandler(t *testing.T) {
	script := strings.Repeat("console.log('bees');", 100)
	h, err := New(fstest.MapFS{
		".gitkeep":             {},
		"index.html":           {Data: []byte("<!doctype html><title>Beekeeper</title>")},
		"sw.js":                {Data: []byte("//")},
		"manifest.webmanifest": {Data: []byte("{}")},
		"assets/app-1.js":      {Data: []byte(script)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !h.Built() {
		t.Error("the app counts as not built")
	}
	get := func(path string, headers ...string) *http.Response {
		r := httptest.NewRequest("GET", path, nil)
		for i := 0; i < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result()
	}

	for _, tt := range []struct {
		path         string
		status       int
		contentType  string
		cacheControl string
	}{
		{"/", 200, "text/html; charset=utf-8", "no-cache"},
		{"/t/0190/hives", 200, "text/html; charset=utf-8", "no-cache"},
		{"/sw.js", 200, "text/javascript; charset=utf-8", "no-cache"},
		{"/manifest.webmanifest", 200, "application/manifest+json", "no-cache"},
		{"/assets/app-1.js", 200, "text/javascript; charset=utf-8", "public, max-age=31536000, immutable"},
		{"/assets/app-0.js", 404, "text/plain; charset=utf-8", ""}, // an old version must not receive HTML
		{"/assets/", 404, "text/plain; charset=utf-8", ""},
		{"/.gitkeep", 404, "text/plain; charset=utf-8", ""},
	} {
		res := get(tt.path)
		if res.StatusCode != tt.status || res.Header.Get("Content-Type") != tt.contentType || res.Header.Get("Cache-Control") != tt.cacheControl {
			t.Errorf("%s: got %d %v", tt.path, res.StatusCode, res.Header)
		}
	}

	if get("/").Header.Get("Content-Security-Policy") == "" {
		t.Error("no content security policy")
	}
	res := get("/assets/app-1.js", "Accept-Encoding", "br, gzip;q=0.8")
	if res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatal("not compressed")
	}
	z, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if body, _ := io.ReadAll(z); string(body) != script {
		t.Error("wrong content")
	}
	if get("/assets/app-1.js", "If-None-Match", res.Header.Get("ETag")).StatusCode != http.StatusNotModified {
		t.Error("an unchanged file is sent again")
	}
	if get("/assets/app-1.js", "Accept-Encoding", "gzip;q=0").Header.Get("Content-Encoding") != "" {
		t.Error("compressed although the client refuses")
	}
}
