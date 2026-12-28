package bootstrap

import (
	"context"
	"database/sql"
	"log"

	platformfeature "github.com/moh-sso-dashboard/internal/features/platform"
	rbacfeature "github.com/moh-sso-dashboard/internal/features/rbac"
	userfeature "github.com/moh-sso-dashboard/internal/features/users"
	"github.com/moh-sso-dashboard/internal/identityreconcile"
	"github.com/moh-sso-dashboard/internal/keycloak"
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

func newPlatformAccountEvents(rbac *rbacfeature.Service, admin *keycloak.KeyAdminClient, db *sql.DB) userfeature.AccountEventHook {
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

// callbackHostCheck refuses event callbacks on hosts that resolve to private
// addresses, with the identity-sync allowlist for development stacks.
func callbackHostCheck() func(context.Context, string) error {
	allowed := identityreconcile.AllowedPrivateHostsFromEnv(nil)
	return func(ctx context.Context, host string) error {
		return identityreconcile.CheckPublicHost(ctx, host, allowed)
	}
}
