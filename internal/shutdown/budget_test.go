package shutdown

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestDrainAndCleanupShareDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		budget := New(8 * time.Second)
		time.Sleep(time.Hour) // Serving time is outside the shutdown budget.
		start := time.Now()
		drain, cancelDrain := budget.DrainContext()
		defer cancelDrain()
		<-drain.Done()
		if elapsed := time.Since(start); elapsed != 6*time.Second {
			t.Fatalf("drain lasted %v, want 6s", elapsed)
		}

		cleanup, cancelCleanup := budget.CleanupContext()
		defer cancelCleanup()
		<-cleanup.Done()
		if elapsed := time.Since(start); elapsed != 8*time.Second {
			t.Fatalf("drain and cleanup lasted %v, want 8s", elapsed)
		}
	})
}

func TestRunBoundsBlockedShutdown(t *testing.T) {
	for _, trigger := range []string{"signal", "transport exit"} {
		t.Run(trigger, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				release := make(chan struct{})
				defer close(release)
				budget := New(3 * time.Second)
				start := time.Now()
				err := budget.Run(ctx, func() error {
					if trigger == "signal" {
						cancel()
					} else {
						_, finish := budget.CleanupContext()
						defer finish()
					}
					<-release // A database close or transport that does not return.
					return nil
				})
				if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != 3*time.Second {
					t.Fatalf("shutdown returned %v after %v, want deadline exceeded after 3s", err, time.Since(start))
				}
			})
		})
	}
}
