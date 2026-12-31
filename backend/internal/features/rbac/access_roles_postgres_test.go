package rbac

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/moh-sso-dashboard/internal/authz"
)

// migratedRegistry is a registry test database with every up migration.
func migratedRegistry(t *testing.T) *sql.DB {
	t.Helper()
	db := registryTestDatabase(t)
	files, err := filepath.Glob(filepath.Join("..", "..", "db", "migrations", "*.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", filepath.Base(file), err)
		}
	}
	return db
}

// opens lists the applications a user with these client roles can open.
func opens(t *testing.T, db *sql.DB, clientRoles map[string][]string) []string {
	t.Helper()
	access, err := authz.NewDBResolver(db).Resolve(context.Background(), nil, clientRoles)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, system := range access.Systems {
		ids = append(ids, system.ClientID)
	}
	return ids
}

func TestAccessRolesFollowTheirSystemRoles(t *testing.T) {
	db := migratedRegistry(t)
	ctx := context.Background()
	repo := NewRepository(db)
	service := NewService(repo)
	if _, err := db.Exec(`INSERT INTO ihp_systems (client_id, display_name, enabled, lifecycle_status) VALUES ('clims', 'CLIMS', TRUE, 'active')`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"clims_access", "clims_lab"} {
		if _, err := service.CreateSystemRole(ctx, "clims", RoleInput{Name: name}); err != nil {
			t.Fatal(err)
		}
		if err := service.AddSystemAccessRole(ctx, "clims", name); err != nil {
			t.Fatal(err)
		}
	}
	holder := map[string][]string{"clims": {"clims_access"}}
	if got := opens(t, db, holder); len(got) != 1 {
		t.Fatalf("holder opens %v", got)
	}

	roles, err := repo.ListSystemRoles(ctx, "clims")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, role := range roles {
		ids[role.Name] = role.ID
	}

	// Switching the role off stops it opening CLIMS for direct holders.
	off := false
	if _, err := service.UpdateSystemRole(ctx, ids["clims_access"], RoleInput{Name: "clims_access", Enabled: &off}); err != nil {
		t.Fatal(err)
	}
	if got := opens(t, db, holder); len(got) != 0 {
		t.Fatalf("a switched-off role still opens %v", got)
	}
	// clims_lab is now the only working access role: it cannot be switched
	// off, removed or deleted.
	if _, err := service.UpdateSystemRole(ctx, ids["clims_lab"], RoleInput{Name: "clims_lab", Enabled: &off}); !errors.Is(err, ErrLastAccessRole) {
		t.Fatalf("switch off the last: %v", err)
	}
	if err := service.RemoveSystemAccessRole(ctx, "clims", "clims_lab", false); !errors.Is(err, ErrLastAccessRole) {
		t.Fatalf("remove the last: %v", err)
	}
	if err := service.DeleteSystemRole(ctx, ids["clims_lab"]); !errors.Is(err, ErrLastAccessRole) {
		t.Fatalf("delete the last: %v", err)
	}
	// A role cannot be renamed.
	if _, err := service.UpdateSystemRole(ctx, ids["clims_lab"], RoleInput{Name: "clims_lab2"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("rename: %v", err)
	}

	// Deleting a role takes its access role with it.
	on := true
	if _, err := service.UpdateSystemRole(ctx, ids["clims_access"], RoleInput{Name: "clims_access", Enabled: &on}); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteSystemRole(ctx, ids["clims_access"]); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.QueryRow(`SELECT COUNT(*) FROM ihp_system_access_roles WHERE role_name = 'clims_access'`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("access role left behind: %d %v", left, err)
	}
	if got := opens(t, db, holder); len(got) != 0 {
		t.Fatalf("a deleted role still opens %v", got)
	}

	// Nothing happens, and nothing is reported as done, for what is not there.
	if err := service.AddSystemAccessRole(ctx, "no-such-app", "x"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("add to a missing system: %v", err)
	}
	if err := service.RemoveSystemAccessRole(ctx, "clims", "not_a_role", true); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("remove a missing access role: %v", err)
	}
	var audits int
	if err := db.QueryRow(`SELECT COUNT(*) FROM ihp_rbac_audit_events WHERE system_client_id IN ('no-such-app') OR role_name = 'not_a_role'`).Scan(&audits); err == nil && audits != 0 {
		t.Fatalf("%d audit rows for changes that did not happen", audits)
	}
}

// An access role with no system role row (older data) keeps working.
func TestAnAccessRoleWithoutASystemRoleStillOpens(t *testing.T) {
	db := migratedRegistry(t)
	if _, err := db.Exec(`WITH s AS (INSERT INTO ihp_systems (client_id, display_name, enabled, lifecycle_status) VALUES ('legacy', 'Legacy', TRUE, 'active') RETURNING id)
		INSERT INTO ihp_system_access_roles (system_id, role_name) SELECT id, 'legacy_access' FROM s`); err != nil {
		t.Fatal(err)
	}
	if got := opens(t, db, map[string][]string{"legacy": {"legacy_access"}}); len(got) != 1 {
		t.Fatalf("legacy access role opens %v", got)
	}
}

