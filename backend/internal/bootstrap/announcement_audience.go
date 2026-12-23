package bootstrap

import (
	"context"
	"sync"
	"time"

	"github.com/moh-sso-dashboard/internal/keycloak"
	models "github.com/moh-sso-dashboard/internal/model"
)

// announcementAudienceTTL is how long one realm-wide lookup is reused. A
// publish resolves its audience in one go (twice when SMS is on too), so a
// short window covers it without serving stale access for long.
const announcementAudienceTTL = 30 * time.Second

// announcementAudience answers the Announcements module's per-user questions
// from one realm-wide lookup, so working out an audience costs a few
// Keycloak calls instead of several per user in the realm, which ran past
// the server's 15-second limit.
type announcementAudience struct {
	listUsers   func(context.Context) ([]models.User, error)
	clientIndex func(context.Context) (map[string][]keycloak.ClientAccess, error)
	ttl         time.Duration
	now         func() time.Time

	mu       sync.Mutex
	users    map[string]models.User
	usersAt  time.Time
	access   map[string][]keycloak.ClientAccess
	accessAt time.Time
}

func newAnnouncementAudience(
	listUsers func(context.Context) ([]models.User, error),
	clientIndex func(context.Context) (map[string][]keycloak.ClientAccess, error),
) *announcementAudience {
	return &announcementAudience{listUsers: listUsers, clientIndex: clientIndex, ttl: announcementAudienceTTL, now: time.Now}
}

func (a *announcementAudience) fresh(at time.Time) bool {
	return !at.IsZero() && a.now().Sub(at) < a.ttl
}

// Users lists the realm's users, reusing a recent list.
func (a *announcementAudience) Users(ctx context.Context) ([]models.User, error) {
	byID, err := a.userIndex(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.User, 0, len(byID))
	for _, user := range byID {
		out = append(out, user)
	}
	return out, nil
}

// User finds one user in a recent list; ok is false when the list does not
// have them, so the caller can ask Keycloak directly.
func (a *announcementAudience) User(ctx context.Context, id string) (models.User, bool, error) {
	byID, err := a.userIndex(ctx)
	if err != nil {
		return models.User{}, false, err
	}
	user, ok := byID[id]
	return user, ok, nil
}

func (a *announcementAudience) userIndex(ctx context.Context) (map[string]models.User, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.users != nil && a.fresh(a.usersAt) {
		return a.users, nil
	}
	items, err := a.listUsers(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]models.User, len(items))
	for _, user := range items {
		byID[user.ID] = user
	}
	a.users, a.usersAt = byID, a.now()
	return byID, nil
}

// ClientAccess lists the clients a user holds a direct role in.
func (a *announcementAudience) ClientAccess(ctx context.Context, userID string) ([]keycloak.ClientAccess, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.access == nil || !a.fresh(a.accessAt) {
		access, err := a.clientIndex(ctx)
		if err != nil {
			return nil, err
		}
		a.access, a.accessAt = access, a.now()
	}
	return a.access[userID], nil
}
