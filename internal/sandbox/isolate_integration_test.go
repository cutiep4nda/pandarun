//go:build integration

package sandbox

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cutiep4nda/pandarun/internal/config"
)

var (
	testRun     = config.Limits{CPU: time.Second, Wall: 3 * time.Second, MemoryKB: 128 << 10, Processes: 32, OutputBytes: 64 << 10}
	testCompile = config.Limits{CPU: 15 * time.Second, Wall: 30 * time.Second, MemoryKB: 512 << 10, Processes: 32, OutputBytes: 64 << 10}
	// nextBox starts far from the boxes used by a running server.
	nextBox atomic.Int64
)

func init() { nextBox.Store(500) }

// newRunner returns a runner with one slot, so consecutive runs share boxes.
func newRunner(t *testing.T) *Isolate {
	t.Helper()
	s := NewIsolate(testRun, testCompile, int(nextBox.Add(2)), 1)
	if err := s.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}

func languages(t *testing.T) map[string]config.Language {
	t.Helper()
	list, err := config.LoadLanguages("../../configs/languages.json", testRun)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]config.Language{}
	for _, l := range list {
		byID[l.ID] = l
	}
	return byID
}

func run(t *testing.T, s *Isolate, lang config.Language, source, stdin string) Result {
	t.Helper()
	res, err := s.Run(t.Context(), Request{Language: lang, Source: source, Stdin: stdin})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func requireMeasured(t *testing.T, res Result) {
	t.Helper()
	if res.CPUMS == nil || res.WallMS == nil || res.MemoryKB == nil || *res.MemoryKB == 0 {
		t.Errorf("time or memory not reported: %+v", res)
	}
}

func TestLanguages(t *testing.T) {
	sources := map[string]struct{ echo, fail string }{
		"python":     {"print('hi ' + input())", "raise SystemExit(3)"},
		"javascript": {"console.log('hi ' + require('fs').readFileSync(0, 'utf8').trim())", "process.exit(3)"},
		"c":          {"#include <stdio.h>\nint main(void){char s[9];scanf(\"%8s\",s);printf(\"hi %s\\n\",s);}", "int main(void){return 3;}"},
		"cpp":        {"#include <iostream>\nint main(){std::string s;std::cin>>s;std::cout<<\"hi \"<<s<<\"\\n\";}", "int main(){return 3;}"},
	}
	for id, lang := range languages(t) {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			src, ok := sources[id]
			if !ok {
				t.Fatalf("no test program for %s", id)
			}
			s := newRunner(t)
			if version, err := s.Version(t.Context(), lang); err != nil || version == "" {
				t.Fatalf("Version = %q, %v", version, err)
			}
			res := run(t, s, lang, src.echo, "panda\n")
			if res.Status != StatusOK || res.Stdout != "hi panda\n" || res.ExitCode == nil || *res.ExitCode != 0 {
				t.Errorf("echo: %+v", res)
			}
			requireMeasured(t, res)
			res = run(t, s, lang, src.fail, "")
			if res.Status != StatusRuntimeError || res.ExitCode == nil || *res.ExitCode != 3 {
				t.Errorf("fail: %+v", res)
			}
			requireMeasured(t, res)
			if len(lang.Compile) > 0 {
				res = run(t, s, lang, "int main( {", "")
				if res.Status != StatusCompileError || res.CompileOutput == "" {
					t.Errorf("compile error: %+v", res)
				}
				if res.CPUMS != nil || res.WallMS != nil || res.MemoryKB != nil || res.ExitCode != nil {
					t.Errorf("compile error must not report run values: %+v", res)
				}
			}
		})
	}
}

func TestCompilerMemoryIsExcluded(t *testing.T) {
	t.Parallel()
	// The compiler needs far more than 32 MB for this header; the program does not.
	res := run(t, newRunner(t), languages(t)["cpp"], "#include <bits/stdc++.h>\nint main(){}", "")
	if res.Status != StatusOK || res.MemoryKB == nil || *res.MemoryKB > 32<<10 {
		t.Errorf("status = %s, memory = %v", res.Status, res.MemoryKB)
	}
}

func TestHugeProgramIsCompileError(t *testing.T) {
	t.Parallel()
	res := run(t, newRunner(t), languages(t)["c"], "char a[40<<20]={1};int main(void){return a[1];}", "")
	if res.Status != StatusCompileError || !strings.Contains(res.CompileOutput, "exceeds") {
		t.Errorf("%+v", res)
	}
}

func TestSignalIsReported(t *testing.T) {
	t.Parallel()
	res := run(t, newRunner(t), languages(t)["c"], "#include <stdlib.h>\nint main(void){abort();}", "")
	if res.Status != StatusRuntimeError || res.Signal == nil || *res.Signal != 6 || res.ExitCode != nil {
		t.Errorf("%+v", res)
	}
}

