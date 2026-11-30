// Package shutdown shares the process shutdown deadline across listeners and cleanup.
package shutdown

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type Budget struct {
	started chan struct{}
	end     func() time.Time
	reserve time.Duration
}

// New starts the clock on the first shutdown event, even if the server has
// been running for hours. The final quarter is reserved for resource cleanup.
func New(timeout time.Duration) *Budget {
	started := make(chan struct{})
	return &Budget{
		started: started,
		end: sync.OnceValue(func() time.Time {
			deadline := time.Now().Add(timeout)
			close(started)
			return deadline
		}),
		reserve: timeout / 4,
	}
}

func (b *Budget) DrainContext() (context.Context, context.CancelFunc) {
	return context.WithDeadline(context.Background(), b.end().Add(-b.reserve))
}

func (b *Budget) CleanupContext() (context.Context, context.CancelFunc) {
	return context.WithDeadline(context.Background(), b.end())
}

// Run bounds the process even if an operation such as sql.DB.Close blocks.
// A signal, listener failure, or normal transport exit can initiate shutdown.
func (b *Budget) Run(ctx context.Context, serve func() error) error {
	done := make(chan error, 1)
	go func() { done <- serve() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	case <-b.started:
	}
	cleanup, cancel := b.CleanupContext()
	defer cancel()
	select {
	case err := <-done:
		return err
	case <-cleanup.Done():
		return fmt.Errorf("process shutdown: %w", cleanup.Err())
	}
}
