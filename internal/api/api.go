// Package api serves the HTTP API.
package api

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/cutiep4nda/pandarun/internal/sandbox"
)

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// NewHandler returns the root HTTP handler.
func NewHandler(runner sandbox.Runner, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.HandleFunc("GET /readyz", handleReady(runner, logger))
	return mux
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func handleReady(runner sandbox.Runner, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := runner.Ready(r.Context()); err != nil {
			logger.Warn("sandbox not ready", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, errorBody{errorDetail{
				Code:    "sandbox_unavailable",
				Message: "The sandbox is not available.",
			}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	// A write error means the client is gone; the status is already sent.
	_ = json.NewEncoder(w).Encode(body)
}
