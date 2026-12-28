package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestHandler(t *testing.T) {
	built := fstest.MapFS{
		"index.html":     {Data: []byte("<title>Pandarun</title>")},
		"assets/main.js": {Data: []byte("run()")},
	}
	tests := []struct {
		name, path  string
		files       fstest.MapFS
		status      int
		body, cache string
	}{
		{"index", "/", built, http.StatusOK, "<title>Pandarun</title>", "no-cache"},
		{"asset", "/assets/main.js", built, http.StatusOK, "run()", "public, max-age=31536000, immutable"},
		{"missing asset", "/assets/old.js", built, http.StatusNotFound, "not found", ""},
		{"no directory list", "/assets/", built, http.StatusNotFound, "not found", ""},
		{"traversal", "/../web.go", built, http.StatusNotFound, "not found", ""},
		{"not built", "/", fstest.MapFS{}, http.StatusNotFound, "no web UI", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r := httptest.NewRequest("GET", "/", nil)
			r.URL.Path = tt.path
			handler(tt.files).ServeHTTP(rec, r)
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.body) {
				t.Errorf("got %d %q, want %d %q", rec.Code, rec.Body, tt.status, tt.body)
			}
			if got := rec.Header().Get("Cache-Control"); tt.cache != "" && got != tt.cache || strings.Contains(got, "immutable") && tt.status != http.StatusOK {
				t.Errorf("Cache-Control = %q, want %q", got, tt.cache)
			}
			csp := rec.Header().Get("Content-Security-Policy")
			if !strings.HasPrefix(csp, "default-src 'none'") || strings.Contains(csp, "unsafe") {
				t.Errorf("Content-Security-Policy = %q", csp)
			}
		})
	}
}
