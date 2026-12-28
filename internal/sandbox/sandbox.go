// Package sandbox runs untrusted programs in isolation.
package sandbox

import (
	"context"

	"github.com/cutiep4nda/pandarun/internal/config"
)

// Status is the outcome of a run.
type Status string

// Outcomes. Runners return an error instead of StatusInternalError.
const (
	StatusOK            Status = "ok"
	StatusCompileError  Status = "compile_error"
	StatusRuntimeError  Status = "runtime_error"
	StatusTimeLimit     Status = "time_limit"
	StatusMemoryLimit   Status = "memory_limit"
	StatusInternalError Status = "internal_error"
)

// Request is one program to run.
type Request struct {
	Language config.Language
	Source   string
	Stdin    string
}

// Result describes a finished run. Nil fields do not apply or could not be measured.
type Result struct {
	Status        Status `json:"status"`
	Stdout        string `json:"stdout"`
	Stderr        string `json:"stderr"`
	CompileOutput string `json:"compile_output"`
	ExitCode      *int   `json:"exit_code"`
	Signal        *int   `json:"signal"`
	CPUMS         *int64 `json:"cpu_ms"`
	WallMS        *int64 `json:"wall_ms"`
	MemoryKB      *int64 `json:"memory_kb"`
	// Truncated reports that some output exceeded its limit.
	Truncated bool `json:"truncated"`
}

// Runner runs untrusted programs.
type Runner interface {
	// Ready returns an error if programs cannot be run. It must be cheap.
	Ready(ctx context.Context) error
	// Run executes a program. An error means the sandbox failed, not the program.
	Run(ctx context.Context, req Request) (Result, error)
}
