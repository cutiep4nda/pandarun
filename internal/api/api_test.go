package api

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cutiep4nda/pandarun/internal/sandbox"
)

func TestHealthEndpoints(t *testing.T) {
	tests := []struct {
		method, path string
		readyErr     error
		status       int
		body         string
	}{
		{"GET", "/healthz", nil, http.StatusOK, `{"status":"ok"}`},
		{"GET", "/readyz", nil, http.StatusOK, `{"status":"ok"}`},
		{"GET", "/readyz", errors.New("secret detail"), http.StatusServiceUnavailable, `{"error":{"code":"sandbox_unavailable","message":"The sandbox is not available."}}`},
		{"POST", "/healthz", nil, http.StatusMethodNotAllowed, ""},
		{"GET", "/missing", nil, http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			handler := NewHandler(sandbox.Fake{ReadyErr: tt.readyErr}, slog.New(slog.DiscardHandler))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.status)
			}
			if tt.body == "" {
				return
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.body {
				t.Errorf("body = %s, want %s", got, tt.body)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
		})
	}
}
