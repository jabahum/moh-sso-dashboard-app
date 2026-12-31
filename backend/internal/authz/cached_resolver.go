package authz

import (
	"context"

	"github.com/gin-gonic/gin"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// AccessCacheTTL is how long a role set's resolved access is reused. Every
// request resolves access, and many users share the same roles; the portal's
// own RBAC writes clear the cache at once, so this bounds only how long another
// replica keeps an older answer.
const AccessCacheTTL = 10 * time.Second

const maxCachedRoleSets = 10_000

// accessGeneration changes whenever the portal's RBAC data changes; entries
// from an older generation are not used.
var accessGeneration atomic.Uint64

// InvalidateCachedAccess drops every cached answer in this process. Call it
// after any change to roles, permissions, access roles or applications.
func InvalidateCachedAccess() {
	accessGeneration.Add(1)
}

// AccessGeneration identifies the current state of the portal's access data;
// it changes on every InvalidateCachedAccess.
func AccessGeneration() uint64 {
	return accessGeneration.Load()
}

// InvalidateAccessOnWrite clears cached access after every request on the
// route group that is not a read: any of them may change who can do or open
// what.
func InvalidateAccessOnWrite() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if c.Request.Method != "GET" && c.Request.Method != "HEAD" {
			InvalidateCachedAccess()
		}
	}
}

type cachedAccess struct {
	access     ResolvedAccess
	expires    time.Time
	generation uint64
}

// CachedResolver remembers what a role set resolves to for AccessCacheTTL.
// Errors are never cached.
type CachedResolver struct {
	next    PermissionResolver
	ttl     time.Duration
	now     func() time.Time
	mu      sync.Mutex
	entries map[string]cachedAccess
}

func NewCachedResolver(next PermissionResolver, ttl time.Duration) *CachedResolver {
	return &CachedResolver{next: next, ttl: ttl, now: time.Now, entries: map[string]cachedAccess{}}
}

func (r *CachedResolver) Resolve(ctx context.Context, realmRoles []string, clientRoles map[string][]string) (ResolvedAccess, error) {
	key := roleSetKey(realmRoles, clientRoles)
	generation := accessGeneration.Load()
	r.mu.Lock()
	entry, ok := r.entries[key]
	r.mu.Unlock()
	if ok && entry.generation == generation && r.now().Before(entry.expires) {
		return cloneAccess(entry.access), nil
	}
	access, err := r.next.Resolve(ctx, realmRoles, clientRoles)
	if err != nil {
		return ResolvedAccess{}, err
	}
	r.mu.Lock()
	if len(r.entries) >= maxCachedRoleSets {
		r.entries = map[string]cachedAccess{}
	}
	r.entries[key] = cachedAccess{access: cloneAccess(access), expires: r.now().Add(r.ttl), generation: generation}
	r.mu.Unlock()
	return access, nil
}

// roleSetKey names a role set independently of order and case.
func roleSetKey(realmRoles []string, clientRoles map[string][]string) string {
	var b strings.Builder
	b.WriteString(strings.Join(sortedRoles(realmRoles), ","))
	clients := make([]string, 0, len(clientRoles))
	for client := range clientRoles {
		clients = append(clients, client)
	}
	sort.Strings(clients)
	for _, client := range clients {
		roles := sortedRoles(clientRoles[client])
		if len(roles) == 0 {
			continue
		}
		b.WriteString("|")
		b.WriteString(strings.ToLower(strings.TrimSpace(client)))
		b.WriteString("=")
		b.WriteString(strings.Join(roles, ","))
	}
	return b.String()
}

func sortedRoles(roles []string) []string {
	out := NormalizeRoles(roles)
	sort.Strings(out)
	return out
}

func cloneAccess(access ResolvedAccess) ResolvedAccess {
	out := ResolvedAccess{Permissions: slices.Clone(access.Permissions), Systems: make([]SystemAccess, len(access.Systems))}
	for i, system := range access.Systems {
		system.Roles = slices.Clone(system.Roles)
		out.Systems[i] = system
	}
	return out
}
