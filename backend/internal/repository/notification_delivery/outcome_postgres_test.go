package notification_delivery

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"

	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
)

// outcomeTestDatabase returns a fresh schema with the notification, delivery
// and email outbox tables as their migrations create them, plus migration
// 000077's notification_delivery_outcome. Set MOH_REGISTRY_TEST_DATABASE_URL
// to run it.
func outcomeTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run PostgreSQL delivery outcome tests")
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
	schema := "delivery_outcome_test_" + uuid.NewString()[:8]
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
		"000002_create_notifications_schema.up.sql",
		"000020_create_email_outbox_schema.up.sql",
		"000024_create_schema_notification_deliveries.up.sql",
		"000035_add_notification_delivery_provider_metadata.up.sql",
		"000077_notification_delivery_outcome.up.sql",
	} {
		migration, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, string(migration)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return conn
}

func TestDeliveryOutcomeFollowsTheOutboxEmailPostgres(t *testing.T) {
	conn := outcomeTestDatabase(t)
	ctx := context.Background()
	repo := NewNotificationDeliveryRepository(db.NewStore(conn), *logger.NewLogger())

	notificationID := uuid.New()
	if _, err := conn.ExecContext(ctx, `INSERT INTO notifications (id, type, title, message, target_role) VALUES ($1, 'test', 'T', 'M', 'admin')`, notificationID); err != nil {
		t.Fatal(err)
	}

	type delivery struct {
		channel, status string
		outbox          string // outbox email status, "" for none
	}
	cases := map[string]delivery{
		"email sent":        {"email", "SENT", "SENT"},
		"email failed":      {"email", "SENT", "FAILED"},
		"email retrying":    {"email", "SENT", "RETRYING"},
		"email queued":      {"email", "SENT", "PENDING"},
		"email no outbox":   {"email", "SENT", ""},
		"email not handed":  {"email", "FAILED", ""},
		"in-app sent":       {"in_app", "SENT", ""},
		"sms provider fail": {"sms", "FAILED", ""},
	}
	want := map[string]string{
		"email sent":        "SENT",
		"email failed":      "FAILED",
		"email retrying":    "RETRY",
		"email queued":      "PROCESSING",
		"email no outbox":   "SENT",
		"email not handed":  "FAILED",
		"in-app sent":       "SENT",
		"sms provider fail": "FAILED",
	}

	ids := map[string]uuid.UUID{}
	for name, d := range cases {
		id := uuid.New()
		ids[name] = id
		if _, err := conn.ExecContext(ctx, `INSERT INTO notification_deliveries (id, notification_id, channel, status, provider) VALUES ($1, $2, $3, $4, 'email_queue')`, id, notificationID, d.channel, d.status); err != nil {
			t.Fatal(err)
		}
		if d.outbox != "" {
			if _, err := conn.ExecContext(ctx, `INSERT INTO email_outbox (to_addresses, subject, status, attempts, max_attempts, last_error, metadata)
				VALUES ('[]', $1, $2, 1, 5, NULLIF($3, ''), jsonb_build_object('delivery_id', $4::text))`,
				name, d.outbox, map[bool]string{true: "smtp: refused"}[d.outbox == "FAILED"], id.String()); err != nil {
				t.Fatal(err)
			}
		}
	}
	// An older, superseded outbox email for "email failed" must not win.
	if _, err := conn.ExecContext(ctx, `INSERT INTO email_outbox (to_addresses, subject, status, metadata, created_at)
		VALUES ('[]', 'old', 'SENT', jsonb_build_object('delivery_id', $1::text), now() - interval '1 day')`, ids["email failed"].String()); err != nil {
		t.Fatal(err)
	}

	for name, id := range ids {
		var got string
		d := cases[name]
		if err := conn.QueryRowContext(ctx, `SELECT notification_delivery_outcome($1, $2, $3)`, id, d.channel, d.status).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want[name] {
			t.Errorf("%s: outcome %q, want %q", name, got, want[name])
		}
	}

	// The Status filter and the per-channel counts use the outcome.
	failed := sql.NullString{String: "FAILED", Valid: true}
	rows, err := repo.List(ctx, db.ListNotificationDeliveriesParams{Limit: 50, FilterStatus: failed})
	if err != nil {
		t.Fatal(err)
	}
	gotFailed := map[uuid.UUID]bool{}
	for _, row := range rows {
		gotFailed[row.ID] = true
	}
	for _, name := range []string{"email failed", "email not handed", "sms provider fail"} {
		if !gotFailed[ids[name]] {
			t.Errorf("Status FAILED should list %q", name)
		}
	}
	if len(rows) != 3 {
		t.Errorf("Status FAILED listed %d deliveries, want 3", len(rows))
	}
	count, err := repo.Count(ctx, db.CountNotificationDeliveriesParams{FilterStatus: failed})
	if err != nil || count != 3 {
		t.Errorf("Count FAILED = %d, %v; want 3", count, err)
	}

	metrics, err := repo.ListMetrics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range metrics {
		if m.Channel != "email" {
			continue
		}
		if m.Total != 6 || m.Sent != 2 || m.Failed != 2 || m.Retry != 1 || m.Processing != 1 {
			t.Errorf("email metrics = %+v; want 6 total, 2 sent, 2 failed, 1 retry, 1 processing", m)
		}
	}

	// The outbox lookup returns the newest email per delivery.
	outbox, err := repo.EmailOutboxForDeliveries(ctx, []uuid.UUID{ids["email failed"], ids["email no outbox"]})
	if err != nil {
		t.Fatal(err)
	}
	if len(outbox) != 1 || outbox[0].DeliveryID != ids["email failed"].String() || outbox[0].Status != "FAILED" || outbox[0].LastError.String != "smtp: refused" {
		t.Errorf("outbox lookup = %+v; want the one FAILED email of \"email failed\"", outbox)
	}
}
