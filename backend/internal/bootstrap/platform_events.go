package bootstrap

import (
	"context"
	"database/sql"
	"log"

	"github.com/moh-sso-dashboard/internal/config"
	platformfeature "github.com/moh-sso-dashboard/internal/features/platform"
	rbacfeature "github.com/moh-sso-dashboard/internal/features/rbac"
	userfeature "github.com/moh-sso-dashboard/internal/features/users"
	"github.com/moh-sso-dashboard/internal/identityreconcile"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/quiethours"
)

// userApplicationFinder lists the applications a person can open
// (rbac.Service).
type userApplicationFinder interface {
	ApplicationsForUser(ctx context.Context, userID string, directClientRoles map[string][]string) ([]string, error)
}

// userRoleReader reads a person's direct roles (keycloak.KeyAdminClient).
type userRoleReader interface {
	GetUserRoleMappings(ctx context.Context, userID string) ([]string, map[string][]string, error)
}

// platformAccountEvents turns account changes into portal events for the
// subscribed applications the person uses.
type platformAccountEvents struct {
	applications userApplicationFinder
	roles        userRoleReader
	sink         platformfeature.EventSink
}

// platformEventHooks is both the account and the group access hook.
type platformEventHooks interface {
	userfeature.AccountEventHook
	rbacfeature.GroupAccessHook
}

func newPlatformAccountEvents(rbac *rbacfeature.Service, admin *keycloak.KeyAdminClient, db *sql.DB) platformEventHooks {
	if rbac == nil || admin == nil || db == nil {
		return nil
	}
	return platformAccountEvents{applications: rbac, roles: admin, sink: &platformfeature.PostgresRepository{DB: db}}
}

func (e platformAccountEvents) ApplicationsForUser(ctx context.Context, userID string) []string {
	_, clientRoles, err := e.roles.GetUserRoleMappings(ctx, userID)
	if err != nil {
		log.Printf("WARN: portal events: roles of user %s unavailable: %v", userID, err)
		clientRoles = nil
	}
	applications, err := e.applications.ApplicationsForUser(ctx, userID, clientRoles)
	if err != nil {
		log.Printf("WARN: portal events: applications of user %s unavailable: %v", userID, err)
		return nil
	}
	return applications
}

func (e platformAccountEvents) AccountChanged(ctx context.Context, event, userID string, applications []string) {
	if err := e.sink.EnqueueEvent(ctx, event, applications, map[string]any{"userId": userID}); err != nil {
		log.Printf("WARN: portal event %s for user %s not queued: %v", event, userID, err)
	}
}

func (e platformAccountEvents) ClientAccessChanged(ctx context.Context, userID, clientID string, added, removed []string) {
	if added == nil {
		added = []string{}
	}
	if removed == nil {
		removed = []string{}
	}
	data := map[string]any{"userId": userID, "addedRoles": added, "removedRoles": removed}
	if err := e.sink.EnqueueEvent(ctx, platformfeature.EventAccessChanged, []string{clientID}, data); err != nil {
		log.Printf("WARN: portal event %s for user %s on %s not queued: %v", platformfeature.EventAccessChanged, userID, clientID, err)
	}
}

// GroupAccessChanged queues user.access_changed for each person whose roles in
// the system changed through a group, in one batched write.
func (e platformAccountEvents) GroupAccessChanged(ctx context.Context, change rbacfeature.GroupAccessChange) {
	added, removed := change.Added, change.Removed
	if added == nil {
		added = []string{}
	}
	if removed == nil {
		removed = []string{}
	}
	items := make([]map[string]any, len(change.UserIDs))
	for i, userID := range change.UserIDs {
		items[i] = map[string]any{"userId": userID, "addedRoles": added, "removedRoles": removed, "groupId": change.GroupID}
	}
	if err := e.sink.EnqueueEvents(ctx, platformfeature.EventAccessChanged, []string{change.ClientID}, items); err != nil {
		log.Printf("WARN: portal event %s for group %s on %s not queued: %v", platformfeature.EventAccessChanged, change.GroupID, change.ClientID, err)
	}
}

// keycloakClientIDs turns Keycloak client UUIDs into client ids. Clients
// that no longer exist are skipped; a failed lookup is retried later.
func keycloakClientIDs(admin *keycloak.KeyAdminClient) func(context.Context, []string) ([]string, error) {
	if admin == nil {
		return nil
	}
	return func(_ context.Context, clientUUIDs []string) ([]string, error) {
		clients, err := admin.ListClients()
		if err != nil {
			return nil, err
		}
		byID := make(map[string]string, len(clients))
		for _, client := range clients {
			byID[client.ID] = client.ClientID
		}
		var out []string
		for _, id := range clientUUIDs {
			if clientID := byID[id]; clientID != "" {
				out = append(out, clientID)
			}
		}
		return out, nil
	}
}

// callbackHostCheck refuses event callbacks on hosts that resolve to private
// addresses, with the identity-sync allowlist for development stacks.
func callbackHostCheck() func(context.Context, string) error {
	allowed := identityreconcile.AllowedPrivateHostsFromEnv(nil)
	return func(ctx context.Context, host string) error {
		return identityreconcile.CheckPublicHost(ctx, host, allowed)
	}
}

// platformRepository is the platform API's store, with the notification rules
// connected-application sends follow: confirmed phone numbers only when
// required, and quiet hours read in the configured zone.
func platformRepository(db *sql.DB, cfg *config.Config) *platformfeature.PostgresRepository {
	repo := &platformfeature.PostgresRepository{DB: db, QuietHoursZone: quiethours.Location("")}
	if cfg != nil {
		repo.RequireVerifiedPhone = cfg.SMS.RequireVerifiedPhone
		repo.QuietHoursZone = quiethours.Location(cfg.Notification.Timezone)
	}
	return repo
}
