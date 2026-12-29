package processes

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/moh-sso-dashboard/internal/config"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
)

// TestFailInterruptedProcessesPostgres needs a disposable PostgreSQL; make
// migrations-check provides one in MOH_REGISTRY_TEST_DATABASE_URL.
func TestFailInterruptedProcessesPostgres(t *testing.T) {
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("run make migrations-check for disposable PostgreSQL")
	}
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		t.Fatal("test database must be a PostgreSQL URL")
	}
	ctx := context.Background()
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	schema := "processes_test_" + uuid.NewString()[:8]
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
	conn, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	for _, name := range []string{
		"000003_create_storage_locations.up.sql",
		"000004_create_documents_schema.up.sql",
		"000005_create_processes_schema.up.sql",
	} {
		data, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, string(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	uploader := uuid.New()
	document := func(status string) uuid.UUID {
		id := uuid.New()
		if _, err := conn.ExecContext(ctx, `INSERT INTO documents (id, original_filename, size_bytes, storage_location_id, object_key, uploaded_by, status)
			SELECT $1, 'file.csv', 10, id, 'k', $2, $3::document_status FROM storage_locations LIMIT 1`, id, uploader, status); err != nil {
			t.Fatal(err)
		}
		return id
	}
	process := func(documentID uuid.UUID, status string) uuid.UUID {
		id := uuid.New()
		if _, err := conn.ExecContext(ctx, `INSERT INTO processes (id, document_id, process_type, status, created_by) VALUES ($1, $2, 'CSV_IMPORT', $3::process_status, $4)`, id, documentID, status, uploader); err != nil {
			t.Fatal(err)
		}
		return id
	}

	stuckDoc := document("PROCESSING")
	stuck := process(stuckDoc, "PROCESSING")
	pendingDoc := document("PENDING")
	stuckWithPendingDoc := process(pendingDoc, "PROCESSING")
	queuedDoc := document("PENDING")
	queued := process(queuedDoc, "PENDING")
	doneDoc := document("COMPLETED")
	done := process(doneDoc, "COMPLETED")

	repo := NewProcessRepository(&config.Config{}, db.NewStore(conn), logger.Logger{})
	rows, err := repo.FailInterrupted(ctx, "interrupted by a restart")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("failed %d processes, want the 2 left PROCESSING: %+v", len(rows), rows)
	}

	status := func(table string, id uuid.UUID) (string, sql.NullString) {
		var s string
		var reason sql.NullString
		q := `SELECT status::text, NULL::text FROM documents WHERE id = $1`
		if table == "processes" {
			q = `SELECT status::text, error FROM processes WHERE id = $1`
		}
		if err := conn.QueryRowContext(ctx, q, id).Scan(&s, &reason); err != nil {
			t.Fatal(err)
		}
		return s, reason
	}
	for _, id := range []uuid.UUID{stuck, stuckWithPendingDoc} {
		s, reason := status("processes", id)
		if s != "FAILED" || reason.String != "interrupted by a restart" {
			t.Fatalf("interrupted process is %s (%q), want FAILED with the reason", s, reason.String)
		}
	}
	for _, id := range []uuid.UUID{stuckDoc, pendingDoc} {
		if s, _ := status("documents", id); s != "FAILED" {
			t.Fatalf("document of an interrupted process is %s, want FAILED", s)
		}
	}
	if s, _ := status("processes", queued); s != "PENDING" {
		t.Fatalf("a queued process became %s; it must stay PENDING", s)
	}
	if s, _ := status("documents", queuedDoc); s != "PENDING" {
		t.Fatalf("a queued document became %s; it must stay PENDING", s)
	}
	if s, _ := status("processes", done); s != "COMPLETED" {
		t.Fatalf("a finished process became %s", s)
	}

	// A failure's message is kept (it used to be saved as NULL).
	failing := process(document("PENDING"), "PROCESSING")
	if err := repo.Fail(ctx, failing, "bad header row"); err != nil {
		t.Fatal(err)
	}
	if s, reason := status("processes", failing); s != "FAILED" || reason.String != "bad header row" {
		t.Fatalf("failed process is %s (%q), want FAILED with its message", s, reason.String)
	}
}
