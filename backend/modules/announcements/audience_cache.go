package announcements

import (
	"strings"
	"sync"
	"time"
)

// audienceCacheTTL is how long a group's members or a health context's people
// are reused for feed checks. A change of membership shows in feeds within
// this time; sending notifications always reads the host afresh.
const audienceCacheTTL = time.Minute

// audienceCacheLimit bounds the cache; past it, the cache starts empty again.
const audienceCacheLimit = 2000

type audienceCacheEntry struct {
	members map[string]struct{}
	expires time.Time
}

// audienceCache keeps recent audience expansions so that every feed read does
// not ask the host for the same group or health context again. Failed lookups
// are not kept.
type audienceCache struct {
	mu      sync.Mutex
	entries map[string]audienceCacheEntry
	now     func() time.Time
}

func newAudienceCache() *audienceCache {
	return &audienceCache{entries: map[string]audienceCacheEntry{}, now: time.Now}
}

// contains reports whether userID is in the audience stored under key,
// loading it with load when it is missing or stale.
func (c *audienceCache) contains(key, userID string, load func() ([]string, error)) (bool, error) {
	userID = strings.ToLower(strings.TrimSpace(userID))
	c.mu.Lock()
	entry, ok := c.entries[key]
	c.mu.Unlock()
	if !ok || !c.now().Before(entry.expires) {
		ids, err := load()
		if err != nil {
			return false, err
		}
		entry = audienceCacheEntry{members: make(map[string]struct{}, len(ids)), expires: c.now().Add(audienceCacheTTL)}
		for _, id := range ids {
			entry.members[strings.ToLower(strings.TrimSpace(id))] = struct{}{}
		}
		c.mu.Lock()
		if len(c.entries) >= audienceCacheLimit {
			c.entries = map[string]audienceCacheEntry{}
		}
		c.entries[key] = entry
		c.mu.Unlock()
	}
	_, member := entry.members[userID]
	return member, nil
}
