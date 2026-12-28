package config

import (
	"strings"
	"testing"
	"time"
)

var testLimits = Limits{CPU: 3 * time.Second, Wall: 8 * time.Second, MemoryKB: 128 << 10, Processes: 32}

func TestShippedLanguagesAreValid(t *testing.T) {
	languages, err := LoadLanguages("../../configs/languages.json", testLimits)
	if err != nil {
		t.Fatal(err)
	}
	if len(languages) != 4 {
		t.Errorf("got %d languages, want 4", len(languages))
	}
}

func TestParseLanguagesRejects(t *testing.T) {
	const valid = `{"id":"x","name":"X","version_command":["/bin/x"],"source_file":"main.x","run":["/bin/x"]}`
	wrap := func(s string) string { return `{"languages":[` + s + `]}` }
	if _, err := parseLanguages(strings.NewReader(wrap(valid)), testLimits); err != nil {
		t.Fatalf("valid language rejected: %v", err)
	}
	change := func(old, replacement string) string {
		if !strings.Contains(valid, old) {
			t.Fatalf("%q not in the valid language", old)
		}
		return wrap(strings.Replace(valid, old, replacement, 1))
	}
	tests := map[string]string{
		"empty list":           wrap(""),
		"duplicate id":         wrap(valid + "," + valid),
		"trailing data":        wrap(valid) + "{}",
		"unknown field":        change(`"name"`, `"nmae":"","name"`),
		"bad id":               change(`"id":"x"`, `"id":"../x"`),
		"missing name":         change(`"X"`, `""`),
		"source path":          change(`main.x`, `../main.x`),
		"reserved source":      change(`main.x`, `stdin`),
		"relative run":         change(`"run":["/bin/x"]`, `"run":["x"]`),
		"empty run":            change(`"run":["/bin/x"]`, `"run":[]`),
		"program, no compile":  change(`"run":["/bin/x"]`, `"run":["./program"]`),
		"empty compile":        change(`"run"`, `"compile":[],"run"`),
		"limit above global":   change(`"run"`, `"limits":{"memory_mb":129},"run"`),
		"negative limit":       change(`"run"`, `"limits":{"cpu_seconds":-1},"run"`),
		"shell string command": change(`["/bin/x"],"source`, `"/bin/x","source`),
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := parseLanguages(strings.NewReader(input), testLimits); err == nil {
				t.Error("accepted, want an error")
			}
		})
	}
}

func TestRunLimits(t *testing.T) {
	got := Language{Limits: LimitOverrides{CPUSeconds: 1, MemoryMB: 64}}.RunLimits(testLimits)
	want := testLimits
	want.CPU, want.MemoryKB = time.Second, 64<<10
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
