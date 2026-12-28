package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCheckKernel(t *testing.T) {
	for release, ok := range map[string]bool{
		"5.18.19-generic": false, "5.19.0": true, "4.20.1": false, "6.1.0-13-amd64": true, "unknown": false,
	} {
		if err := checkKernel(release); (err == nil) != ok {
			t.Errorf("%s: error = %v, want ok = %v", release, err, ok)
		}
	}
}

func TestCheckIsolateVersion(t *testing.T) {
	for out, ok := range map[string]bool{
		"The process isolator 2.7\nBuilt on 2026-12-28 from Git commit v2.7-3-g4d629ab": true,
		"The process isolator 2.7\nBuilt on 2026-12-28 from Git commit v2.7-2-gabcdef0": false,
		"The process isolator 2.7":  false,
		"The process isolator 2.8":  true,
		"The process isolator 2.10": true,
		"The process isolator 1.10": false,
		"something else":            false,
	} {
		if _, err := checkIsolateVersion(out); (err == nil) != ok {
			t.Errorf("%q: error = %v, want ok = %v", out, err, ok)
		}
	}
}

func TestCheckStorage(t *testing.T) {
	for mounts, ok := range map[string]bool{
		"tmpfs /var/local/lib/isolate tmpfs rw,nosuid,size=262144k 0 0\n": true,
		"tmpfs /var/local/lib/isolate tmpfs rw,nosuid 0 0\n":              false,
		"/dev/sda1 /var/local/lib/isolate ext4 rw 0 0\n":                  false,
		"tmpfs /tmp tmpfs rw,size=1k 0 0\n":                               false,
	} {
		if _, err := checkStorage(mounts); (err == nil) != ok {
			t.Errorf("%q: error = %v, want ok = %v", mounts, err, ok)
		}
	}
}

func TestReportPrintsFixForFailures(t *testing.T) {
	var out strings.Builder
	passed := report(t.Context(), &out, []check{
		{"good", func(context.Context) (string, error) { return "fine", nil }, "unused"},
		{"bad", func(context.Context) (string, error) { return "", errors.New("broken") }, "repair it"},
	})
	want := "[ ok ] good: fine\n[FAIL] bad: broken\n       Fix: repair it\n"
	if passed || out.String() != want {
		t.Errorf("passed = %v, output = %q, want false, %q", passed, out.String(), want)
	}
}
