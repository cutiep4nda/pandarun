//go:build integration

package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cutiep4nda/pandarun/internal/config"
	"github.com/cutiep4nda/pandarun/internal/queue"
	"github.com/cutiep4nda/pandarun/internal/sandbox"
)

// TestRunsWithIsolate covers real HTTP requests down to the real sandbox.
func TestRunsWithIsolate(t *testing.T) {
	cfg, err := config.Load(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	cfg.RateLimit = 1000
	// Boxes 400 and 401 are not used by a server or by other tests.
	runner := sandbox.NewIsolate(cfg.Run, cfg.Compile, 400, 1)
	if err := runner.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	defs, err := config.LoadLanguages("../../configs/languages.json", cfg.Run)
	if err != nil {
		t.Fatal(err)
	}
	var languages []Language
	for _, l := range defs {
		languages = append(languages, Language{Language: l})
	}
	q := queue.New(cfg.Workers, cfg.QueueLength, cfg.QueueWait)
	srv := httptest.NewServer(NewHandler(cfg, languages, runner, q, http.NotFoundHandler(), slog.New(slog.DiscardHandler)))
	defer srv.Close()

	send := func(ctx context.Context, language, source, stdin string) (int, sandbox.Result, error) {
		body, err := json.Marshal(map[string]string{"language": language, "source": source, "stdin": stdin})
		if err != nil {
			return 0, sandbox.Result{}, err
		}
		req, err := http.NewRequestWithContext(ctx, "POST", srv.URL+"/api/v1/runs", strings.NewReader(string(body)))
		if err != nil {
			return 0, sandbox.Result{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, sandbox.Result{}, err
		}
		defer resp.Body.Close() //nolint:errcheck // Read-only.
		var res sandbox.Result
		err = json.NewDecoder(resp.Body).Decode(&res)
		return resp.StatusCode, res, err
	}

	t.Run("run", func(t *testing.T) {
		status, res, err := send(t.Context(), "cpp", "#include <iostream>\nint main(){int a,b;std::cin>>a>>b;std::cout<<a+b;}", "2 3")
		if err != nil || status != 200 || res.Status != sandbox.StatusOK || res.Stdout != "5" || res.MemoryKB == nil {
			t.Errorf("got %d %+v, %v", status, res, err)
		}
	})

	t.Run("client disconnect", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
		defer cancel()
		if _, _, err := send(ctx, "python", "import time; time.sleep(60)", ""); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want deadline exceeded", err)
		}
		start := time.Now()
		status, res, err := send(t.Context(), "python", "print(1)", "")
		if err != nil || status != 200 || res.Stdout != "1\n" {
			t.Errorf("next run: %d %+v, %v", status, res, err)
		}
		// Far less than the 8 s the abandoned program could have used.
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("next run waited %s", d)
		}
	})

	t.Run("overload", func(t *testing.T) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		counts := map[int]int{}
		for range 30 {
			wg.Go(func() {
				status, _, err := send(t.Context(), "python", "import time; time.sleep(0.3)", "")
				if err != nil {
					t.Error(err)
				}
				mu.Lock()
				defer mu.Unlock()
				counts[status]++
			})
		}
		wg.Wait()
		// One running and ten waiting at any time; the rest is rejected.
		if counts[200] < 11 || counts[503] == 0 || counts[200]+counts[503] != 30 {
			t.Errorf("statuses = %v", counts)
		}
		if status, res, err := send(t.Context(), "python", "print(1)", ""); err != nil || status != 200 || res.Stdout != "1\n" {
			t.Errorf("run after overload: %d %+v, %v", status, res, err)
		}
	})

	for _, box := range []string{"400", "401"} {
		if _, err := os.Stat("/var/local/lib/isolate/" + box); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("box %s still exists: %v", box, err)
		}
	}
}
