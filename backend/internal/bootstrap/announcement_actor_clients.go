package bootstrap

import (
	"context"
	"sync"
	"time"

	"github.com/moh-sso-dashboard/internal/keycloak"
)

// actorClientTTL is how long a person's client assignments are reused for the
// announcement feed. Without it every feed read asked Keycloak.
const actorClientTTL = time.Minute

// actorClientLimit bounds the cache; past it, the cache starts empty again.
const actorClientLimit = 5000

type actorClientEntry struct {
	ids     []string
	expires time.Time
}

// actorClientCache keeps recent client-role lookups per user. Failed lookups
// are not kept.
type actorClientCache struct {
	mu      sync.Mutex
	entries map[string]actorClientEntry
	now     func() time.Time
	load    func(context.Context, string) ([]keycloak.UserClientRoleAssignment, error)
}

func newActorClientCache(load func(context.Context, string) ([]keycloak.UserClientRoleAssignment, error)) *actorClientCache {
	return &actorClientCache{entries: map[string]actorClientEntry{}, now: time.Now, load: load}
}

// clientIDs returns both identifiers of every client the user holds a role in.
func (c *actorClientCache) clientIDs(ctx context.Context, userID string) ([]string, error) {
	c.mu.Lock()
	entry, ok := c.entries[userID]
	c.mu.Unlock()
	if ok && c.now().Before(entry.expires) {
		return entry.ids, nil
	}
	assignments, err := c.load(ctx, userID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, 2*len(assignments))
	for _, assignment := range assignments {
		if len(assignment.Roles) > 0 {
			ids = append(ids, assignment.Id, assignment.ClientID)
		}
	}
	c.mu.Lock()
	if len(c.entries) >= actorClientLimit {
		c.entries = map[string]actorClientEntry{}
	}
	c.entries[userID] = actorClientEntry{ids: ids, expires: c.now().Add(actorClientTTL)}
	c.mu.Unlock()
	return ids, nil
}
