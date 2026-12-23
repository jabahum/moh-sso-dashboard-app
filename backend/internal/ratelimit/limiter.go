package ratelimit

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type Limiter struct {
	redis *redis.Client
	// local keeps limits in force while Redis cannot be reached, so an outage
	// does not switch them off. Counts are per backend process.
	local *memoryWindows

	warnMu     sync.Mutex
	lastWarned time.Time
}

// Available reports whether the rate-store capability is configured.
func (l *Limiter) Available() bool { return l != nil && l.redis != nil }

func New(redis *redis.Client) *Limiter {
	return &Limiter{redis: redis, local: newMemoryWindows()}
}

// Allow counts one request against key and reports whether it is within
// limit for the current window. When Redis fails, the request is counted in
// this process instead; err is still returned so callers can tell.
func (l *Limiter) Allow(
	ctx context.Context,
	key string,
	limit int,
	window time.Duration,
) (allowed bool, remaining int, reset time.Time, err error) {
	pipe := l.redis.TxPipeline()
	count := pipe.Incr(ctx, key)
	// Set in the same transaction as the count, so a key can never be left
	// without an expiry and block its caller for good.
	pipe.ExpireNX(ctx, key, window)
	ttl := pipe.PTTL(ctx, key)

	if _, err = pipe.Exec(ctx); err != nil {
		l.warnRedisDown(err)
		allowed, remaining, reset = l.local.allow(key, limit, window, time.Now())
		return allowed, remaining, reset, err
	}

	reset = time.Now().Add(window)
	if ttl.Val() > 0 {
		reset = time.Now().Add(ttl.Val())
	}
	remaining = max(limit-int(count.Val()), 0)
	allowed = count.Val() <= int64(limit)
	return allowed, remaining, reset, nil
}

func (l *Limiter) warnRedisDown(err error) {
	l.warnMu.Lock()
	defer l.warnMu.Unlock()
	if time.Since(l.lastWarned) < time.Minute {
		return
	}
	l.lastWarned = time.Now()
	log.Printf("rate limiter: Redis unavailable (%v); counting requests in this process until it is back", err)
}

// memoryWindows is a fixed-window counter held in memory.
type memoryWindows struct {
	mu        sync.Mutex
	windows   map[string]memoryWindow
	lastSwept time.Time
}

type memoryWindow struct {
	count int
	reset time.Time
}

func newMemoryWindows() *memoryWindows {
	return &memoryWindows{windows: map[string]memoryWindow{}}
}

func (m *memoryWindows) allow(key string, limit int, window time.Duration, now time.Time) (bool, int, time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Drop finished windows now and then, so the map does not grow without end.
	if now.Sub(m.lastSwept) > time.Minute {
		for k, w := range m.windows {
			if !now.Before(w.reset) {
				delete(m.windows, k)
			}
		}
		m.lastSwept = now
	}

	w := m.windows[key]
	if !now.Before(w.reset) {
		w = memoryWindow{reset: now.Add(window)}
	}
	w.count++
	m.windows[key] = w
	return w.count <= limit, max(limit-w.count, 0), w.reset
}
