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
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

func TestAccountRequestStorePostgres(t *testing.T) {
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run account request store tests")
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
	ctx := context.Background()
	schema := "account_request_test_" + uuid.NewString()[:8]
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
	raw, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", "000070_account_requests.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, string(raw)); err != nil {
		t.Fatalf("migration: %v", err)
	}
	store := &PostgresAccountRequestStore{DB: db}

	// The lock is held on its own connection, so a second reviewer, on any
	// connection or instance, is refused until it is released.
	lockID := uuid.NewString()
	unlock, err := store.Lock(ctx, lockID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Lock(ctx, lockID); !errors.Is(err, ErrAccountRequestBusy) {
		t.Fatalf("second lock: %v", err)
	}
	other, err := store.Lock(ctx, uuid.NewString())
	if err != nil {
		t.Fatalf("another request's lock: %v", err)
	}
	other()
	unlock()
	relock, err := store.Lock(ctx, lockID)
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	relock()

	request := &AccountRequest{FirstName: "Grace", LastName: "Akello", Email: "grace@example.org", PhoneNumber: "0772123456",
		JobTitle: "Data officer", District: "Gulu City", OrganisationCategory: OrganisationMoH, Organisation: "MoH", Applications: []string{"clims", "poesgo"}}
	if err := store.Create(ctx, request); err != nil {
		t.Fatal(err)
	}
	if request.ID == "" || request.Status != AccountRequestPending || len(request.Applications) != 2 || request.CreatedAt.IsZero() {
		t.Fatalf("created %+v", request)
	}
	again := *request
	again.Email = "GRACE@example.org"
	if err := store.Create(ctx, &again); !errors.Is(err, ErrAccountRequestPending) {
		t.Fatalf("a second waiting request for the email: %v", err)
	}

	got, err := store.Get(ctx, request.ID)
	if err != nil || got.Email != "grace@example.org" || got.ReviewedAt != nil {
		t.Fatalf("get %+v %v", got, err)
	}
	if _, err := store.Get(ctx, "not-a-uuid"); !errors.Is(err, ErrAccountRequestNotFound) {
		t.Fatalf("bad id: %v", err)
	}

	// Two reviewers at once: exactly one decision lands.
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, status := range []string{AccountRequestApproved, AccountRequestRejected} {
		wg.Add(1)
		go func(i int, status string) {
			defer wg.Done()
			_, results[i] = store.Decide(ctx, request.ID, status, "note", "reviewer", "user-1")
		}(i, status)
	}
	wg.Wait()
	decided := 0
	for _, err := range results {
		switch {
		case err == nil:
			decided++
		case !errors.Is(err, ErrAccountRequestDecided):
			t.Fatalf("unexpected: %v", err)
		}
	}
	if decided != 1 {
		t.Fatalf("%d decisions landed", decided)
	}
	final, _ := store.Get(ctx, request.ID)
	if final.ReviewedAt == nil || final.ReviewedBy != "reviewer" {
		t.Fatalf("final %+v", final)
	}
	if _, err := store.Decide(ctx, uuid.NewString(), AccountRequestRejected, "", "r", ""); !errors.Is(err, ErrAccountRequestNotFound) {
		t.Fatalf("unknown: %v", err)
	}

	// Decided, the email can ask again; lists filter by status, newest first.
	if err := store.Create(ctx, &again); err != nil {
		t.Fatal(err)
	}
	pending, err := store.List(ctx, AccountRequestPending, 10)
	if err != nil || len(pending) != 1 || pending[0].ID != again.ID {
		t.Fatalf("pending %+v %v", pending, err)
	}
	all, _ := store.List(ctx, "", 10)
	if len(all) != 2 || all[0].ID != again.ID {
		t.Fatalf("all %+v", all)
	}

	// Pending requests list oldest first, so the longest waiting stay in view.
	newer := &AccountRequest{FirstName: "Peter", LastName: "Okello", Email: "peter@example.org", PhoneNumber: "0772123457",
		JobTitle: "Clerk", District: "Gulu City", OrganisationCategory: OrganisationMoH, Organisation: "MoH", Applications: []string{"clims"}}
	if err := store.Create(ctx, newer); err != nil {
		t.Fatal(err)
	}
	pending, _ = store.List(ctx, AccountRequestPending, 10)
	if len(pending) != 2 || pending[0].ID != again.ID || pending[1].ID != newer.ID {
		t.Fatalf("pending order %+v", pending)
	}

	// PendingSince counts other pending requests in the window.
	if count, err := store.PendingSince(ctx, time.Now().Add(-time.Hour), newer.ID); err != nil || count != 1 {
		t.Fatalf("pending since: %d %v", count, err)
	}
	if count, _ := store.PendingSince(ctx, time.Now().Add(time.Hour), ""); count != 0 {
		t.Fatalf("pending since the future: %d", count)
	}

	// Only requests decided before the cut-off are deleted.
	if err := store.DeleteDecidedBefore(ctx, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, request.ID); !errors.Is(err, ErrAccountRequestNotFound) {
		t.Fatalf("decided request kept: %v", err)
	}
	if _, err := store.Get(ctx, newer.ID); err != nil {
		t.Fatalf("pending request deleted: %v", err)
	}
}
