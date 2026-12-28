package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const (
	// ProgramFile is the file a compile command must produce. It is the only
	// file carried over into the run sandbox.
	ProgramFile = "program"
	// StdinFile holds the program's input inside the sandbox.
	StdinFile = "stdin"
)

var languageID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Language defines how to compile and run one language.
type Language struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	VersionCommand []string       `json:"version_command"`
	SourceFile     string         `json:"source_file"`
	Compile        []string       `json:"compile"`
	Run            []string       `json:"run"`
	Limits         LimitOverrides `json:"limits"`
}

// LimitOverrides lowers the global run limits for one language.
// Zero keeps the global limit.
type LimitOverrides struct {
	CPUSeconds  int `json:"cpu_seconds"`
	WallSeconds int `json:"wall_seconds"`
	MemoryMB    int `json:"memory_mb"`
	Processes   int `json:"processes"`
}

// RunLimits returns the global limits with the language's overrides applied.
func (l Language) RunLimits(global Limits) Limits {
	if l.Limits.CPUSeconds > 0 {
		global.CPU = time.Duration(l.Limits.CPUSeconds) * time.Second
	}
	if l.Limits.WallSeconds > 0 {
		global.Wall = time.Duration(l.Limits.WallSeconds) * time.Second
	}
	if l.Limits.MemoryMB > 0 {
		global.MemoryKB = l.Limits.MemoryMB * 1024
	}
	if l.Limits.Processes > 0 {
		global.Processes = l.Limits.Processes
	}
	return global
}

// LoadLanguages reads and validates the language file. Overrides may not
// exceed the global run limits.
func LoadLanguages(path string, global Limits) ([]Language, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // Read-only file.

	languages, err := parseLanguages(f, global)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return languages, nil
}

func parseLanguages(r io.Reader, global Limits) ([]Language, error) {
	var file struct {
		Languages []Language `json:"languages"`
	}
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after the top-level object")
	}
	if len(file.Languages) == 0 {
		return nil, errors.New("no languages defined")
	}
	seen := map[string]bool{}
	for i, l := range file.Languages {
		if err := l.validate(global); err != nil {
			return nil, fmt.Errorf("language %d (%q): %w", i+1, l.ID, err)
		}
		if seen[l.ID] {
			return nil, fmt.Errorf("language %d: duplicate id %q", i+1, l.ID)
		}
		seen[l.ID] = true
	}
	return file.Languages, nil
}

func (l Language) validate(global Limits) error {
	if !languageID.MatchString(l.ID) {
		return errors.New("id must use lowercase letters, digits, '-' and '_'")
	}
	if l.Name == "" {
		return errors.New("name is required")
	}
	switch l.SourceFile {
	case "", ".", "..", ProgramFile, StdinFile:
		return fmt.Errorf("source_file %q is empty or reserved", l.SourceFile)
	}
	if filepath.Base(l.SourceFile) != l.SourceFile {
		return errors.New("source_file must be a plain file name")
	}
	if err := absoluteCommand("version_command", l.VersionCommand); err != nil {
		return err
	}
	if l.Compile != nil {
		if err := absoluteCommand("compile", l.Compile); err != nil {
			return err
		}
	}
	if l.Compile == nil || len(l.Run) == 0 || l.Run[0] != "./"+ProgramFile {
		if err := absoluteCommand("run", l.Run); err != nil {
			return err
		}
	}

	o := l.Limits
	if o.CPUSeconds < 0 || o.WallSeconds < 0 || o.MemoryMB < 0 || o.Processes < 0 {
		return errors.New("limits must not be negative")
	}
	run := l.RunLimits(global)
	if run.CPU > global.CPU || run.Wall > global.Wall || run.MemoryKB > global.MemoryKB || run.Processes > global.Processes {
		return errors.New("limits must not exceed the global run limits")
	}
	return nil
}

// absoluteCommand rejects names that would need a PATH lookup, which the
// sandbox does not do.
func absoluteCommand(field string, command []string) error {
	if len(command) == 0 || !filepath.IsAbs(command[0]) {
		return fmt.Errorf("%s must start with an absolute path", field)
	}
	return nil
}
