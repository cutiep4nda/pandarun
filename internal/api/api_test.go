package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cutiep4nda/pandarun/internal/config"
	"github.com/cutiep4nda/pandarun/internal/queue"
	"github.com/cutiep4nda/pandarun/internal/sandbox"
)

type fixture struct {
	cfg    config.Config
	runner sandbox.Fake
	queue  *queue.Queue
	logs   bytes.Buffer
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	cfg, err := config.Load(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxSourceBytes, cfg.MaxStdinBytes = 100, 50
	return &fixture{
		cfg:   cfg,
		queue: queue.New(1, 1, time.Second),
		runner: sandbox.Fake{RunFunc: func(_ context.Context, req sandbox.Request) (sandbox.Result, error) {
			return sandbox.Result{Status: sandbox.StatusOK, Stdout: req.Language.ID + "|" + req.Source + "|" + req.Stdin}, nil
		}},
	}
}

func (f *fixture) handler() http.Handler {
	languages := []Language{{
		Language: config.Language{ID: "python", Name: "Python 3", SourceFile: "main.py", Limits: config.LimitOverrides{MemoryMB: 64}},
		Version:  "Python 3.12",
	}}
	return NewHandler(f.cfg, languages, f.runner, f.queue, http.NotFoundHandler(), slog.New(slog.NewTextHandler(&f.logs, nil)))
}

func post(body string, headers ...string) *http.Request {
	r := httptest.NewRequest("POST", "/api/v1/runs", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	return r
}

func do(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func requireError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	if rec.Code != status || body.Error.Code != code || body.Error.Message == "" {
		t.Errorf("got %d %+v, want %d %s", rec.Code, body.Error, status, code)
	}
}

const validRun = `{"language":"python","source":"print(1)","stdin":"in"}`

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
			f := newFixture(t)
			f.runner.ReadyErr = tt.readyErr
			rec := do(f.handler(), httptest.NewRequest(tt.method, tt.path, nil))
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

func TestLanguagesEndpoint(t *testing.T) {
	rec := do(newFixture(t).handler(), httptest.NewRequest("GET", "/api/v1/languages", nil))
	want := `{"languages":[{"id":"python","name":"Python 3","version":"Python 3.12","source_file":"main.py","limits":{"cpu_ms":3000,"wall_ms":8000,"memory_kb":65536,"processes":32}}]}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Errorf("got %d %s, want %s", rec.Code, got, want)
	}
}

func TestRunResult(t *testing.T) {
	rec := do(newFixture(t).handler(), post(validRun))
	want := `{"status":"ok","stdout":"python|print(1)|in","stderr":"","compile_output":"","exit_code":null,"signal":null,"cpu_ms":null,"wall_ms":null,"memory_kb":null,"truncated":false}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Errorf("got %d %s, want %s", rec.Code, got, want)
	}
}

func TestRunRejectsInvalidRequests(t *testing.T) {
	source := func(s string) string { return `{"language":"python","source":"` + s + `"}` }
	tests := []struct {
		name, body, contentType string
		status                  int
		code                    string
	}{
		{"not JSON", "print(1)", "", 400, "invalid_request"},
		{"empty body", "", "", 400, "invalid_request"},
		{"trailing data", validRun + "{}", "", 400, "invalid_request"},
		{"unknown field", `{"language":"python","source":"x","stdn":""}`, "", 400, "invalid_request"},
		{"wrong type", `{"language":"python","source":1}`, "", 400, "invalid_request"},
		{"no source", `{"language":"python"}`, "", 400, "invalid_request"},
		{"wrong content type", validRun, "text/plain", 400, "invalid_request"},
		{"unknown language", `{"language":"cobol","source":"x"}`, "", 400, "unknown_language"},
		{"source too large", source(strings.Repeat("x", 101)), "", 413, "too_large"},
		{"stdin too large", `{"language":"python","source":"x","stdin":"` + strings.Repeat("x", 51) + `"}`, "", 413, "too_large"},
		{"body too large", source(strings.Repeat("x", 10000)), "", 413, "too_large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.runner.RunFunc = func(context.Context, sandbox.Request) (sandbox.Result, error) {
				t.Error("invalid request was run")
				return sandbox.Result{}, nil
			}
			r := post(tt.body)
			if tt.contentType != "" {
				r.Header.Set("Content-Type", tt.contentType)
			}
			requireError(t, do(f.handler(), r), tt.status, tt.code)
		})
	}
}

