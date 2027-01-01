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

	// The tables these queries read, as their migrations create them.
	for _, name := range []string{
		"000002_create_notifications_schema.up.sql",
		"000020_create_email_outbox_schema.up.sql",
		"000024_create_schema_notification_deliveries.up.sql",
		"000072_notification_rules.up.sql",
		"000077_notification_delivery_outcome.up.sql",
	} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, string(raw)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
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

	// An announcement emailed to many people: one outbox email failed
	// after its delivery was handed over (SENT), so it reads FAILED.
	announcement := notify("ANNOUNCEMENT_PUBLISHED", "Clinic hours change", now.Add(-5*time.Minute),
		[3]string{"in_app", "SENT", ""},
		[3]string{"email", "SENT", "a@health.go.ug"},
		[3]string{"email", "SENT", "b@health.go.ug"},
		[3]string{"email", "SENT", "c@health.go.ug"})
	var handedOver uuid.UUID
	if err := db.QueryRowContext(ctx, `SELECT id FROM notification_deliveries
		WHERE notification_id = $1 AND recipient->>'email' = 'b@health.go.ug'`, announcement).Scan(&handedOver); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO email_outbox (to_addresses, subject, status, metadata)
		VALUES ('["b@health.go.ug"]', 's', 'FAILED', jsonb_build_object('delivery_id', $1::text))`, handedOver.String()); err != nil {
		t.Fatal(err)
	}

	repo := NewRepositoryForDB(db)
	since := now.AddDate(0, 0, -90)

	grouped, more, err := repo.Activity(ctx, ActivityFilter{Group: true, Since: since, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if more || len(grouped) != 4 {
		t.Fatalf("grouped: more=%v, %d rows", more, len(grouped))
	}
	if grouped[0].NotificationID != announcement || grouped[0].Recipient != "a@health.go.ug" {
		t.Fatalf("newest first: %+v", grouped[0])
	}
	channelsOf := func(row ActivityRow) map[string]ActivityChannel {
		out := map[string]ActivityChannel{}
		for _, c := range row.Channels {
			out[c.Channel] = c
		}
		return out
	}
	// Three emails are summed, not listed; the single in-app one is given.
	email := channelsOf(grouped[0])["email"]
	if email.Total != 3 || email.Sent != 2 || email.Failed != 1 || email.DeliveryID.Valid || email.Status != "" {
		t.Fatalf("announcement emails: %+v", email)
	}
	if inApp := channelsOf(grouped[0])["in_app"]; inApp.Total != 1 || !inApp.DeliveryID.Valid || inApp.Outcome != "SENT" {
		t.Fatalf("announcement in-app: %+v", inApp)
	}
	if grouped[1].NotificationID != latestAccess || grouped[1].Recipient != "admin@moh.go.ug" || len(grouped[1].Channels) != 2 {
		t.Fatalf("access request with its channels: %+v", grouped[1])
	}
	if grouped[3].Type != "SYSTEM_STARTUP" || grouped[3].Count != 3 {
		t.Fatalf("restarts fold into one row of 3 (the 100-day-old one is out of range): %+v", grouped[3])
	}

	// Pages: one row more than asked says another page follows.
	ungrouped, more, err := repo.Activity(ctx, ActivityFilter{Since: since, Limit: 2})
	if err != nil || !more || len(ungrouped) != 2 || ungrouped[0].NotificationID != announcement {
		t.Fatalf("ungrouped first page: more=%v, %d rows, %v", more, len(ungrouped), err)
	}
	last, more, err := repo.Activity(ctx, ActivityFilter{Since: since, Limit: 2, Offset: 4})
	if err != nil || more || len(last) != 2 {
		t.Fatalf("ungrouped last page: more=%v, %d rows, %v", more, len(last), err)
	}
	if _, more, _ := repo.Activity(ctx, ActivityFilter{Group: true, Since: since, Limit: 3}); !more {
		t.Fatal("grouped: a fourth row follows a page of three")
	}

	failedSMS, _, err := repo.Activity(ctx, ActivityFilter{Channel: "sms", Status: "failed", Group: true, Since: since, Limit: 50})
	if err != nil || len(failedSMS) != 1 || failedSMS[0].Recipient != "s.nambi@health.go.ug" || channelsOf(failedSMS[0])["sms"].LastError != "provider refused" {
		t.Fatalf("failed SMS filter: %+v %v", failedSMS, err)
	}
	// The status filter matches the outcome: the announcement's delivery
	// is SENT, but its outbox email failed.
	failedEmail, _, err := repo.Activity(ctx, ActivityFilter{Channel: "email", Status: "FAILED", Since: since, Limit: 50})
	if err != nil || len(failedEmail) != 1 || failedEmail[0].NotificationID != announcement {
		t.Fatalf("failed email filter: %+v %v", failedEmail, err)
	}

	searched, _, err := repo.Activity(ctx, ActivityFilter{Search: "nambi", Group: true, Since: since, Limit: 50})
	if err != nil || len(searched) != 1 || searched[0].Type != "ACCESS_READY" {
		t.Fatalf("search by recipient: %+v %v", searched, err)
	}
	if rows, _, _ := repo.Activity(ctx, ActivityFilter{Search: "%", Group: true, Since: since, Limit: 50}); len(rows) != 0 {
		t.Fatalf("a %% search is literal, matched %d", len(rows))
	}

	stats, err := repo.TypeStats(ctx, now.AddDate(0, 0, -7), since)
	if err != nil {
		t.Fatal(err)
	}
	byType := map[string]TypeStat{}
	for _, stat := range stats {
		byType[stat.Type] = stat
	}
	if byType["SYSTEM_STARTUP"].Since != 3 || byType["ACCOUNT_REQUESTED"].LatestTitle != "Account requested" ||
		!byType["SYSTEM_STARTUP"].LastAt.After(now.Add(-2*time.Hour)) {
		t.Fatalf("stats %+v", byType)
	}

	if count, err := repo.CountSince(ctx, "SYSTEM_STARTUP", now.Add(-90*time.Minute)); err != nil || count != 1 {
		t.Fatalf("count in the last 90 minutes: %d %v", count, err)
	}
	if queued, err := repo.AdminEmailQueuedSince(ctx, "SYSTEM_STARTUP", "Admin@MOH.go.ug", now.Add(-90*time.Minute)); err != nil || !queued {
		t.Fatalf("admin email queued in the last 90 minutes: %v %v", queued, err)
	}
	if queued, err := repo.AdminEmailQueuedSince(ctx, "ACCESS_READY", "admin@moh.go.ug", since); err != nil || queued {
		t.Fatalf("no admin email for ACCESS_READY: %v %v", queued, err)
	}

	// A delivery waiting for days is still counted as waiting and stuck,
	// while sent and failed cover the recent window only.
	notify("ACCOUNT_REQUESTED", "Account requested", now.AddDate(0, 0, -20),
		[3]string{"email", "PENDING", "admin@moh.go.ug"}, [3]string{"email", "SENT", "admin@moh.go.ug"})
	totals, err := repo.ChannelTotals(ctx, now.AddDate(0, 0, -7), now.Add(-5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	channels := map[string]ChannelTotal{}
	for _, total := range totals {
		channels[total.Channel] = total
	}
	if channels["email"].Sent != 8 || channels["email"].Pending != 1 || channels["email"].Stuck != 1 ||
		channels["sms"].Failed != 1 || channels["in_app"].Stuck != 1 || !channels["email"].LastSentAt.Valid {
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
