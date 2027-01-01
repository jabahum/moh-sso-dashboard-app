package notification_preferences

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// One query returns the email settings of every address a notification
// emails, matched without regard to case.
func TestEmailSettingsForReadsEveryAddressInOneQueryPostgres(t *testing.T) {
	conn := migratedPreferencesDatabase(t)
	ctx := context.Background()
	preferences := &repository{db: conn}

	save := func(email string, emailEnabled bool, start, end string) {
		t.Helper()
		if _, err := preferences.Upsert(ctx, UpsertNotificationPreferencesParams{
			UserID:          uuid.NewString(),
			Email:           email,
			EmailEnabled:    emailEnabled,
			QuietHoursStart: sql.NullString{String: start, Valid: start != ""},
			QuietHoursEnd:   sql.NullString{String: end, Valid: end != ""},
		}); err != nil {
			t.Fatal(err)
		}
	}
	save("Nurse@Health.Example", true, "22:00", "07:00")
	save("doctor@health.example", false, "", "")
	// Two accounts share an address: email is off if either switched it
	// off, and the newest quiet hours apply.
	save("shared@health.example", true, "20:00", "06:00")
	save("shared@health.example", false, "21:00", "05:00")
	save("shared@health.example", true, "", "")

	settings, err := preferences.EmailSettingsFor(ctx, []string{
		"nurse@health.example", "DOCTOR@health.example", " shared@health.example ", "nobody@health.example", "", "nurse@health.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(settings) != 3 {
		t.Fatalf("want settings for three addresses, got %+v", settings)
	}
	if got := settings["nurse@health.example"]; !got.EmailEnabled || got.QuietHoursStart != "22:00" || got.QuietHoursEnd != "07:00" {
		t.Fatalf("nurse: %+v", got)
	}
	if got := settings["doctor@health.example"]; got.EmailEnabled || got.QuietHoursStart != "" {
		t.Fatalf("doctor: %+v", got)
	}
	if got := settings["shared@health.example"]; got.EmailEnabled || got.QuietHoursStart != "21:00" || got.QuietHoursEnd != "05:00" {
		t.Fatalf("shared: %+v", got)
	}
	if _, ok := settings["nobody@health.example"]; ok {
		t.Fatal("an address without settings is left out")
	}
	if empty, err := preferences.EmailSettingsFor(ctx, nil); err != nil || len(empty) != 0 {
		t.Fatalf("no addresses: %+v %v", empty, err)
	}

	// The lookup can use the lower(email) index from migration 000091.
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SET LOCAL enable_seqscan = off"); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.QueryContext(ctx, `EXPLAIN SELECT lower(email) FROM notification_preferences WHERE lower(email) = ANY($1::text[])`,
		pq.Array([]string{"nurse@health.example"}))
	if err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line + "\n")
	}
	rows.Close()
	if !strings.Contains(plan.String(), "idx_notification_preferences_lower_email") {
		t.Fatalf("lookup does not use the email index:\n%s", plan.String())
	}
}

// Migration 000091 can be rolled back and applied again.
func TestEmailLookupMigrationRollsBackPostgres(t *testing.T) {
	conn := migratedPreferencesDatabase(t)
	ctx := context.Background()
	for _, name := range []string{
		"000091_notification_preferences_email_lookup.down.sql",
		"000091_notification_preferences_email_lookup.up.sql",
	} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, string(raw)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var indexes []string
	rows, err := conn.QueryContext(ctx, `SELECT indexname FROM pg_indexes
		WHERE schemaname = current_schema() AND indexname IN ('idx_notification_preferences_lower_email', 'idx_notifications_unread')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		indexes = append(indexes, name)
	}
	if len(indexes) != 1 || indexes[0] != "idx_notification_preferences_lower_email" {
		t.Fatalf("indexes after down and up: %v", indexes)
	}
}
