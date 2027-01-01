// Package migrationtest checks data-changing migrations against PostgreSQL.
package migrationtest

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Migration 000090 reads the stored announcement times as UTC, and after it
// an announcement's visibility no longer depends on the session time zone.
func TestAnnouncementTimesKeepTheirMomentAndIgnoreSessionTimeZone(t *testing.T) {
	conn := schemaDatabase(t)
	apply(t, conn, func(name string) bool { return name < "000090" })
	id := uuid.New()
	if _, err := conn.Exec(`INSERT INTO announcements (id, title, message, status, created_by, publish_at, expires_at)
		VALUES ($1, 'T', 'M', 'PUBLISHED', $1, TIMESTAMP '2026-06-01 09:00', now() AT TIME ZONE 'UTC' + interval '2 hours')`, id); err != nil {
		t.Fatal(err)
	}
	apply(t, conn, func(name string) bool { return name >= "000090" })

	var publishAt time.Time
	if err := conn.QueryRow(`SELECT publish_at FROM announcements WHERE id = $1`, id).Scan(&publishAt); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC); !publishAt.Equal(want) {
		t.Fatalf("publish_at = %s, want %s", publishAt, want)
	}
	// Expiring in two hours, it stays visible however far east the session is.
	for _, zone := range []string{"UTC", "Africa/Kampala", "Pacific/Kiritimati"} {
		tx, err := conn.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`SET LOCAL TIME ZONE ` + pq.QuoteLiteral(zone)); err != nil {
			t.Fatal(err)
		}
		var visible bool
		if err := tx.QueryRow(`SELECT expires_at > now() FROM announcements WHERE id = $1`, id).Scan(&visible); err != nil {
			t.Fatal(err)
		}
		_ = tx.Rollback()
		if !visible {
			t.Fatalf("expired early in %s", zone)
		}
	}
}

func schemaDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run PostgreSQL migration tests")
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
	schema := "migration_test_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	if _, err := admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE") })
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	conn, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	return conn
}

func apply(t *testing.T, conn *sql.DB, include func(string) bool) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "migrations", "*.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	for _, file := range files {
		if !include(filepath.Base(file)) {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", filepath.Base(file), err)
		}
	}
}
