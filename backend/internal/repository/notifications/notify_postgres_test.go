package notifications

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"
	dbsqlc "github.com/moh-sso-dashboard/internal/db/sqlc"
	"github.com/moh-sso-dashboard/internal/model"
	notificationDelivery "github.com/moh-sso-dashboard/internal/repository/notification_delivery"
	"github.com/sqlc-dev/pqtype"
)

// A notification and its deliveries are stored together: when a delivery
// cannot be stored, the notification is not stored either, so a caller that
// tries again does not put a second copy in everyone's bell. Run with
// MOH_REGISTRY_TEST_DATABASE_URL set to a PostgreSQL URL.
func TestNotifyStoresTheNotificationWithItsDeliveries(t *testing.T) {
	conn := migratedNotificationsDatabase(t)
	ctx := context.Background()
	repo := &notificationsRepository{db: dbsqlc.NewStore(conn)}
	email := func(recipient string) notificationDelivery.NewDelivery {
		return notificationDelivery.NewDelivery{Channel: "email", Status: "PENDING", MaxAttempts: 5,
			Recipient: pqtype.NullRawMessage{RawMessage: []byte(recipient), Valid: true}}
	}
	notice := model.Notification{Type: "ANNOUNCEMENT_PUBLISHED", Title: "Notice", Message: "m", Severity: "info", TargetRole: "admin", Audience: "role:admin"}

	saved, err := repo.Notify(ctx, notice, []notificationDelivery.NewDelivery{email(`{"email":"a@example.org"}`), email(`{"email":"b@example.org"}`)})
	if err != nil {
		t.Fatal(err)
	}
	var deliveries int
	if err := conn.QueryRow(`SELECT count(*) FROM notification_deliveries WHERE notification_id = $1`, saved.ID).Scan(&deliveries); err != nil || deliveries != 2 {
		t.Fatalf("stored %d deliveries (%v), want 2", deliveries, err)
	}

	notice.Title = "Broken"
	if _, err := repo.Notify(ctx, notice, []notificationDelivery.NewDelivery{email(`{"email":"a@example.org"}`), email(`not json`)}); err == nil {
		t.Fatal("a delivery that cannot be stored must fail the notification")
	}
	var broken int
	if err := conn.QueryRow(`SELECT count(*) FROM notifications WHERE title = 'Broken'`).Scan(&broken); err != nil || broken != 0 {
		t.Fatalf("a failed notification left %d rows (%v)", broken, err)
	}

	// The database accepts only lower-case severities.
	notice.Title, notice.Severity = "Shouting", "INFO"
	if _, err := repo.Notify(ctx, notice, nil); err == nil {
		t.Fatal("an upper-case severity must be refused")
	}
}

func migratedNotificationsDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run PostgreSQL notification tests")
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
	schema := "notify_test_" + uuid.NewString()[:8]
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+pq.QuoteIdentifier(schema)+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	conn, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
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
		if _, err := conn.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", filepath.Base(file), err)
		}
	}
	return conn
}
