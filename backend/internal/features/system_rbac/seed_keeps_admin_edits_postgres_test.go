package system_rbac

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// count runs a COUNT(*) query.
func count(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// What administrators change in the console survives a restart: the startup
// seed sets up a fresh database and new roles, groups and realm roles, and
// leaves existing ones alone.
func TestARestartKeepsWhatAdministratorsChanged(t *testing.T) {
	db := seedTestDatabase(t)
	ctx := context.Background()
	seed, err := LoadSeedFile(filepath.Join("..", "..", "..", "config", "system-rbac.seed.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	startup := WithStartupDiscovery(ctx)
	if err := ApplySeed(startup, db, seed); err != nil {
		t.Fatal(err)
	}

	const rolePermission = `SELECT COUNT(*) FROM ihp_system_role_permissions rp
		JOIN ihp_system_roles r ON r.id = rp.system_role_id
		JOIN ihp_permissions p ON p.id = rp.permission_id
		WHERE r.role_name = 'portal_manager' AND p.permission_key = 'users:read'`
	const realmPermission = `SELECT COUNT(*) FROM ihp_realm_role_permissions rp
		JOIN ihp_permissions p ON p.id = rp.permission_id
		WHERE rp.realm_role = 'manager' AND p.permission_key = 'systems:read'`
	const realmSystemRole = `SELECT COUNT(*) FROM ihp_realm_role_system_roles rs
		JOIN ihp_system_roles r ON r.id = rs.system_role_id
		WHERE rs.realm_role = 'user' AND r.role_name = 'portal_user'`
	const groupGrant = `SELECT COUNT(*) FROM ihp_rbac_group_system_roles gs
		JOIN ihp_rbac_groups g ON g.id = gs.group_id
		JOIN ihp_system_roles r ON r.id = gs.system_role_id
		WHERE g.path = '/MOH/Platform Administrators' AND r.role_name = 'portal_admin'`
	// A fresh database gets everything.
	for _, query := range []string{rolePermission, realmPermission, realmSystemRole, groupGrant} {
		if count(t, db, query) != 1 {
			t.Fatalf("fresh seed missing: %s", query)
		}
	}

	// An administrator revokes and edits.
	for _, statement := range []string{
		`UPDATE ihp_system_roles SET enabled = FALSE WHERE role_name = 'portal_manager'`,
		`DELETE FROM ihp_system_role_permissions WHERE system_role_id = (SELECT id FROM ihp_system_roles WHERE role_name = 'portal_manager')
			AND permission_id = (SELECT id FROM ihp_permissions WHERE permission_key = 'users:read')`,
		`DELETE FROM ihp_realm_role_permissions WHERE realm_role = 'manager'
			AND permission_id = (SELECT id FROM ihp_permissions WHERE permission_key = 'systems:read')`,
		`DELETE FROM ihp_realm_role_system_roles WHERE realm_role = 'user'
			AND system_role_id = (SELECT id FROM ihp_system_roles WHERE role_name = 'portal_user')`,
		`DELETE FROM ihp_system_access_roles WHERE role_name = 'portal_manager'`,
		`UPDATE ihp_rbac_groups SET enabled = FALSE, display_name = 'Platform Admins (renamed)' WHERE path = '/MOH/Platform Administrators'`,
		`DELETE FROM ihp_rbac_group_system_roles WHERE group_id = (SELECT id FROM ihp_rbac_groups WHERE path = '/MOH/Platform Administrators')`,
		`INSERT INTO ihp_rbac_group_members (group_id, user_id) SELECT id, 'kc-user-1' FROM ihp_rbac_groups WHERE path = '/MOH/Platform Administrators'`,
		`UPDATE health_context_nodes SET enabled = FALSE, name = 'Uganda (paused)' WHERE code = 'UG'`,
		`UPDATE group_health_context_assignments SET scope_mode = 'NODE_ONLY'`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	// Restarts, as every replica does on every deploy.
	for run := 1; run <= 2; run++ {
		if err := ApplySeed(startup, db, seed); err != nil {
			t.Fatalf("restart %d: %v", run, err)
		}
		checks := map[string]int{
			`SELECT COUNT(*) FROM ihp_system_roles WHERE role_name = 'portal_manager' AND enabled`: 0,
			rolePermission:  0,
			realmPermission: 0,
			realmSystemRole: 0,
			groupGrant:      0,
			`SELECT COUNT(*) FROM ihp_system_access_roles WHERE role_name = 'portal_manager'`:                                                                 0,
			`SELECT COUNT(*) FROM ihp_rbac_groups WHERE path = '/MOH/Platform Administrators' AND NOT enabled AND display_name = 'Platform Admins (renamed)'`: 1,
			`SELECT COUNT(*) FROM ihp_rbac_group_members WHERE user_id = 'kc-user-1'`:                                                                         1,
			`SELECT COUNT(*) FROM ihp_rbac_group_members WHERE user_id = 'admin'`:                                                                             0,
			`SELECT COUNT(*) FROM health_context_nodes WHERE code = 'UG' AND NOT enabled AND name = 'Uganda (paused)'`:                                        1,
			`SELECT COUNT(*) FROM group_health_context_assignments WHERE scope_mode = 'NODE_ONLY'`:                                                            1,
		}
		for query, want := range checks {
			if got := count(t, db, query); got != want {
				t.Fatalf("restart %d: %s = %d, want %d", run, query, got, want)
			}
		}
	}

	// A role new to the seed is still added, with its permissions.
	seed.Systems[0].Roles = append(seed.Systems[0].Roles, SeedRole{Name: "portal_auditor", Permissions: []string{"audit:read"}})
	if err := ApplySeed(startup, db, seed); err != nil {
		t.Fatal(err)
	}
	if count(t, db, `SELECT COUNT(*) FROM ihp_system_role_permissions rp
		JOIN ihp_system_roles r ON r.id = rp.system_role_id
		JOIN ihp_permissions p ON p.id = rp.permission_id
		WHERE r.role_name = 'portal_auditor' AND r.enabled AND p.permission_key = 'audit:read'`) != 1 {
		t.Fatal("a new seed role was not added with its permissions")
	}

	// Seeding on purpose (the CLI's system-rbac seed) still applies it all.
	if err := ApplySeed(ctx, db, seed); err != nil {
		t.Fatal(err)
	}
	if count(t, db, rolePermission) != 1 || count(t, db, `SELECT COUNT(*) FROM ihp_system_roles WHERE role_name = 'portal_manager' AND enabled`) != 1 {
		t.Fatal("an explicit seed did not reapply the seed")
	}
}
