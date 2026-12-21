package users

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

func TestUserImportQueuePostgres(t *testing.T) {
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run durable import queue tests")
	}
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		t.Fatal("PostgreSQL test URL required")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "user_import_test_" + uuid.NewString()[:8]
	ctx := context.Background()
	if _, err = admin.ExecContext(ctx, `CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.ExecContext(ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+pq.QuoteIdentifier(schema)+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	query := parsed.Query()
	query.Set("search_path", schema+",public")
	parsed.RawQuery = query.Encode()
	db, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, name := range []string{"000001_initial_schema.up.sql", "000069_user_import_queue.up.sql"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, string(raw)); err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
	}
	store := &PostgresImportJobStore{DB: db}
	actor := uuid.NewString()
	rows := []ImportUserRow{{Row: 2, Username: "first", Email: "first@example.org", FirstName: "First", LastName: "Person", Status: "ready"}, {Row: 3, Username: "second", Email: "second@example.org", FirstName: "Second", LastName: "Person", Status: "ready"}, {Row: 4, Username: "third", Email: "third@example.org", FirstName: "Third", LastName: "Person", Status: "ready"}}
	input := &UserImportJob{ID: uuid.NewString(), ActorID: actor, RequestID: uuid.NewString(), ReviewToken: "review-fixture", Filename: "fixture.csv", Total: 3, Enabled: false, EmailVerified: false}
	ids := make(chan string, 2)
	failures := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			job, err := store.Enqueue(ctx, input, rows)
			if err != nil {
				failures <- err
				return
			}
			ids <- job.ID
		}()
	}
	wg.Wait()
	close(failures)
	close(ids)
	for err := range failures {
		t.Fatal(err)
	}
	for id := range ids {
		if id != input.ID {
			t.Fatalf("duplicate submission created %s", id)
		}
	}
	var count int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM import_job_items WHERE job_id=$1`, input.ID).Scan(&count); err != nil || count != 3 {
		t.Fatalf("duplicate rows: %d %v", count, err)
	}
	reused := *input
	reused.ReviewToken = "another-file"
	if _, err = store.Enqueue(ctx, &reused, rows); err == nil {
		t.Fatal("request ID accepted different file")
	}
	if _, err = store.Get(ctx, uuid.NewString(), input.ID, 0, 50); !errors.Is(err, ErrImportJobNotFound) {
		t.Fatal("job ownership not enforced")
	}
	page, err := store.Get(ctx, actor, input.ID, 1, 1)
	if err != nil || len(page.Rows) != 1 || page.Rows[0].Row != 3 {
		t.Fatalf("pagination: %+v %v", page, err)
	}
	owner1, owner2 := uuid.NewString(), uuid.NewString()
	claimed, err := store.Claim(ctx, owner1)
	if err != nil || claimed.ID != input.ID || claimed.Enabled {
		t.Fatalf("claim: %+v %v", claimed, err)
	}
	if _, err = store.Claim(ctx, owner2); !errors.Is(err, ErrImportJobNotFound) {
		t.Fatalf("active lease claimed twice: %v", err)
	}
	first := rows[0]
	first.Status = "processing"
	if err = store.SaveRow(ctx, input.ID, owner1, first); err != nil {
		t.Fatal(err)
	}
	first.Status = "created"
	first.UserID = uuid.NewString()
	for range 2 {
		if err = store.SaveRow(ctx, input.ID, owner1, first); err != nil {
			t.Fatal(err)
		}
	}
	current, err := store.Get(ctx, actor, input.ID, 0, 50)
	if err != nil || current.Created != 1 || current.Processed != 1 {
		t.Fatalf("checkpoint counted twice: %+v %v", current, err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE import_jobs SET lease_until=now()-interval '1 second' WHERE id=$1`, input.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Claim(ctx, owner2); err != nil {
		t.Fatal(err)
	}
	if err = store.SaveRow(ctx, input.ID, owner1, first); !errors.Is(err, ErrImportLeaseLost) {
		t.Fatal("stale worker saved results")
	}
	if err = store.Renew(ctx, input.ID, owner1); !errors.Is(err, ErrImportLeaseLost) {
		t.Fatal("stale worker renewed lease")
	}
	if err = store.Finish(ctx, input.ID, owner2, "failed", "Identity service unavailable"); err != nil {
		t.Fatal(err)
	}
	current, err = store.Get(ctx, actor, input.ID, 0, 50)
	if err != nil || current.Status != "failed" || current.Failed != 2 || current.Created != 1 || current.Processed != 3 || current.Rows[1].Status != "not_processed" {
		t.Fatalf("failed job: %+v %v", current, err)
	}
	// A persisted job from a previous process can be claimed and completed by a
	// fresh store instance, without restoring anything from the browser.
	next := *input
	next.ID = uuid.NewString()
	next.RequestID = uuid.NewString()
	if _, err = store.Enqueue(ctx, &next, rows); err != nil {
		t.Fatal(err)
	}
	restarted := &PostgresImportJobStore{DB: db}
	claim, err := restarted.Claim(ctx, owner1)
	if err != nil || claim.ID != next.ID {
		t.Fatalf("restart: %+v %v", claim, err)
	}
	for _, row := range rows {
		row.Status = "exists"
		if err = restarted.SaveRow(ctx, next.ID, owner1, row); err != nil {
			t.Fatal(err)
		}
	}
	if err = restarted.Finish(ctx, next.ID, owner1, "completed", ""); err != nil {
		t.Fatal(err)
	}
	recent, err := restarted.List(ctx, actor)
	if err != nil || len(recent) != 2 {
		t.Fatalf("job history: %+v %v", recent, err)
	}
	other, err := restarted.List(ctx, uuid.NewString())
	if err != nil || len(other) != 0 {
		t.Fatal("job history leaked to another actor")
	}
	// Three unfinished imports are allowed per actor; a fourth is bounded.
	for i := 0; i < 4; i++ {
		candidate := *input
		candidate.ID = uuid.NewString()
		candidate.RequestID = uuid.NewString()
		_, err = store.Enqueue(ctx, &candidate, rows)
		if (i < 3 && err != nil) || (i == 3 && err == nil) {
			t.Fatalf("active cap %d: %v", i, err)
		}
	}
}
