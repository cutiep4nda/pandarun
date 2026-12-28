package sandbox

import "context"

// Fake is a Runner for tests. It never executes anything.
type Fake struct {
	ReadyErr error
	// RunFunc is called by Run and must be set if Run is used.
	RunFunc func(ctx context.Context, req Request) (Result, error)
}

// Ready returns ReadyErr.
func (f Fake) Ready(context.Context) error { return f.ReadyErr }

// Run calls RunFunc.
func (f Fake) Run(ctx context.Context, req Request) (Result, error) { return f.RunFunc(ctx, req) }
