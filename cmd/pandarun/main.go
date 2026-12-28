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
	"github.com/cutiep4nda/pandarun/internal/sandbox"
)

const shutdownTimeout = 10 * time.Second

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
	runner := sandbox.NewIsolate(cfg.Run, cfg.Compile, 0, 1)
	if err := runner.Start(ctx); err != nil {
		logger.Error("sandbox unavailable, no code will run; try 'pandarun doctor'", "error", err)
	} else {
		detectLanguages(ctx, runner, languages, logger)
	}

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	return serve(ctx, ln, runner, logger)
}

// detectLanguages logs which languages have a toolchain that works in the sandbox.
func detectLanguages(ctx context.Context, runner *sandbox.Isolate, languages []config.Language, logger *slog.Logger) {
	for _, lang := range languages {
		version, err := runner.Version(ctx, lang)
		if err != nil {
			logger.Warn("language disabled", "language", lang.ID, "error", err)
			continue
		}
		logger.Info("language enabled", "language", lang.ID, "version", version)
	}
}

// serve handles requests on ln until ctx is canceled, then drains them.
func serve(ctx context.Context, ln net.Listener, runner sandbox.Runner, logger *slog.Logger) error {
	srv := &http.Server{
		Handler:           api.NewHandler(runner, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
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
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
