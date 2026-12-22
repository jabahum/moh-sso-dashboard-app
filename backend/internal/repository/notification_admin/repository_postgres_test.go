package notification_admin

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Run with MOH_REGISTRY_TEST_DATABASE_URL set to a PostgreSQL URL. The test
// works in its own schema and drops it afterwards.
func TestNotificationAdminRepositoryPostgres(t *testing.T) {
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run notification admin store tests")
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
	schema := "notification_admin_test_" + uuid.NewString()[:8]
	if _, err = admin.ExecContext(ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema)); err != nil {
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

	// The columns these queries read, as the earlier migrations create them.
	if _, err = db.ExecContext(ctx, `
		CREATE TABLE notifications (
			id UUID PRIMARY KEY,
			type TEXT NOT NULL,
			title TEXT NOT NULL,
			message TEXT NOT NULL,
			severity TEXT,
			target_role TEXT NOT NULL,
			created_at TIMESTAMPTZ DEFAULT now()
		);
		CREATE TABLE notification_deliveries (
			id UUID PRIMARY KEY,
			notification_id UUID NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
			channel TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'PENDING',
			recipient JSONB,
			sent_at TIMESTAMPTZ,
			attempts INTEGER NOT NULL DEFAULT 0,
			max_attempts INTEGER NOT NULL DEFAULT 5,
			last_error TEXT,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
	`); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", "000072_notification_rules.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, string(raw)); err != nil {
		t.Fatalf("migration: %v", err)
	}

	now := time.Now().UTC()
	notify := func(typ, title string, at time.Time, deliveries ...[3]string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		if _, err := db.ExecContext(ctx, `INSERT INTO notifications (id, type, title, message, severity, target_role, created_at)
			VALUES ($1, $2, $3, 'm', 'info', 'admin', $4)`, id, typ, title, at); err != nil {
			t.Fatal(err)
		}
		for _, d := range deliveries {
			channel, status, email := d[0], d[1], d[2]
			recipient := `{"target_role":"admin"}`
			if email != "" {
				recipient = `{"email":"` + email + `"}`
			}
			if _, err := db.ExecContext(ctx, `INSERT INTO notification_deliveries (id, notification_id, channel, status, recipient, created_at, sent_at, last_error)
				VALUES ($1, $2, $3, $4::text, $5::jsonb, $6::timestamptz, CASE WHEN $4::text = 'SENT' THEN $6::timestamptz END, CASE WHEN $4::text = 'FAILED' THEN 'provider refused' END)`,
				uuid.New(), id, channel, status, recipient, at); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}

	// Three restarts, one access request, one failed SMS, and one old item.
	for i := 0; i < 3; i++ {
		notify("SYSTEM_STARTUP", "System started", now.Add(-time.Duration(i+1)*time.Hour),
			[3]string{"in_app", "SENT", ""}, [3]string{"email", "SENT", "admin@moh.go.ug"})
	}
	latestAccess := notify("ACCOUNT_REQUESTED", "Account requested", now.Add(-10*time.Minute),
		[3]string{"in_app", "PENDING", ""}, [3]string{"email", "SENT", "admin@moh.go.ug"})
	notify("ACCESS_READY", "Your access to CLIMS is ready", now.Add(-30*time.Minute),
		[3]string{"sms", "FAILED", ""}, [3]string{"email", "SENT", "s.nambi@health.go.ug"})
	notify("SYSTEM_STARTUP", "System started", now.AddDate(0, 0, -100))

	repo := NewRepositoryForDB(db)
	since := now.AddDate(0, 0, -90)

	grouped, total, err := repo.Activity(ctx, ActivityFilter{Group: true, Since: since, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(grouped) != 3 {
		t.Fatalf("grouped: total %d, %d rows", total, len(grouped))
	}
	if grouped[0].NotificationID != latestAccess || grouped[0].Recipient != "admin@moh.go.ug" || len(grouped[0].Deliveries) != 2 {
		t.Fatalf("newest first with its deliveries: %+v", grouped[0])
	}
	if grouped[2].Type != "SYSTEM_STARTUP" || grouped[2].Count != 3 {
		t.Fatalf("restarts fold into one row of 3 (the 100-day-old one is out of range): %+v", grouped[2])
	}

	ungrouped, total, err := repo.Activity(ctx, ActivityFilter{Since: since, Limit: 2})
	if err != nil || total != 5 || len(ungrouped) != 2 {
		t.Fatalf("ungrouped page: total %d, %d rows, %v", total, len(ungrouped), err)
	}

	failedSMS, total, err := repo.Activity(ctx, ActivityFilter{Channel: "sms", Status: "failed", Group: true, Since: since, Limit: 50})
	if err != nil || total != 1 || failedSMS[0].Recipient != "s.nambi@health.go.ug" || failedSMS[0].Deliveries[0].LastError != "provider refused" {
		t.Fatalf("failed SMS filter: %+v %v", failedSMS, err)
	}

	searched, total, err := repo.Activity(ctx, ActivityFilter{Search: "nambi", Group: true, Since: since, Limit: 50})
	if err != nil || total != 1 || searched[0].Type != "ACCESS_READY" {
		t.Fatalf("search by recipient: %+v %v", searched, err)
	}
	if _, total, _ := repo.Activity(ctx, ActivityFilter{Search: "%", Group: true, Since: since, Limit: 50}); total != 0 {
		t.Fatalf("a %% search is literal, matched %d", total)
	}

	stats, err := repo.TypeStats(ctx, now.AddDate(0, 0, -7))
	if err != nil {
		t.Fatal(err)
	}
	byType := map[string]TypeStat{}
	for _, stat := range stats {
		byType[stat.Type] = stat
	}
	if byType["SYSTEM_STARTUP"].Since != 3 || byType["ACCOUNT_REQUESTED"].LatestTitle != "Account requested" {
		t.Fatalf("stats %+v", byType)
	}

	if count, err := repo.CountSince(ctx, "SYSTEM_STARTUP", now.Add(-90*time.Minute)); err != nil || count != 1 {
		t.Fatalf("count in the last 90 minutes: %d %v", count, err)
	}

	totals, err := repo.ChannelTotals(ctx, now.Add(-5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	channels := map[string]ChannelTotal{}
	for _, total := range totals {
		channels[total.Channel] = total
	}
	if channels["email"].Sent != 5 || channels["sms"].Failed != 1 || channels["in_app"].Stuck != 1 || !channels["email"].LastSentAt.Valid {
		t.Fatalf("channel totals %+v", channels)
	}

	rule, err := repo.UpsertRule(ctx, Rule{Type: "SYSTEM_STARTUP", AdminEmail: "repeated", RepeatCount: 3, RepeatWindowMinutes: 60, UpdatedBy: "admin"})
	if err != nil || rule.AdminEmail != "repeated" || rule.UpdatedBy != "admin" {
		t.Fatalf("upsert %+v %v", rule, err)
	}
	if _, err := repo.UpsertRule(ctx, Rule{Type: "SYSTEM_STARTUP", AdminEmail: "loud", RepeatCount: 3, RepeatWindowMinutes: 60}); err == nil {
		t.Fatal("the table refuses an unknown mode")
	}
	rules, err := repo.ListRules(ctx)
	if err != nil || len(rules) != 1 {
		t.Fatalf("rules %+v %v", rules, err)
	}
	if err := repo.DeleteRule(ctx, "SYSTEM_STARTUP"); err != nil {
		t.Fatal(err)
	}
	if rules, _ := repo.ListRules(ctx); len(rules) != 0 {
		t.Fatalf("after delete %+v", rules)
	}
}
