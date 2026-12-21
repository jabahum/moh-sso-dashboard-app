package health_context

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestListUsersAssignedWithinPostgres(t *testing.T) {
	dsn := os.Getenv("MOH_HEALTH_CONTEXT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL fixture")
	}
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema := "area_users_" + uuid.NewString()[:8]
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE SCHEMA "` + schema + `"`)
	defer db.ExecContext(ctx, `DROP SCHEMA "`+schema+`" CASCADE`)
	exec(`SET search_path TO "` + schema + `", public`)
	exec(`CREATE TABLE ihp_rbac_groups (id uuid PRIMARY KEY, path text, enabled boolean);
 CREATE TABLE ihp_rbac_group_members (group_id uuid, user_id text);
 CREATE TABLE users (id uuid PRIMARY KEY, enabled boolean)`)
	contents, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", "000054_add_health_contexts.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	exec(string(contents))
	repo := NewRepository(db)
	service := NewService(repo)

	var national uuid.UUID
	if err := db.QueryRowContext(ctx, `SELECT id FROM health_context_nodes WHERE code = 'UG'`).Scan(&national); err != nil {
		t.Fatal(err)
	}
	node := func(code string, kind ContextType, parent uuid.UUID) uuid.UUID {
		t.Helper()
		created, err := repo.CreateNode(ctx, CreateNodeInput{Code: code, Name: code, ContextType: kind, ParentID: &parent, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		return created.ID
	}
	region := node("T-REGION", ContextRegion, national)
	district := node("T-DISTRICT", ContextDistrict, region)
	facility := node("T-FACILITY", ContextFacility, district)
	other := node("T-OTHER", ContextDistrict, region)
	assign := func(user string, context uuid.UUID) {
		t.Helper()
		if err := service.ReplaceUserAssignments(ctx, user, user, []AssignmentInput{{ContextNodeID: context, ScopeMode: ScopeNodeAndDescendants, IsDefault: true}}); err != nil {
			t.Fatal(err)
		}
	}
	assign("at-region", region)
	assign("at-district", district)
	assign("at-facility", facility)
	assign("at-other", other)
	exec(`INSERT INTO user_health_context_assignments (user_id, context_node_id, valid_until) VALUES ('expired', $1, NOW() - interval '1 day')`, facility)
	group, disabledGroup := uuid.New(), uuid.New()
	exec(`INSERT INTO ihp_rbac_groups VALUES ($1, '/team', true), ($2, '/old', false)`, group, disabledGroup)
	exec(`INSERT INTO ihp_rbac_group_members VALUES ($1, 'in-group'), ($2, 'in-old-group')`, group, disabledGroup)
	exec(`INSERT INTO group_health_context_assignments (group_id, context_node_id) VALUES ($1, $3), ($2, $3)`, group, disabledGroup, facility)
	exec(`INSERT INTO users VALUES ($1, true)`, uuid.New()) // only has the National baseline

	want := map[uuid.UUID][]string{
		// The district and what is within it; not the region above it or a sibling.
		district: {"at-district", "at-facility", "in-group"},
		facility: {"at-facility", "in-group"},
		region:   {"at-district", "at-facility", "at-other", "at-region", "in-group"},
		// The National baseline is not a work area.
		national: {"at-district", "at-facility", "at-other", "at-region", "in-group"},
	}
	areas, err := service.ListAllUserWorkAreas(ctx)
	if err != nil {
		t.Fatal(err)
	}
	summary := map[string][]string{}
	for _, area := range areas {
		label := area.Name
		if area.ViaGroup {
			label += " (group)"
		}
		if area.IsDefault {
			label += " (default)"
		}
		summary[area.UserID] = append(summary[area.UserID], label)
	}
	wantAreas := map[string][]string{
		"at-region":   {"T-REGION (default)"},
		"at-district": {"T-DISTRICT (default)"},
		"at-facility": {"T-FACILITY (default)"},
		"at-other":    {"T-OTHER (default)"},
		"in-group":    {"T-FACILITY (group)"},
	}
	if !reflect.DeepEqual(summary, wantAreas) {
		t.Errorf("work areas: got %v, want %v", summary, wantAreas)
	}

	for context, expected := range want {
		got, err := service.ListUsersAssignedWithin(ctx, context)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, expected) {
			t.Errorf("within %s: got %v, want %v", context, got, expected)
		}
	}
}
