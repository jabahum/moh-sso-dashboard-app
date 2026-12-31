package authz

import (
	"context"
	"errors"
	"testing"
	"time"
)

type countingResolver struct {
	calls int
	err   error
}

func (r *countingResolver) Resolve(context.Context, []string, map[string][]string) (ResolvedAccess, error) {
	r.calls++
	if r.err != nil {
		return ResolvedAccess{}, r.err
	}
	return ResolvedAccess{Permissions: []Permission{"systems:read"}, Systems: []SystemAccess{{ClientID: "clims", Roles: []string{"clims_access"}}}}, nil
}

func TestCachedResolverReusesARoleSetUntilItExpiresOrChanges(t *testing.T) {
	next := &countingResolver{}
	now := time.Unix(0, 0)
	cache := NewCachedResolver(next, 10*time.Second)
	cache.now = func() time.Time { return now }
	ctx := context.Background()

	first, _ := cache.Resolve(ctx, []string{"user", "Admin"}, map[string][]string{"clims": {"clims_access"}})
	// Same roles in another order and case: the same answer, not another lookup.
	if _, err := cache.Resolve(ctx, []string{"admin", "user"}, map[string][]string{"CLIMS": {"CLIMS_ACCESS"}}); err != nil || next.calls != 1 {
		t.Fatalf("calls %d, err %v", next.calls, err)
	}
	// A caller changing its copy does not change the cache.
	first.Systems[0].Roles[0] = "changed"
	again, _ := cache.Resolve(ctx, []string{"user", "admin"}, map[string][]string{"clims": {"clims_access"}})
	if again.Systems[0].Roles[0] != "clims_access" {
		t.Fatal("the cached answer was changed through a returned copy")
	}
	// Other roles are looked up.
	_, _ = cache.Resolve(ctx, []string{"user"}, nil)
	if next.calls != 2 {
		t.Fatalf("calls %d", next.calls)
	}
	// An RBAC change drops every answer.
	InvalidateCachedAccess()
	_, _ = cache.Resolve(ctx, []string{"user"}, nil)
	if next.calls != 3 {
		t.Fatalf("after invalidation: calls %d", next.calls)
	}
	// And answers expire.
	now = now.Add(11 * time.Second)
	_, _ = cache.Resolve(ctx, []string{"user"}, nil)
	if next.calls != 4 {
		t.Fatalf("after expiry: calls %d", next.calls)
	}
}

func TestCachedResolverNeverCachesAFailure(t *testing.T) {
	next := &countingResolver{err: errors.New("database down")}
	cache := NewCachedResolver(next, time.Minute)
	for i := 0; i < 2; i++ {
		if _, err := cache.Resolve(context.Background(), []string{"user"}, nil); err == nil {
			t.Fatal("the failure was hidden")
		}
	}
	if next.calls != 2 {
		t.Fatalf("a failure was cached: calls %d", next.calls)
	}
}
