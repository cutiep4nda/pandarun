// Package queue bounds how much work runs and waits at once.
package queue

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Reasons why Do did not start the work.
var (
	ErrFull    = errors.New("queue is full")
	ErrTimeout = errors.New("waited too long in the queue")
	ErrClosed  = errors.New("queue is closed")
)

// Queue runs work in its callers' goroutines, in order of arrival.
type Queue struct {
	admitted chan struct{} // Running and waiting callers.
	running  chan struct{}
	maxWait  time.Duration
	closed   chan struct{}
	close    sync.Once
}

// New returns a queue that runs up to workers calls at once while up to length
// others wait, each for at most maxWait.
func New(workers, length int, maxWait time.Duration) *Queue {
	return &Queue{
		admitted: make(chan struct{}, workers+length),
		running:  make(chan struct{}, workers),
		maxWait:  maxWait,
		closed:   make(chan struct{}),
	}
}

// Do waits for a free worker and calls work. An error means work was not called.
func (q *Queue) Do(ctx context.Context, work func()) error {
	select {
	case q.admitted <- struct{}{}:
		defer func() { <-q.admitted }()
	default:
		return ErrFull
	}

	timer := time.NewTimer(q.maxWait)
	defer timer.Stop()
	select {
	case q.running <- struct{}{}:
		defer func() { <-q.running }()
	case <-q.closed:
		return ErrClosed
	case <-timer.C:
		return ErrTimeout
	case <-ctx.Done():
		return ctx.Err()
	}

	// select picks at random when several cases are ready.
	select {
	case <-q.closed:
		return ErrClosed
	default:
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	work()
	return nil
}

// Close rejects waiting and future calls. Running work continues.
func (q *Queue) Close() { q.close.Do(func() { close(q.closed) }) }
