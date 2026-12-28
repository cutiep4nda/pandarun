package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/cutiep4nda/pandarun/internal/api"
	"github.com/cutiep4nda/pandarun/internal/config"
	"github.com/cutiep4nda/pandarun/internal/queue"
	"github.com/cutiep4nda/pandarun/internal/sandbox"
)

// TestServeShutdown stops the server while one run is active and one waits.
func TestServeShutdown(t *testing.T) {
	tests := []struct {
		name  string
		drain time.Duration
		// finish lets the active run end by itself during the drain time.
		finish     bool
		wantActive int
	}{
		{"active run finishes", 5 * time.Second, true, http.StatusOK},
		{"active run is canceled", 50 * time.Millisecond, false, http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			started, release := make(chan struct{}, 2), make(chan struct{})
			runner := sandbox.Fake{RunFunc: func(ctx context.Context, _ sandbox.Request) (sandbox.Result, error) {
				started <- struct{}{}
				select {
				case <-release:
					return sandbox.Result{Status: sandbox.StatusOK}, nil
				case <-ctx.Done():
					return sandbox.Result{}, ctx.Err()
				}
			}}
			cfg, err := config.Load(func(string) string { return "" })
			if err != nil {
				t.Fatal(err)
			}
			logger := slog.New(slog.DiscardHandler)
			q := queue.New(1, 1, time.Minute)
			handler := api.NewHandler(cfg, []api.Language{{Language: config.Language{ID: "x"}}}, runner, q, http.NotFoundHandler(), logger)
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- serve(ctx, ln, handler, q, tt.drain, logger) }()

			client := &http.Client{Timeout: 10 * time.Second}
			post := func() <-chan int {
				status := make(chan int, 1)
				go func() {
					resp, err := client.Post("http://"+ln.Addr().String()+"/api/v1/runs", "application/json", strings.NewReader(`{"language":"x","source":"x"}`))
					if err != nil {
						t.Error(err)
						status <- 0
						return
					}
					_ = resp.Body.Close()
					status <- resp.StatusCode
				}()
				return status
			}
			active := post()
			<-started
			waiting := post()
			// Whether the second request is already queued or not, it must get 503.
			time.Sleep(100 * time.Millisecond)

			cancel()
			if got := <-waiting; got != http.StatusServiceUnavailable {
				t.Errorf("waiting run: status = %d, want 503", got)
			}
			if tt.finish {
				close(release)
			}
			if got := <-active; got != tt.wantActive {
				t.Errorf("active run: status = %d, want %d", got, tt.wantActive)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("serve returned %v, want nil", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("serve did not stop")
			}
		})
	}
}
