package system_rbac

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// seedTestDatabase returns a database in a fresh schema with every up
// migration applied. Set MOH_REGISTRY_TEST_DATABASE_URL to run it.
func seedTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run PostgreSQL seed integration tests")
	}
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		t.Fatal("MOH_REGISTRY_TEST_DATABASE_URL must be a PostgreSQL URL")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	ctx := context.Background()
	schema := "seed_test_" + uuid.NewString()[:8]
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+pq.QuoteIdentifier(schema)+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	query := parsed.Query()
	query.Set("search_path", schema+",public")
	parsed.RawQuery = query.Encode()
	db, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })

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
		if _, err := db.ExecContext(ctx, string(raw)); err != nil {
			t.Fatalf("%s: %v", filepath.Base(file), err)
		}
	}
	return db
}

type seedTestRole struct {
	DisplayName string
	ServiceOnly bool
}

func systemRoles(t *testing.T, db *sql.DB, clientID string) map[string]seedTestRole {
	t.Helper()
	rows, err := db.Query(`SELECT r.role_name, COALESCE(r.display_name, ''), r.service_only
		FROM ihp_system_roles r JOIN ihp_systems s ON s.id = r.system_id WHERE s.client_id = $1`, clientID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	roles := map[string]seedTestRole{}
	for rows.Next() {
		var name string
		var role seedTestRole
		if err := rows.Scan(&name, &role.DisplayName, &role.ServiceOnly); err != nil {
			t.Fatal(err)
		}
		roles[name] = role
	}
	return roles
}

// A manifest-imported system is left to its manifest at startup, but still
// gets the seed's service-only roles, which a manifest cannot declare and the
// seed's service accounts need (data-statistics/report_scheduler_service).
func TestStartupSeedAddsServiceOnlyRolesToManifestManagedSystems(t *testing.T) {
	db := seedTestDatabase(t)
	ctx := context.Background()
	seed, err := LoadSeedFile(filepath.Join("..", "..", "..", "config", "system-rbac.seed.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	// data-statistics was imported from a manifest with only one access role.
	var systemID string
	if err := db.QueryRow(`INSERT INTO ihp_systems (client_id, display_name, metadata)
		VALUES ('data-statistics', 'Health BI from manifest', '{"applicationManifest": {"id": "data-statistics"}}'::jsonb) RETURNING id::text`).Scan(&systemID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ihp_system_roles (system_id, role_name, display_name) VALUES ($1::uuid, 'report_viewer', 'From manifest')`, systemID); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := ApplySeed(WithStartupDiscovery(ctx), db, seed); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		roles := systemRoles(t, db, "data-statistics")
		if got := roles["report_scheduler_service"]; !got.ServiceOnly || got.DisplayName != "Report Scheduler Service" {
			t.Fatalf("run %d: report_scheduler_service = %+v, want the seed's service-only role", run, got)
		}
		// The manifest still owns everything else.
		if got := roles["report_viewer"]; got.DisplayName != "From manifest" || got.ServiceOnly {
			t.Fatalf("run %d: report_viewer = %+v, want the manifest's role unchanged", run, got)
		}
		if len(roles) != 2 {
			t.Fatalf("run %d: data-statistics roles = %v, want only report_viewer and report_scheduler_service", run, roles)
		}
		var name string
		if err := db.QueryRow(`SELECT display_name FROM ihp_systems WHERE client_id = 'data-statistics'`).Scan(&name); err != nil || name != "Health BI from manifest" {
			t.Fatalf("run %d: data-statistics display name = %q, %v", run, name, err)
		}
	}

	// A system the seed owns still gets its full role set, as before.
	if roles := systemRoles(t, db, "settings"); len(roles) == 0 {
		t.Fatal("settings has no roles; want the seed's role set")
	}
}

func TestStartupSeedLeavesAManifestRoleOfTheSameNameAlone(t *testing.T) {
	db := seedTestDatabase(t)
	seed, err := LoadSeedFile(filepath.Join("..", "..", "..", "config", "system-rbac.seed.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var systemID string
	if err := db.QueryRow(`INSERT INTO ihp_systems (client_id, display_name, metadata)
		VALUES ('data-statistics', 'Health BI', '{"applicationManifest": {"id": "data-statistics"}}'::jsonb) RETURNING id::text`).Scan(&systemID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ihp_system_roles (system_id, role_name, display_name) VALUES ($1::uuid, 'report_scheduler_service', 'Manifest role')`, systemID); err != nil {
		t.Fatal(err)
	}
	if err := ApplySeed(WithStartupDiscovery(context.Background()), db, seed); err != nil {
		t.Fatal(err)
	}
	if got := systemRoles(t, db, "data-statistics")["report_scheduler_service"]; got.ServiceOnly || !strings.EqualFold(got.DisplayName, "Manifest role") {
		t.Fatalf("report_scheduler_service = %+v, want the manifest's role unchanged", got)
	}
}