// Two administrators removing the last two access roles at once: one wins.
func TestRemovingTheLastTwoAccessRolesAtOnceKeepsOne(t *testing.T) {
	db := migratedRegistry(t)
	db.SetMaxOpenConns(4)
	repo := NewRepository(db)
	if _, err := db.Exec(`WITH s AS (INSERT INTO ihp_systems (client_id, display_name, enabled, lifecycle_status) VALUES ('pair', 'Pair', TRUE, 'active') RETURNING id)
		INSERT INTO ihp_system_access_roles (system_id, role_name) SELECT id, r FROM s, unnest(ARRAY['a','b']) r`); err != nil {
		t.Fatal(err)
	}
	for round := 0; round < 20; round++ {
		errs := make(chan error, 2)
		for _, role := range []string{"a", "b"} {
			go func(role string) { errs <- repo.RemoveSystemAccessRole(context.Background(), "pair", role, false) }(role)
		}
		<-errs
		<-errs
		var left int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ihp_system_access_roles`).Scan(&left); err != nil || left != 1 {
			t.Fatalf("round %d: %d access roles left, want 1", round, left)
		}
		if _, err := db.Exec(`INSERT INTO ihp_system_access_roles (system_id, role_name) SELECT id, r FROM ihp_systems, unnest(ARRAY['a','b']) r WHERE client_id='pair' ON CONFLICT DO NOTHING`); err != nil {
			t.Fatal(err)
		}
	}
}

// One query lists every enabled application's working access roles; a
// switched-off role or application is left out.
func TestListWorkingAccessRoles(t *testing.T) {
	db := migratedRegistry(t)
	ctx := context.Background()
	service := NewService(NewRepository(db))
	for _, app := range []string{"clims", "legacy"} {
		if _, err := db.Exec(`INSERT INTO ihp_systems (client_id, display_name, enabled, lifecycle_status) VALUES ($1, $1, TRUE, 'active')`, app); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"clims_access", "clims_lab"} {
		if _, err := service.CreateSystemRole(ctx, "clims", RoleInput{Name: name}); err != nil {
			t.Fatal(err)
		}
		if err := service.AddSystemAccessRole(ctx, "clims", name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`UPDATE ihp_system_roles SET enabled = FALSE WHERE role_name = 'clims_lab'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ihp_system_access_roles (system_id, role_name) SELECT id, 'legacy_access' FROM ihp_systems WHERE client_id = 'legacy'`); err != nil {
		t.Fatal(err)
	}
	got, err := NewRepository(db).ListWorkingAccessRoles(ctx)
	if err != nil || len(got) != 2 || len(got["clims"]) != 1 || got["clims"][0] != "clims_access" || got["legacy"][0] != "legacy_access" {
		t.Fatalf("working access roles %v %v", got, err)
	}
	if _, err := db.Exec(`UPDATE ihp_systems SET enabled = FALSE WHERE client_id = 'legacy'`); err != nil {
		t.Fatal(err)
	}
	if got, _ := NewRepository(db).ListWorkingAccessRoles(ctx); len(got) != 1 {
		t.Fatalf("a switched-off application is listed: %v", got)
	}
}

// An application's roles come back with their own permissions and how widely
// each permission is used, loaded together.
func TestSystemRolesCarryTheirPermissions(t *testing.T) {
	db := migratedRegistry(t)
	ctx := context.Background()
	repo := NewRepository(db)
	service := NewService(repo)
	if _, err := db.Exec(`INSERT INTO ihp_systems (client_id, display_name) VALUES ('reports', 'Reports'), ('other', 'Other');
		INSERT INTO ihp_permissions (permission_key) VALUES ('reports:read'), ('reports:write')`); err != nil {
		t.Fatal(err)
	}
	viewer, _ := service.CreateSystemRole(ctx, "reports", RoleInput{Name: "viewer"})
	editor, _ := service.CreateSystemRole(ctx, "reports", RoleInput{Name: "editor"})
	empty, _ := service.CreateSystemRole(ctx, "reports", RoleInput{Name: "empty"})
	other, _ := service.CreateSystemRole(ctx, "other", RoleInput{Name: "other_reader"})
	for _, grant := range [][2]string{{viewer.ID, "reports:read"}, {editor.ID, "reports:read"}, {editor.ID, "reports:write"}, {other.ID, "reports:read"}} {
		if err := repo.AssignSystemRolePermission(ctx, grant[0], grant[1]); err != nil {
			t.Fatal(err)
		}
	}
	detail, err := repo.GetSystem(ctx, "reports")
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string][]string{}
	for _, role := range detail.Roles {
		if role.Permissions == nil {
			t.Fatalf("%s has nil permissions", role.Name)
		}
		for _, permission := range role.Permissions {
			keys[role.Name] = append(keys[role.Name], permission.Key)
			if permission.Key == "reports:read" && permission.SystemRoleUsageCount != 3 {
				t.Fatalf("reports:read is used by 3 roles, got %d", permission.SystemRoleUsageCount)
			}
		}
	}
	if len(keys["viewer"]) != 1 || len(keys["editor"]) != 2 || len(keys[empty.Name]) != 0 {
		t.Fatalf("role permissions %v", keys)
	}
}
