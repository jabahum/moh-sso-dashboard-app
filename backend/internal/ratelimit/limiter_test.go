package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// unreachableRedis refuses every connection at once.
func unreachableRedis() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr: "127.0.0.1:1", DialTimeout: 50 * time.Millisecond, MaxRetries: -1,
	})
}

// With Redis down, the limit is still enforced instead of letting everything
// through.
func TestLimitsHoldWhileRedisIsDown(t *testing.T) {
	gin.SetMode(gin.TestMode)
	limiter := New(unreachableRedis())
	router := gin.New()
	router.POST("/login", MiddlewareForPolicy(limiter, Policy{Name: "login", Limit: 2, Window: time.Minute}), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	codes := []int{}
	for range 3 {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/login", nil))
		codes = append(codes, res.Code)
	}
	if codes[0] != http.StatusNoContent || codes[1] != http.StatusNoContent || codes[2] != http.StatusTooManyRequests {
		t.Fatalf("codes %v, want 204 204 429", codes)
	}
}

func TestMemoryWindowsStartAgainWhenTheWindowEnds(t *testing.T) {
	m := newMemoryWindows()
	now := time.Now()
	if ok, remaining, _ := m.allow("k", 1, time.Minute, now); !ok || remaining != 0 {
		t.Fatalf("first: %v %d", ok, remaining)
	}
	if ok, _, _ := m.allow("k", 1, time.Minute, now.Add(time.Second)); ok {
		t.Fatal("second within the window was allowed")
	}
	if ok, _, _ := m.allow("k", 1, time.Minute, now.Add(61*time.Second)); !ok {
		t.Fatal("first in the next window was refused")
	}
	if ok, _, _ := m.allow("other", 1, time.Minute, now.Add(3*time.Minute)); !ok || len(m.windows) != 1 {
		t.Fatalf("finished windows were not dropped: %d left", len(m.windows))
	}
}
