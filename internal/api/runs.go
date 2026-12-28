package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cutiep4nda/pandarun/internal/queue"
	"github.com/cutiep4nda/pandarun/internal/sandbox"
)

const (
	// maxEscapedByte is the longest JSON encoding of one byte, as in \u0000.
	maxEscapedByte = 6
	// queueRetrySeconds is only a hint; the real wait depends on other users' programs.
	queueRetrySeconds = 5
	// responseSlack covers sandbox setup, cleanup and sending the response.
	responseSlack = 30 * time.Second
)

func (s *server) handleRun(w http.ResponseWriter, r *http.Request) {
	// The limit comes first so that it also slows down token guessing.
	if wait, ok := s.limiter.allow(clientOf(r, s.cfg.TrustedProxies), time.Now()); !ok {
		seconds := int((wait + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many runs. Try again later.")
		return
	}
	if !authorized(r, s.cfg.Token) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "unauthorized", "A valid token is required.")
		return
	}
	req, ok := s.readRun(w, r)
	if !ok {
		return
	}

	// A run may take longer than the server's default write timeout.
	deadline := time.Now().Add(s.cfg.QueueWait + s.cfg.Compile.Wall + s.cfg.Run.Wall + responseSlack)
	if err := http.NewResponseController(w).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		s.logger.Warn("cannot extend the write timeout", "error", err)
	}

	var res sandbox.Result
	var runErr error
	start := time.Now()
	queueErr := s.queue.Do(r.Context(), func() { res, runErr = s.runner.Run(r.Context(), req) })
	switch {
	case r.Context().Err() != nil || errors.Is(queueErr, queue.ErrClosed):
		// Either the client is gone and reads nothing, or the server is stopping.
		writeError(w, http.StatusServiceUnavailable, "shutting_down", "The server is shutting down.")
		return
	case queueErr != nil:
		w.Header().Set("Retry-After", strconv.Itoa(queueRetrySeconds))
		writeError(w, http.StatusServiceUnavailable, "queue_full", "The server is busy. Try again shortly.")
		return
	case runErr != nil:
		s.logger.Error("run failed", "language", req.Language.ID, "error", runErr)
		res = sandbox.Result{Status: sandbox.StatusInternalError}
	default:
		s.logger.Info("run finished", "language", req.Language.ID, "status", res.Status, "duration", time.Since(start))
	}
	writeJSON(w, http.StatusOK, res)
}

// readRun reads and validates the request. If it is invalid, it answers the
// request itself.
func (s *server) readRun(w http.ResponseWriter, r *http.Request) (sandbox.Request, bool) {
	invalid := func(code, message string) (sandbox.Request, bool) {
		writeError(w, http.StatusBadRequest, code, message)
		return sandbox.Request{}, false
	}
	tooLarge := func(message string) (sandbox.Request, bool) {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", message)
		return sandbox.Request{}, false
	}

	// Browsers cannot send this type to another origin without a CORS preflight,
	// so other sites cannot start runs through a visitor's browser.
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		return invalid("invalid_request", "Content-Type must be application/json.")
	}
	var body struct {
		Language string `json:"language"`
		Source   string `json:"source"`
		Stdin    string `json:"stdin"`
	}
	limit := int64(maxEscapedByte*(s.cfg.MaxSourceBytes+s.cfg.MaxStdinBytes) + 4096)
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	err := dec.Decode(&body)
	if err == nil {
		// Reading to the end also lets the server notice a client disconnect.
		if _, err = dec.Token(); errors.Is(err, io.EOF) {
			err = nil
		} else if err == nil {
			err = errors.New("trailing data")
		}
	}
	var maxBytesErr *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytesErr):
		return tooLarge("The request body is too large.")
	case err != nil:
		return invalid("invalid_request", "The body must be one JSON object with the string fields language, source, and stdin.")
	case body.Source == "":
		return invalid("invalid_request", "source is required.")
	case len(body.Source) > s.cfg.MaxSourceBytes:
		return tooLarge(fmt.Sprintf("source is limited to %d bytes.", s.cfg.MaxSourceBytes))
	case len(body.Stdin) > s.cfg.MaxStdinBytes:
		return tooLarge(fmt.Sprintf("stdin is limited to %d bytes.", s.cfg.MaxStdinBytes))
	}

	// Without a sandbox no language is enabled, so report that problem first.
	if !s.sandboxReady(w, r) {
		return sandbox.Request{}, false
	}
	for _, l := range s.languages {
		if l.ID == body.Language {
			return sandbox.Request{Language: l.Language, Source: body.Source, Stdin: body.Stdin}, true
		}
	}
	return invalid("unknown_language", "The language is unknown or not available.")
}

// authorized checks the bearer token. An empty token disables the check.
func authorized(r *http.Request, token string) bool {
	if token == "" {
		return true
	}
	scheme, got, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	// Hashing gives equal lengths, so the comparison does not reveal the token's.
	a, b := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(token))
	return strings.EqualFold(scheme, "Bearer") && subtle.ConstantTimeCompare(a[:], b[:]) == 1
}
