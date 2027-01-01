package bootstrap

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestDWHMonitorFollowsTheConnection(t *testing.T) {
	var failing atomic.Bool
	failing.Store(true)
	monitor := startDWHMonitor(context.Background(), 10*time.Millisecond, func(context.Context) error {
		if failing.Load() {
			return errors.New("password authentication failed")
		}
		return nil
	})
	defer monitor.Close()

	waitFor := func(want bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for monitor.Ready() != want {
			if time.Now().After(deadline) {
				t.Fatalf("Ready() stayed %v, want %v", !want, want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	waitFor(false)
	failing.Store(false)
	waitFor(true)
	failing.Store(true)
	waitFor(false)
}

func TestNilDWHMonitorIsNotReady(t *testing.T) {
	var monitor *dwhMonitor
	if monitor.Ready() {
		t.Fatal("a missing monitor must not report the warehouse as available")
	}
	monitor.Close()
}
