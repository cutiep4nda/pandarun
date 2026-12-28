// Command pandarun is a lightweight, self-hosted web code runner.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cutiep4nda/pandarun/internal/api"
	"github.com/cutiep4nda/pandarun/internal/config"
	"github.com/cutiep4nda/pandarun/internal/doctor"
	"github.com/cutiep4nda/pandarun/internal/queue"
	"github.com/cutiep4nda/pandarun/internal/sandbox"
	"github.com/cutiep4nda/pandarun/web"
)

const (
	// drainTimeout is how long running programs may continue after a stop signal.
	drainTimeout = 10 * time.Second
	// cleanupTimeout is how long canceled runs get to clean up their sandboxes.
	cleanupTimeout = 20 * time.Second
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pandarun:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "doctor" {
		return errors.New("usage: pandarun [doctor]")
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Restore default signal handling so a second signal kills the process.
	context.AfterFunc(ctx, stop)

	if len(args) == 1 {
		if !doctor.Run(ctx, os.Stdout, cfg) {
			return errors.New("some checks failed")
		}
		return nil
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	languages, err := config.LoadLanguages(cfg.LanguagesFile, cfg.Run)
	if err != nil {
		return err
	}
	// Listen first: a second server started by mistake must fail here, before
	// it removes the sandboxes of the first one.
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	runner := sandbox.NewIsolate(cfg.Run, cfg.Compile, 0, cfg.Workers)
	var enabled []api.Language
	if err := runner.Start(ctx); err != nil {
		logger.Error("sandbox unavailable, no code will run; try 'pandarun doctor'", "error", err)
	} else {
		enabled = detectLanguages(ctx, runner, languages, logger)
	}

	q := queue.New(cfg.Workers, cfg.QueueLength, cfg.QueueWait)
	return serve(ctx, ln, api.NewHandler(cfg, enabled, runner, q, web.Handler(), logger), q, drainTimeout, logger)
}

// detectLanguages returns the languages whose toolchain works in the sandbox.
func detectLanguages(ctx context.Context, runner *sandbox.Isolate, languages []config.Language, logger *slog.Logger) []api.Language {
	var enabled []api.Language
	for _, lang := range languages {
		version, err := runner.Version(ctx, lang)
		if err != nil {
			logger.Warn("language disabled", "language", lang.ID, "error", err)
			continue
		}
		logger.Info("language enabled", "language", lang.ID, "version", version)
		enabled = append(enabled, api.Language{Language: lang, Version: version})
	}
	return enabled
}

// serve handles requests on ln until ctx is canceled. It then rejects queued
// runs, lets running ones continue for the drain time, and cancels the rest.
func serve(ctx context.Context, ln net.Listener, handler http.Handler, q *queue.Queue, drain time.Duration, logger *slog.Logger) error {
	requests, cancelRequests := context.WithCancel(context.Background())
	defer cancelRequests()
	srv := &http.Server{
		Handler:           handler,
		BaseContext:       func(net.Listener) context.Context { return requests },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	logger.Info("listening", "addr", ln.Addr().String())

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	q.Close()
	err := shutdown(srv, drain)
	if errors.Is(err, context.DeadlineExceeded) {
		logger.Warn("canceling runs that are still active")
		cancelRequests()
		err = shutdown(srv, cleanupTimeout)
	}
	if err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func shutdown(srv *http.Server, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return srv.Shutdown(ctx)
}