func TestRunAcceptsLargestEscapedSource(t *testing.T) {
	f := newFixture(t)
	body := `{"language":"python","source":"` + strings.Repeat(`\u0001`, 100) + `","stdin":"` + strings.Repeat(`\u0001`, 50) + `"}`
	if rec := do(f.handler(), post(body)); rec.Code != http.StatusOK {
		t.Errorf("status = %d: %s", rec.Code, rec.Body)
	}
}

func TestRunHidesInternalErrorsAndLogsNoCode(t *testing.T) {
	f := newFixture(t)
	h := f.handler()
	do(h, post(validRun))
	f.runner.RunFunc = func(context.Context, sandbox.Request) (sandbox.Result, error) {
		return sandbox.Result{}, errors.New("secret detail")
	}
	rec := do(f.handler(), post(validRun))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"internal_error"`) || strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
	logs := f.logs.String()
	if !strings.Contains(logs, "run finished") || !strings.Contains(logs, "secret detail") || strings.Contains(logs, "print(1)") {
		t.Errorf("logs = %s", logs)
	}
}

func TestRunWithoutSandbox(t *testing.T) {
	f := newFixture(t)
	f.runner.ReadyErr = errors.New("down")
	requireError(t, do(f.handler(), post(validRun)), 503, "sandbox_unavailable")
}

func TestRunQueueFull(t *testing.T) {
	f := newFixture(t)
	f.queue = queue.New(1, 0, time.Second)
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	f.runner.RunFunc = func(context.Context, sandbox.Request) (sandbox.Result, error) {
		close(started)
		<-release
		return sandbox.Result{Status: sandbox.StatusOK}, nil
	}
	h := f.handler()
	go func() { defer close(done); do(h, post(validRun)) }()
	<-started
	rec := do(h, post(validRun))
	requireError(t, rec, 503, "queue_full")
	if rec.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After header")
	}
	close(release)
	<-done
}

func TestRunToken(t *testing.T) {
	f := newFixture(t)
	f.cfg.Token = "secret"
	h := f.handler()
	for header, ok := range map[string]bool{
		"": false, "Bearer": false, "Bearer ": false, "Bearer wrong": false, "Basic secret": false, "secret": false,
		"Bearer secret": true, "bearer secret": true,
	} {
		rec := do(h, post(validRun, "Authorization", header))
		if ok && rec.Code != http.StatusOK {
			t.Errorf("%q: status = %d, want 200", header, rec.Code)
		}
		if !ok {
			requireError(t, rec, 401, "unauthorized")
		}
	}
	if rec := do(h, httptest.NewRequest("GET", "/api/v1/languages", nil)); rec.Code != http.StatusOK {
		t.Errorf("languages: status = %d, want 200 without a token", rec.Code)
	}
}

func TestRunRateLimit(t *testing.T) {
	f := newFixture(t)
	f.cfg.RateLimit = 2
	h := f.handler()
	for range 2 {
		if rec := do(h, post(validRun)); rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
	}
	// The proxy is not trusted, so the header must not give a fresh limit.
	rec := do(h, post(validRun, "X-Forwarded-For", "203.0.113.9"))
	requireError(t, rec, 429, "rate_limited")
	if rec.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After header")
	}
	other := post(validRun)
	other.RemoteAddr = "198.51.100.7:1234"
	if rec := do(h, other); rec.Code != http.StatusOK {
		t.Errorf("other client: status = %d", rec.Code)
	}
}

func TestOpenAPIMatchesRoutes(t *testing.T) {
	h := newFixture(t).handler()
	rec := do(h, httptest.NewRequest("GET", "/api/v1/openapi.json", nil))
	var doc struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Paths) != 5 {
		t.Errorf("got %d paths, want 5", len(doc.Paths))
	}
	for path, methods := range doc.Paths {
		for method := range methods {
			rec := do(h, httptest.NewRequest(strings.ToUpper(method), path, nil))
			if rec.Code == http.StatusNotFound || rec.Code == http.StatusMethodNotAllowed {
				t.Errorf("%s %s: status = %d", method, path, rec.Code)
			}
		}
	}
}
