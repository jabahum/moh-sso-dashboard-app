package notification_delivery

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	emailutil "github.com/moh-sso-dashboard/internal/email"
	"github.com/moh-sso-dashboard/internal/model"
	"github.com/sqlc-dev/pqtype"
)

// migratedDatabase returns a fresh schema with every migration applied. Set
// MOH_REGISTRY_TEST_DATABASE_URL to run it.
func migratedDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run PostgreSQL notification delivery tests")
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
	schema := "delivery_test_" + uuid.NewString()[:8]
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

func newNotification(t *testing.T, conn *sql.DB) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := conn.QueryRow(`INSERT INTO notifications (type, title, message, target_role) VALUES ('ANNOUNCEMENT_PUBLISHED', 't', 'm', 'admin') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// insertInTx stores deliveries the way the notifications repository does:
// inside one transaction, committed only when every row went in.
func insertInTx(ctx context.Context, conn *sql.DB, notificationID uuid.UUID, rows []NewDelivery) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := InsertDeliveries(ctx, tx, notificationID, rows); err != nil {
		return err
	}
	return tx.Commit()
}

// A large audience is queued across several INSERTs, with each column stored
// as given; a bad row leaves nothing queued.
func TestInsertDeliveriesQueuesAllOrNothing(t *testing.T) {
	conn := migratedDatabase(t)
	ctx := context.Background()
	notificationID := newNotification(t, conn)
	later := time.Now().Add(time.Hour).UTC().Truncate(time.Second)

	rows := []NewDelivery{{Channel: "in_app", Status: "SENT", Provider: "portal_inbox", ProviderStatus: "STORED", MaxAttempts: 1,
		Recipient: pqtype.NullRawMessage{RawMessage: []byte(`{"target_role":"admin"}`), Valid: true}}}
	for i := 0; i < 1200; i++ {
		rows = append(rows, NewDelivery{
			Channel: "email", Status: "PENDING", TemplateName: "announcement", MaxAttempts: 5,
			Recipient:    pqtype.NullRawMessage{RawMessage: []byte(fmt.Sprintf(`{"email":"p%d@example.org"}`, i)), Valid: true},
			TemplateData: pqtype.NullRawMessage{RawMessage: []byte(`{"Title":"Notice"}`), Valid: true},
			Payload:      pqtype.NullRawMessage{RawMessage: []byte(`{"subject":"[Announcement] Notice"}`), Valid: true},
			ScheduledAt:  sql.NullTime{Time: later, Valid: i == 0},
		})
	}
	if err := insertInTx(ctx, conn, notificationID, rows); err != nil {
		t.Fatal(err)
	}
	var total, sent, pending, scheduled, sentAt int
	if err := conn.QueryRow(`SELECT count(*), count(*) FILTER (WHERE status = 'SENT' AND provider = 'portal_inbox'),
		count(*) FILTER (WHERE status = 'PENDING' AND template_name = 'announcement' AND recipient->>'email' LIKE 'p%@example.org' AND max_attempts = 5),
		count(*) FILTER (WHERE scheduled_at = $2), count(sent_at)
		FROM notification_deliveries WHERE notification_id = $1`, notificationID, later).Scan(&total, &sent, &pending, &scheduled, &sentAt); err != nil {
		t.Fatal(err)
	}
	if total != 1201 || sent != 1 || pending != 1200 || scheduled != 1 || sentAt != 1 {
		t.Fatalf("total=%d sent=%d pending=%d scheduled=%d sent_at=%d", total, sent, pending, scheduled, sentAt)
	}

	other := newNotification(t, conn)
	bad := append(rows[1:3:3], NewDelivery{Channel: "email", Status: "PENDING", MaxAttempts: 5,
		Recipient: pqtype.NullRawMessage{RawMessage: []byte(`not json`), Valid: true}})
	if err := insertInTx(ctx, conn, other, bad); err == nil {
		t.Fatal("a bad row must fail the batch")
	}
	if err := conn.QueryRow(`SELECT count(*) FROM notification_deliveries WHERE notification_id = $1`, other).Scan(&total); err != nil || total != 0 {
		t.Fatalf("a failed batch left %d deliveries (%v)", total, err)
	}
}

// An attachment stored once is read back whole for sending.
func TestAttachmentBlobsRoundTrip(t *testing.T) {
	conn := migratedDatabase(t)
	ctx := context.Background()
	store := db.NewStore(conn)
	file := model.Attachment{FileName: "notice.pdf", ContentType: "application/pdf", DataBase64: "JVBERi0xLjQK"}
	stored, err := emailutil.StoreAttachmentBlobs(ctx, store, []model.Attachment{file, file})
	if err != nil {
		t.Fatal(err)
	}
	if stored[0].BlobID == "" || stored[0].BlobID != stored[1].BlobID || stored[0].DataBase64 != "" {
		t.Fatalf("stored = %+v", stored)
	}
	var copies int
	if err := conn.QueryRow(`SELECT count(*) FROM email_attachment_blobs`).Scan(&copies); err != nil || copies != 1 {
		t.Fatalf("%d copies stored (%v)", copies, err)
	}
	loaded, err := emailutil.LoadAttachmentBlobs(ctx, store, stored[:1])
	if err != nil {
		t.Fatal(err)
	}
	if string(loaded[0].Data) != "%PDF-1.4\n" {
		t.Fatalf("loaded %q", loaded[0].Data)
	}
}
