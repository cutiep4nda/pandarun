package sandbox

import "context"

// Fake is a Runner for tests. It never executes anything.
type Fake struct {
	ReadyErr error
	Result   Result
	RunErr   error
}

// Ready returns ReadyErr.
func (f Fake) Ready(context.Context) error { return f.ReadyErr }

// Run returns Result and RunErr.
func (f Fake) Run(context.Context, Request) (Result, error) { return f.Result, f.RunErr }
