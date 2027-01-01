package notifications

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
	dbsqlc "github.com/moh-sso-dashboard/internal/db/sqlc"
	"github.com/moh-sso-dashboard/internal/model"
)

// Run with MOH_REGISTRY_TEST_DATABASE_URL set to a PostgreSQL URL. The test
// applies the real notification migrations in its own schema and drops it.
func TestNotificationInboxPostgres(t *testing.T) {
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run notification inbox store tests")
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
	schema := "notification_inbox_test_" + uuid.NewString()[:8]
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
	sqlDB, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	sqlDB.SetMaxOpenConns(1)

	migrate := func(name string) {
		t.Helper()
		body, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sqlDB.ExecContext(ctx, string(body)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	migrate("000002_create_notifications_schema.up.sql")

	// Rows written before audiences existed: one already read (shared flag),
	// one unread, and an application notification nobody's bell shows.
	legacyRead, legacyUnread, application := uuid.New(), uuid.New(), uuid.New()
	for _, row := range []struct {
		id   uuid.UUID
		role string
		read bool
	}{{legacyRead, "admin", true}, {legacyUnread, "admin", false}, {application, "application:clims", false}} {
		if _, err := sqlDB.ExecContext(ctx, `INSERT INTO notifications (id,type,title,message,severity,target_role,read,created_at)
			VALUES ($1,'OLD','Old','m','info',$2,$3, now() - interval '1 day')`, row.id, row.role, row.read); err != nil {
			t.Fatal(err)
		}
	}
	migrate("000073_notification_audience.up.sql")

	repo := &notificationsRepository{db: dbsqlc.NewStore(sqlDB)}
	notify := func(audience string) uuid.UUID {
		t.Helper()
		n, err := repo.Notify(ctx, model.Notification{Type: "NEW", Title: audience, Message: "m", Severity: "info", TargetRole: "admin", Audience: audience}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if n.Audience != audience {
			t.Fatalf("saved audience %q, want %q", n.Audience, audience)
		}
		return n.ID
	}
	forAlice := notify("user:alice")
	forBob := notify("user:bob")
	forWriters := notify("permission:documents:write")
	forAdmins := notify("role:admin")

	alice := model.NotificationViewer{UserID: "alice", Audiences: []string{"user:alice", "role:admin", "permission:documents:write"}}
	carol := model.NotificationViewer{UserID: "carol", Audiences: []string{"user:carol", "role:admin"}}
	bob := model.NotificationViewer{UserID: "bob", Audiences: []string{"user:bob", "role:user"}}

	ids := func(items []model.Notification) map[uuid.UUID]bool {
		out := map[uuid.UUID]bool{}
		for _, n := range items {
			out[n.ID] = true
		}
		return out
	}
	count := func(viewer model.NotificationViewer, unread bool) int64 {
		t.Helper()
		n, err := repo.CountInbox(ctx, viewer, unread)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Each person sees only their own, their role's and their permission's.
	items, err := repo.ListInbox(ctx, alice, false, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := ids(items)
	for _, id := range []uuid.UUID{forAlice, forWriters, forAdmins, legacyRead, legacyUnread} {
		if !got[id] {
			t.Fatalf("alice is missing %s", id)
		}
	}
	if got[forBob] || got[application] || len(got) != 5 {
		t.Fatalf("alice sees %d notifications, including someone else's: %v", len(got), got)
	}
	if items[0].CreatedAt.Before(items[len(items)-1].CreatedAt) {
		t.Fatal("feed is not newest first")
	}
	if items, _ = repo.ListInbox(ctx, bob, false, 50, 0); len(items) != 1 || items[0].ID != forBob {
		t.Fatalf("bob sees %v", ids(items))
	}

	// The old shared flag still counts as read; everything new starts unread.
	if c := count(alice, true); c != 4 {
		t.Fatalf("alice unread = %d, want 4", c)
	}
	if c := count(alice, false); c != 5 {
		t.Fatalf("alice total = %d, want 5", c)
	}

	// Reading is per person: alice reading the admin notice leaves carol's unread.
	if ok, err := repo.MarkInboxRead(ctx, alice, forAdmins); err != nil || !ok {
		t.Fatalf("alice read admins: ok=%v err=%v", ok, err)
	}
	if ok, _ := repo.MarkInboxRead(ctx, alice, forAdmins); !ok {
		t.Fatal("reading twice should still find it")
	}
	if c := count(alice, true); c != 3 {
		t.Fatalf("alice unread after reading = %d, want 3", c)
	}
	if c := count(carol, true); c != 2 {
		t.Fatalf("carol unread = %d, want 2 (her admin notice and the legacy one)", c)
	}
	// One person has read the admin notice (twice counts once); nobody has read bob's.
	if reads, first, err := repo.NotificationReads(ctx, forAdmins); err != nil || reads != 1 || first == nil {
		t.Fatalf("admin notice reads=%d first=%v err=%v", reads, first, err)
	}
	if reads, first, err := repo.NotificationReads(ctx, forBob); err != nil || reads != 0 || first != nil {
		t.Fatalf("bob's notice reads=%d first=%v err=%v", reads, first, err)
	}
	n, err := repo.GetInboxNotification(ctx, carol, forAdmins)
	if err != nil || n == nil || n.Read {
		t.Fatalf("carol's copy should be unread: %+v err=%v", n, err)
	}

	// Nobody can read, mark or dismiss a notification that is not theirs.
	if n, err := repo.GetInboxNotification(ctx, carol, forAlice); err != nil || n != nil {
		t.Fatalf("carol fetched alice's notification: %+v err=%v", n, err)
	}
	if ok, err := repo.MarkInboxRead(ctx, carol, forAlice); err != nil || ok {
		t.Fatalf("carol marked alice's notification: ok=%v err=%v", ok, err)
	}
	if ok, err := repo.DismissInbox(ctx, carol, forAlice); err != nil || ok {
		t.Fatalf("carol dismissed alice's notification: ok=%v err=%v", ok, err)
	}
	if n, _ := repo.GetInboxNotification(ctx, alice, forAlice); n == nil || n.Read {
		t.Fatal("alice's own notification changed after carol's attempts")
	}

	// Unread-only lists match the unread count.
	if items, _ = repo.ListInbox(ctx, alice, true, 50, 0); len(items) != 3 || ids(items)[forAdmins] || ids(items)[legacyRead] {
		t.Fatalf("alice unread list = %v", ids(items))
	}

	// Dismissing hides it from that person only.
	if ok, err := repo.DismissInbox(ctx, carol, forAdmins); err != nil || !ok {
		t.Fatalf("carol dismiss: ok=%v err=%v", ok, err)
	}
	if n, _ := repo.GetInboxNotification(ctx, carol, forAdmins); n != nil {
		t.Fatal("carol still sees the notification she dismissed")
	}
	if c := count(carol, false); c != 2 {
		t.Fatalf("carol total after dismiss = %d, want 2", c)
	}
	if n, _ := repo.GetInboxNotification(ctx, alice, forAdmins); n == nil {
		t.Fatal("carol's dismiss hid the notification from alice")
	}

	// Mark all read only touches the viewer's own unread notifications.
	marked, err := repo.MarkAllInboxRead(ctx, alice)
	if err != nil || marked != 3 {
		t.Fatalf("alice mark all: marked=%d err=%v", marked, err)
	}
	if c := count(alice, true); c != 0 {
		t.Fatalf("alice unread after mark all = %d", c)
	}
	if c := count(bob, true); c != 1 {
		t.Fatalf("bob unread after alice's mark all = %d", c)
	}
	if c := count(carol, true); c != 1 {
		t.Fatalf("carol unread after alice's mark all = %d", c)
	}

	// Paging.
	if items, _ = repo.ListInbox(ctx, alice, false, 2, 4); len(items) != 1 {
		t.Fatalf("page 3 of 2 = %d items", len(items))
	}

	// Deleting a notification removes everyone's state for it.
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM notifications WHERE id = $1`, forAdmins); err != nil {
		t.Fatal(err)
	}
	var states int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM notification_user_states WHERE notification_id = $1`, forAdmins).Scan(&states); err != nil || states != 0 {
		t.Fatalf("states left after delete = %d err=%v", states, err)
	}

	// Retention deletes only notifications older than the cutoff, in batches.
	if _, err := sqlDB.ExecContext(ctx, `UPDATE notifications SET created_at = now() - interval '100 days' WHERE id IN ($1, $2, $3)`, forBob, forAlice, legacyRead); err != nil {
		t.Fatal(err)
	}
	var before int
	if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM notifications`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	cutoff := time.Now().Add(-90 * 24 * time.Hour)
	if deleted, err := repo.DeleteNotificationsCreatedBefore(ctx, cutoff, 2); err != nil || deleted != 2 {
		t.Fatalf("first batch deleted=%d err=%v", deleted, err)
	}
	if deleted, err := repo.DeleteNotificationsCreatedBefore(ctx, cutoff, 2); err != nil || deleted != 1 {
		t.Fatalf("second batch deleted=%d err=%v", deleted, err)
	}
	var after int
	if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM notifications`).Scan(&after); err != nil || after != before-3 {
		t.Fatalf("notifications after retention=%d, want %d (err %v)", after, before-3, err)
	}

	// The migration backfilled audiences for role rows and left app rows alone.
	var appAudience, adminAudience string
	if err := sqlDB.QueryRowContext(ctx, `SELECT audience FROM notifications WHERE id = $1`, application).Scan(&appAudience); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT audience FROM notifications WHERE id = $1`, legacyUnread).Scan(&adminAudience); err != nil {
		t.Fatal(err)
	}
	if appAudience != "" || adminAudience != "role:admin" {
		t.Fatalf("backfill: application=%q admin=%q", appAudience, adminAudience)
	}
}
