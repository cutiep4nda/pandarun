// Package api serves the HTTP API.
package api

import (
	_ "embed"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/cutiep4nda/pandarun/internal/config"
	"github.com/cutiep4nda/pandarun/internal/queue"
	"github.com/cutiep4nda/pandarun/internal/sandbox"
)

//go:embed openapi.json
var openAPI []byte

// Language is an enabled language and its detected toolchain version.
type Language struct {
	config.Language
	Version string
}

type server struct {
	cfg       config.Config
	languages []Language
	runner    sandbox.Runner
	queue     *queue.Queue
	limiter   *rateLimiter
	logger    *slog.Logger
}

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// NewHandler returns the root HTTP handler. Paths outside the API go to ui.
func NewHandler(cfg config.Config, languages []Language, runner sandbox.Runner, q *queue.Queue, ui http.Handler, logger *slog.Logger) http.Handler {
	s := &server{
		cfg:       cfg,
		languages: languages,
		runner:    runner,
		queue:     q,
		limiter:   &rateLimiter{limit: cfg.RateLimit},
		logger:    logger,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /api/v1/languages", s.handleLanguages)
	mux.HandleFunc("GET /api/v1/openapi.json", handleOpenAPI)
	mux.HandleFunc("POST /api/v1/runs", s.handleRun)
	mux.Handle("GET /", ui)
	return mux
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) handleReady(w http.ResponseWriter, r *http.Request) {
	if s.sandboxReady(w, r) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

// sandboxReady answers the request itself if the sandbox is unusable.
func (s *server) sandboxReady(w http.ResponseWriter, r *http.Request) bool {
	if err := s.runner.Ready(r.Context()); err != nil {
		s.logger.Warn("sandbox not ready", "error", err)
		writeError(w, http.StatusServiceUnavailable, "sandbox_unavailable", "The sandbox is not available.")
		return false
	}
	return true
}

func (s *server) handleLanguages(w http.ResponseWriter, _ *http.Request) {
	type limits struct {
		CPUMS     int64 `json:"cpu_ms"`
		WallMS    int64 `json:"wall_ms"`
		MemoryKB  int   `json:"memory_kb"`
		Processes int   `json:"processes"`
	}
	type language struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Version    string `json:"version"`
		SourceFile string `json:"source_file"`
		Limits     limits `json:"limits"`
	}
	list := make([]language, 0, len(s.languages))
	for _, l := range s.languages {
		run := l.RunLimits(s.cfg.Run)
		list = append(list, language{l.ID, l.Name, l.Version, l.SourceFile, limits{
			CPUMS:     run.CPU.Milliseconds(),
			WallMS:    run.Wall.Milliseconds(),
			MemoryKB:  run.MemoryKB,
			Processes: run.Processes,
		}})
	}
	writeJSON(w, http.StatusOK, map[string]any{"languages": list})
}

func handleOpenAPI(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, json.RawMessage(openAPI))
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{errorDetail{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	// A write error means the client is gone; the status is already sent.
	_ = json.NewEncoder(w).Encode(body)
}