func TestAbuse(t *testing.T) {
	python := languages(t)["python"]
	status := func(want Status) func(*testing.T, Result) {
		return func(t *testing.T, res Result) {
			if res.Status != want {
				t.Errorf("status = %s, want %s: %.300s", res.Status, want, res.Stderr)
			}
			requireMeasured(t, res)
		}
	}
	// A port that is open on the host, so a refused connection proves isolation.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)

	tests := []struct {
		name, source string
		check        func(*testing.T, Result)
	}{
		{"infinite loop", "while True: pass", status(StatusTimeLimit)},
		{"sleep past wall time", "import time; time.sleep(60)", status(StatusTimeLimit)},
		{"process limit", `import os, signal
n = 1
try:
  while n < 100:
    if os.fork() == 0: signal.pause()
    n += 1
except OSError: pass
print(n)`, func(t *testing.T, res Result) {
			if res.Stdout != strconv.Itoa(testRun.Processes)+"\n" {
				t.Errorf("processes = %q, want %d", res.Stdout, testRun.Processes)
			}
		}},
		{"memory exhaustion", "x = bytearray(1 << 30)", status(StatusMemoryLimit)},
		{"memory exhaustion in child", "import os\nif os.fork() == 0: x = bytearray(1 << 30)\nos.wait()", status(StatusMemoryLimit)},
		{"endless output", "while True: print('x' * 1000)", func(t *testing.T, res Result) {
			status(StatusTimeLimit)(t, res)
			if !res.Truncated || len(res.Stdout) != testRun.OutputBytes {
				t.Errorf("truncated = %v, stdout = %d bytes", res.Truncated, len(res.Stdout))
			}
		}},
		{"disk filling", "i = 0\nwhile True:\n  open(f'/tmp/{i}', 'wb').write(b'x' * (1 << 20)); i += 1", status(StatusMemoryLimit)},
		{"network access", `import socket
for address in (("1.1.1.1", 53), ("127.0.0.1", ` + port + `)):
  try:
    s = socket.socket(); s.settimeout(0.3); s.connect(address); print("connected")
  except OSError as e: print("blocked")`, func(t *testing.T, res Result) {
			if res.Stdout != "blocked\nblocked\n" {
				t.Errorf("stdout = %q, stderr = %q", res.Stdout, res.Stderr)
			}
		}},
		{"reading host files", `import os
for p in ("/etc/passwd", "/etc/shadow", "/home", "/root", "/var", "/run", "/sys", "/proc/1/environ"):
  try:
    print("LEAK", p, os.listdir(p) if os.path.isdir(p) else open(p).read())
  except OSError: pass
print(sorted(os.environ))`, func(t *testing.T, res Result) {
			if strings.Contains(res.Stdout, "LEAK") || strings.Contains(res.Stdout, "USER") || res.Status != StatusOK {
				t.Errorf("status = %s, stdout = %q", res.Status, res.Stdout)
			}
		}},
		{"leftovers", `import os, sys
for d in ("/box", "/tmp", "/dev/shm"):
  try: open(d + "/leftover", "w").write("x")
  except OSError: pass
if os.fork() == 0:
  os.setsid(); os.execv(sys.executable, [sys.executable, "-c", "import time; time.sleep(60)", "leftover"])`, status(StatusOK)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := newRunner(t)
			tt.check(t, run(t, s, python, tt.source, ""))
			requireClean(t, s, python)
		})
	}
	t.Run("fork bomb", func(t *testing.T) {
		t.Parallel()
		s := newRunner(t)
		res := run(t, s, languages(t)["c"], "#include <unistd.h>\nint main(void){for(;;)fork();}", "")
		// Failed forks still use kernel memory for a moment, so either limit can come first.
		if res.Status != StatusTimeLimit && res.Status != StatusMemoryLimit {
			t.Errorf("status = %s", res.Status)
		}
		requireMeasured(t, res)
		requireClean(t, s, python)
	})
}

// requireClean checks that the same boxes still serve a normal, clean run.
func requireClean(t *testing.T, s *Isolate, python config.Language) {
	t.Helper()
	res := run(t, s, python, `import glob, os
print([p for d in ("/box", "/tmp", "/dev/shm") for p in glob.glob(d + "/*")])
print(len([p for p in os.listdir("/proc") if p.isdigit()]))`, "")
	if res.Status != StatusOK || !strings.HasPrefix(res.Stdout, "['/box/") || strings.Contains(res.Stdout, "leftover") {
		t.Errorf("normal run after abuse: %+v", res)
	}
	// The program must see no process but itself.
	if !strings.HasSuffix(res.Stdout, "]\n1\n") {
		t.Errorf("unexpected processes: %q", res.Stdout)
	}
}

func TestCancelStopsProgramAndCleansUp(t *testing.T) {
	t.Parallel()
	s := newRunner(t)
	python := languages(t)["python"]
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := s.Run(ctx, Request{Language: python, Source: "import time; time.sleep(60)"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want deadline exceeded", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("cancel took %s", d)
	}
	for _, box := range s.boxes {
		if _, err := os.Stat("/var/local/lib/isolate/" + strconv.Itoa(box)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("box %d still exists: %v", box, err)
		}
	}
	if res := run(t, s, python, "print(1)", ""); res.Status != StatusOK {
		t.Errorf("run after cancel: %+v", res)
	}
}

func TestStartRemovesStaleBoxes(t *testing.T) {
	t.Parallel()
	s := newRunner(t)
	dir, err := prepare(t.Context(), s.boxes[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stale box still exists: %v", err)
	}
}
