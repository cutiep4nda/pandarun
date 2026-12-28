package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cutiep4nda/pandarun/internal/config"
)

func TestMetaOutcome(t *testing.T) {
	tests := []struct {
		name, data string
		want       Status
		wantErr    bool
	}{
		{name: "ok", data: "time:0.020\ntime-wall:0.021\ncg-mem:3540\nexitcode:0\n", want: StatusOK},
		{name: "non-zero exit", data: "exitcode:3\nstatus:RE\n", want: StatusRuntimeError},
		{name: "signal", data: "exitsig:11\nstatus:SG\n", want: StatusRuntimeError},
		{name: "timeout", data: "status:TO\nmessage:Time limit exceeded\nkilled:1\n", want: StatusTimeLimit},
		{name: "out of memory", data: "cg-oom-killed:1\nexitsig:9\nstatus:SG\n", want: StatusMemoryLimit},
		{name: "child out of memory", data: "cg-oom-killed:1\nexitcode:0\n", want: StatusMemoryLimit},
		{name: "internal", data: "status:XX\nmessage:broken\n", wantErr: true},
		{name: "unknown status", data: "status:ZZ\n", wantErr: true},
		{name: "empty", data: "", wantErr: true},
		{name: "bad number", data: "time:abc\n", wantErr: true},
		{name: "malformed", data: "nonsense\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := parseMeta(tt.data)
			var got Status
			if err == nil {
				got, err = m.outcome()
			}
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Errorf("got %q, %v; want %q, error = %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestParseMetaValues(t *testing.T) {
	m, err := parseMeta("time:1.2345\ntime-wall:2.000\nexitcode:7\nmessage:a:b\n")
	if err != nil {
		t.Fatal(err)
	}
	if *m.cpuMS != 1235 || *m.wallMS != 2000 || *m.exitCode != 7 || m.message != "a:b" {
		t.Errorf("got cpu %d, wall %d, exit %d, message %q", *m.cpuMS, *m.wallMS, *m.exitCode, m.message)
	}
	if m.memoryKB != nil || m.signal != nil {
		t.Error("missing values must be nil, not zero")
	}
}

func TestLimitedBuffer(t *testing.T) {
	b := &limitedBuffer{max: 5}
	for _, s := range []string{"abc", "de"} {
		if n, err := b.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	if b.truncated {
		t.Error("truncated at exactly the limit")
	}
	if n, _ := b.Write([]byte("fg")); n != 2 {
		t.Errorf("Write past the limit = %d, want 2", n)
	}
	if string(b.data) != "abcde" || !b.truncated {
		t.Errorf("data = %q, truncated = %v", b.data, b.truncated)
	}
}

func TestCopyProgram(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		setup func(program string) error
		ok    bool
		is    error
	}{
		{name: "regular file", ok: true, setup: func(p string) error { return os.WriteFile(p, []byte("x"), 0o755) }},
		{name: "symlink", setup: func(p string) error { return os.Symlink(secret, p) }},
		{name: "directory", setup: func(p string) error { return os.Mkdir(p, 0o755) }},
		{name: "missing", setup: func(string) error { return nil }},
		{name: "too large", is: errProgramTooLarge, setup: func(p string) error {
			return errors.Join(os.WriteFile(p, nil, 0o755), os.Truncate(p, maxProgramBytes+1))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			from, to := t.TempDir(), t.TempDir()
			if err := tt.setup(filepath.Join(from, config.ProgramFile)); err != nil {
				t.Fatal(err)
			}
			err := copyProgram(from, to)
			if (err == nil) != tt.ok || tt.is != nil && !errors.Is(err, tt.is) {
				t.Errorf("error = %v, want ok = %v", err, tt.ok)
			}
			if _, statErr := os.Lstat(filepath.Join(to, config.ProgramFile)); (statErr == nil) != tt.ok {
				t.Errorf("copied file exists = %v, want %v", statErr == nil, tt.ok)
			}
		})
	}
}
