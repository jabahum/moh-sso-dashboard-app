package platform

import (
	"context"
	"database/sql"
	"encoding/json"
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

func TestAuditEventsPostgres(t *testing.T) {
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("run make migrations-check for disposable PostgreSQL")
	}
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		t.Fatal("test database must be a PostgreSQL URL")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "platform_audit_test_" + uuid.NewString()[:8]
	ctx := context.Background()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+pq.QuoteIdentifier(schema)+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	db, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `CREATE TABLE users (id UUID PRIMARY KEY, username VARCHAR(100) UNIQUE NOT NULL, email VARCHAR(255) UNIQUE NOT NULL);
CREATE TABLE audit_logs (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID REFERENCES users(id) ON DELETE SET NULL, action VARCHAR(200) NOT NULL, metadata JSONB, created_at TIMESTAMPTZ DEFAULT NOW());`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"000026_create_system_rbac_schema.up.sql", "000027_extend_rbac_governance.up.sql", "000030_add_realm_role_system_roles.up.sql", "000033_extend_system_launch_behavior.up.sql", "000048_application_registry_lifecycle.up.sql", "000049_application_identities.up.sql", "000078_application_audit_events.up.sql"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	repo := &PostgresRepository{DB: db}
	for _, app := range []string{"pilot", "other"} {
		if _, err := db.ExecContext(ctx, `INSERT INTO ihp_systems (client_id,display_name,lifecycle_status,enabled) VALUES ($1,$1,'active',true)`, app); err != nil {
			t.Fatal(err)
		}
	}
	token := validToken()
	token.Subject = uuid.NewString()
	token.Scope = "identity:read audit:write"
	if _, err := repo.SaveIdentity(ctx, "pilot", token.ClientID, "operator", IdentityInput{Subject: token.Subject, Scopes: []string{IdentityRead, AuditWrite}, Enabled: true, Reason: "Integration test"}); err != nil {
		t.Fatal(err)
	}
	p, err := repo.ResolveIdentity(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	member := uuid.NewString()
	if _, err := db.ExecContext(ctx, `INSERT INTO users (id, username, email) VALUES ($1, 'member', 'member@example.org')`, member); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	event := func(id, userID string) AuditEventInput {
		e := AuditEventInput{ID: id, Action: "requisition.approved", OccurredAt: now.Add(-time.Hour).Format(time.RFC3339), Outcome: "failure",
			Actor: &AuditEventActor{UserID: userID, Username: "someone", IP: "10.0.0.7"}, Resource: &AuditEventResource{Type: "requisition", ID: "REQ-1"},
			Metadata: json.RawMessage(`{"reason":"over budget"}`)}
		if err := normalizeAuditEvent(&e, now); err != nil {
			t.Fatal(err)
		}
		return e
	}

	// Concurrent retries of the same batch store each event once.
	batch := []AuditEventInput{event("a", member), event("b", uuid.NewString())}
	var wg sync.WaitGroup
	results := make(chan AuditEventsResult, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := repo.RecordAuditEvents(ctx, p, batch)
			if err != nil {
				errs <- err
				return
			}
			results <- result
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	recorded := 0
	for result := range results {
		recorded += result.Recorded
		if result.Recorded+result.Replayed != 2 || len(result.Events) != 2 {
			t.Fatalf("result %+v", result)
		}
	}
	if recorded != 2 {
		t.Fatalf("%d events recorded across retries, want 2", recorded)
	}

	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM audit_logs WHERE source_client_id='pilot'`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("audit_logs rows: %d, %v", count, err)
	}
	var action, metadata string
	var userID sql.NullString
	var createdAt time.Time
	if err := db.QueryRowContext(ctx, `SELECT a.action, a.user_id::text, a.metadata::text, a.created_at FROM audit_logs a JOIN ihp_application_audit_events e ON e.audit_log_id=a.id WHERE e.event_id='a'`).Scan(&action, &userID, &metadata, &createdAt); err != nil {
		t.Fatal(err)
	}
	if action != "pilot.requisition.approved" || userID.String != member || !createdAt.Equal(now.Add(-time.Hour).Truncate(time.Second)) {
		t.Fatalf("stored %q user %v at %v", action, userID, createdAt)
	}
	var stored map[string]any
	_ = json.Unmarshal([]byte(metadata), &stored)
	if stored["client_id"] != "pilot" || stored["success"] != false || stored["username"] != "someone" || stored["ip"] != "10.0.0.7" ||
		stored["resource_id"] != "REQ-1" || stored["source"] != "application" {
		t.Fatalf("metadata %s", metadata)
	}
	if details, _ := stored["details"].(map[string]any); details["reason"] != "over budget" {
		t.Fatalf("details %s", metadata)
	}
	// Someone without a portal account keeps their ID in the metadata only.
	if err := db.QueryRowContext(ctx, `SELECT a.user_id::text FROM audit_logs a JOIN ihp_application_audit_events e ON e.audit_log_id=a.id WHERE e.event_id='b'`).Scan(&userID); err != nil || userID.Valid {
		t.Fatalf("unknown user linked: %v, %v", userID, err)
	}

	// Reusing an ID for other content refuses the whole batch.
	changed := event("a", member)
	changed.Outcome = "success"
	if _, err := repo.RecordAuditEvents(ctx, p, []AuditEventInput{event("c", ""), changed}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflict: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM audit_logs`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("a refused batch stored events: %d", count)
	}

	// The quota counts new events per minute.
	over := make([]AuditEventInput, 0, AuditEventsPerMinute)
	for i := 0; i < AuditEventsPerMinute-1; i++ {
		over = append(over, event(uuid.NewString(), ""))
	}
	if _, err := repo.RecordAuditEvents(ctx, p, over); !errors.Is(err, ErrAuditQuota) {
		t.Fatalf("quota: %v", err)
	}
	if _, err := repo.RecordAuditEvents(ctx, p, over[:AuditEventsPerMinute-2]); err != nil {
		t.Fatalf("within quota: %v", err)
	}

	// A client without audit:write, or a suspended application, is refused.
	narrow := p
	narrow.Scopes = []string{IdentityRead}
	if _, err := repo.RecordAuditEvents(ctx, narrow, batch); !errors.Is(err, ErrForbidden) {
		t.Fatalf("without scope: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE ihp_systems SET lifecycle_status='suspended' WHERE client_id='pilot'`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.RecordAuditEvents(ctx, p, batch); !errors.Is(err, ErrForbidden) {
		t.Fatalf("suspended application: %v", err)
	}
}
