package system_rbac

import "github.com/moh-sso-dashboard/internal/authz"

// Membership rules for PlatformGroup.Members.
const (
	// PlatformGroupMembersAllHumans places every human account in the group.
	PlatformGroupMembersAllHumans = "all-human-accounts"
	// PlatformGroupMembersRealmRole places human accounts holding Group.RealmRole.
	PlatformGroupMembersRealmRole = "realm-role"
)

// PlatformGroup is one of the three access tiers the seed creates under /MOH. The tiers
// build on each other: every human account is in Portal Users, and a manager or an
// administrator is also in their own tier's group.
type PlatformGroup struct {
	Path        string              `json:"path"`
	RealmRole   string              `json:"realmRole"`
	ClientRoles map[string][]string `json:"clientRoles"`
	Members     string              `json:"members"`
}

// PlatformGroups returns the three tiers, built from the authz tier definitions. The YAML
// seed, the realm exports and the Keycloak reconciliation
// (infra/scripts/reconcile-keycloak-platform-groups.py) follow it.
func PlatformGroups() []PlatformGroup {
	return []PlatformGroup{
		{
			Path:        "/MOH/Portal Users",
			RealmRole:   authz.RoleUser,
			ClientRoles: authz.DefaultUserClientRoles(),
			Members:     PlatformGroupMembersAllHumans,
		},
		{
			Path:        "/MOH/Platform Managers",
			RealmRole:   authz.RoleManager,
			ClientRoles: authz.DefaultManagerClientRoles(),
			Members:     PlatformGroupMembersRealmRole,
		},
		{
			Path:        "/MOH/Platform Administrators",
			RealmRole:   authz.RoleAdmin,
			ClientRoles: authz.DefaultAdminClientRoles(),
			Members:     PlatformGroupMembersRealmRole,
		},
	}
}
