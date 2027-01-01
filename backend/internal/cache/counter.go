package cache

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// Counter keeps counts and one-time claims in Redis, so every backend
// process sees the same ones.
type Counter struct {
	redis *redis.Client
}

// NewCounter returns a counter whose every call fails without a Redis client,
// so callers fall back to counting on their own.
func NewCounter(client *redis.Client) *Counter {
	return &Counter{redis: client}
}

var errNoRedis = errors.New("counter has no redis client")

// Incr adds one to key and returns the new count. The key expires window
// after its first count, so counts restart once a window has passed.
func (c *Counter) Incr(ctx context.Context, key string, window time.Duration) (int64, error) {
	if c == nil || c.redis == nil {
		return 0, errNoRedis
	}
	pipe := c.redis.TxPipeline()
	count := pipe.Incr(ctx, key)
	// In the same transaction as the count, so a key is never left without
	// an expiry.
	pipe.ExpireNX(ctx, key, window)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return count.Val(), nil
}

// Claim reports true to exactly one caller for key until ttl has passed.
func (c *Counter) Claim(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	if c == nil || c.redis == nil {
		return false, errNoRedis
	}
	return c.redis.SetNX(ctx, key, 1, ttl).Result()
}
