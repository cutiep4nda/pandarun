package queue

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// occupy fills one worker until the returned function is called.
func occupy(t *testing.T, q *Queue) func() {
	t.Helper()
	release := make(chan struct{})
	go func() {
		if err := q.Do(context.Background(), func() { <-release }); err != nil {
			t.Error(err)
		}
	}()
	synctest.Wait()
	return func() { close(release); synctest.Wait() }
}

func TestLimitsRunningAndWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := New(2, 3, time.Minute)
		var active, peak, done, full atomic.Int32
		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() {
				err := q.Do(t.Context(), func() {
					if n := active.Add(1); n > peak.Load() {
						peak.Store(n)
					}
					time.Sleep(time.Second)
					active.Add(-1)
					done.Add(1)
				})
				if errors.Is(err, ErrFull) {
					full.Add(1)
				} else if err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if peak.Load() != 2 || done.Load() != 5 || full.Load() != 5 {
			t.Errorf("peak = %d, done = %d, full = %d; want 2, 5, 5", peak.Load(), done.Load(), full.Load())
		}
	})
}

func TestWaitingEnds(t *testing.T) {
	tests := []struct {
		name string
		stop func(q *Queue, cancel func())
		want error
	}{
		{"timeout", func(*Queue, func()) { time.Sleep(time.Minute) }, ErrTimeout},
		{"canceled", func(_ *Queue, cancel func()) { cancel() }, context.Canceled},
		{"closed", func(q *Queue, _ func()) { q.Close() }, ErrClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				q := New(1, 1, time.Minute)
				release := occupy(t, q)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				got := make(chan error, 1)
				go func() { got <- q.Do(ctx, func() { t.Error("work ran") }) }()
				synctest.Wait()
				tt.stop(q, cancel)
				if err := <-got; !errors.Is(err, tt.want) {
					t.Errorf("error = %v, want %v", err, tt.want)
				}
				release()
				if len(q.admitted) != 0 || len(q.running) != 0 {
					t.Errorf("slots leaked: admitted = %d, running = %d", len(q.admitted), len(q.running))
				}
			})
		})
	}
}

func TestPanicFreesSlot(t *testing.T) {
	q := New(1, 1, time.Second)
	func() {
		defer func() { _ = recover() }()
		_ = q.Do(t.Context(), func() { panic("boom") })
	}()
	if err := q.Do(t.Context(), func() {}); err != nil {
		t.Error(err)
	}
}
