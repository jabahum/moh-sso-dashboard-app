package bootstrap

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog/log"
)

// dwhMonitor checks the data warehouse connection every interval, so /health
// can report it and a log line marks each change. The pool reconnects by
// itself; the monitor only observes.
type dwhMonitor struct {
	ready  atomic.Bool
	cancel context.CancelFunc
	done   chan struct{}
}

func startDWHMonitor(parent context.Context, interval time.Duration, ping func(context.Context) error) *dwhMonitor {
	ctx, cancel := context.WithCancel(parent)
	monitor := &dwhMonitor{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(monitor.done)
		first := true
		for {
			checkCtx, stop := context.WithTimeout(ctx, 5*time.Second)
			err := ping(checkCtx)
			stop()
			if ctx.Err() != nil {
				return
			}
			available := err == nil
			changed := monitor.ready.Swap(available) != available
			if first || changed {
				if available {
					log.Info().Msg("DWH database is available; data quality and issue tracker data are enabled")
				} else {
					// Database errors may contain connection metadata; say only that it failed.
					log.Warn().Msg("DWH database unavailable; portal remains available and connection will retry")
				}
			}
			first = false
			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}()
	return monitor
}

// Ready reports whether the last check reached the data warehouse.
func (m *dwhMonitor) Ready() bool { return m != nil && m.ready.Load() }

// Close stops the checks and waits for the last one to finish.
func (m *dwhMonitor) Close() {
	if m == nil {
		return
	}
	m.cancel()
	<-m.done
}
