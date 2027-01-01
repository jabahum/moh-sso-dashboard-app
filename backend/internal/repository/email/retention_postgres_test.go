package email

import (
	"context"
	"database/sql"
	"encoding/base64"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/moh-sso-dashboard/internal/config"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	emailutil "github.com/moh-sso-dashboard/internal/email"
	logger "github.com/moh-sso-dashboard/internal/log"
	"github.com/moh-sso-dashboard/internal/model"
)

// migratedOutboxDatabase returns a database in a fresh schema with every
// migration applied, so queries can join the outbox, notification deliveries
// and stored attachment files. Set MOH_REGISTRY_TEST_DATABASE_URL to run it.
func migratedOutboxDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MOH_REGISTRY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MOH_REGISTRY_TEST_DATABASE_URL to run PostgreSQL email outbox tests")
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
	schema := "outbox_retention_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	if _, err := admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE"); err != nil {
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
	conn.SetMaxOpenConns(1)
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

func outboxRowExists(t *testing.T, conn *sql.DB, id string) bool {
	t.Helper()
	var exists bool
	if err := conn.QueryRow(`SELECT EXISTS (SELECT 1 FROM email_outbox WHERE id = $1)`, id).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func blobExists(t *testing.T, conn *sql.DB, id string) bool {
	t.Helper()
	var exists bool
	if err := conn.QueryRow(`SELECT EXISTS (SELECT 1 FROM email_attachment_blobs WHERE id = $1)`, id).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

// newDelivery stores an email delivery of a new notification, with the given
// payload, and returns its ID.
func newDelivery(t *testing.T, conn *sql.DB, payload string) string {
	t.Helper()
	var notificationID, deliveryID string
	if err := conn.QueryRow(`INSERT INTO notifications (type, title, message, target_role) VALUES ('ANNOUNCEMENT_PUBLISHED', 't', 'm', 'admin') RETURNING id`).Scan(&notificationID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(`INSERT INTO notification_deliveries (notification_id, channel, status, payload) VALUES ($1, 'email', 'SENT', $2::jsonb) RETURNING id`, notificationID, payload).Scan(&deliveryID); err != nil {
		t.Fatal(err)
	}
	return deliveryID
}

// SENT emails go by when they were sent, FAILED and CANCELLED ones by when
// they last changed; unfinished emails and the failed email of a delivery that
// still exists stay.
func TestFinishedEmailsArePrunedAfterRetention(t *testing.T) {
	conn := migratedOutboxDatabase(t)
	repo := NewEmailRepository(&config.Config{}, db.NewStore(conn), *logger.NewLogger())
	ctx := context.Background()

	enqueue := func(status string, ageDays int, metadata map[string]string) string {
		t.Helper()
		item, err := repo.Enqueue(ctx, model.Message{
			To:       []model.Address{{Email: "user@example.org"}},
			Subject:  "Retention",
			TextBody: "Body",
			Metadata: metadata,
		})
		if err != nil {
			t.Fatal(err)
		}
		age := time.Duration(ageDays) * 24 * time.Hour
		if _, err := conn.Exec(`
			UPDATE email_outbox
			SET status = $2,
			    updated_at = now() - $3 * interval '1 second',
			    sent_at = CASE WHEN $2 = 'SENT' THEN now() - $3 * interval '1 second' END
			WHERE id = $1`, item.ID, status, age.Seconds()); err != nil {
			t.Fatal(err)
		}
		return item.ID
	}

	deliveryID := newDelivery(t, conn, `{}`)
	oldSent := enqueue("SENT", 31, nil)
	freshSent := enqueue("SENT", 2, nil)
	oldFailed := enqueue("FAILED", 31, nil)
	freshFailed := enqueue("FAILED", 2, nil)
	oldCancelled := enqueue("CANCELLED", 31, nil)
	oldPending := enqueue("PENDING", 31, nil)
	failedOfDelivery := enqueue("FAILED", 31, map[string]string{"delivery_id": deliveryID})
	failedOfGoneDelivery := enqueue("FAILED", 31, map[string]string{"delivery_id": uuid.NewString()})
	failedOddDeliveryID := enqueue("FAILED", 31, map[string]string{"delivery_id": "not-a-uuid"})

	cutoff := time.Now().Add(-30 * 24 * time.Hour)
	deleted, err := repo.DeleteFinishedBatch(ctx, cutoff, 2)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Fatalf("one batch of 2 deleted %d emails", deleted)
	}
	deleted, err = repo.DeleteFinishedBatch(ctx, cutoff, 500)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 3 {
		t.Fatalf("second batch deleted %d emails, want the other 3", deleted)
	}

	for _, id := range []string{oldSent, oldFailed, oldCancelled, failedOfGoneDelivery, failedOddDeliveryID} {
		if outboxRowExists(t, conn, id) {
			t.Fatalf("finished email %s past the retention was kept", id)
		}
	}
	for _, id := range []string{freshSent, freshFailed, oldPending, failedOfDelivery} {
		if !outboxRowExists(t, conn, id) {
			t.Fatalf("email %s was deleted but should stay", id)
		}
	}
}

// Enqueue stores attachment bytes once and the row refers to them by blob_id.
func TestEnqueueStoresAttachmentsAsBlobs(t *testing.T) {
	conn := migratedOutboxDatabase(t)
	store := db.NewStore(conn)
	repo := NewEmailRepository(&config.Config{}, store, *logger.NewLogger())
	ctx := context.Background()

	pdf := []byte("%PDF-1.4\nreport")
	attachments, err := emailutil.NormalizeAttachments(nil, []model.Attachment{{
		FileName: "report.pdf", ContentType: "application/pdf", DataBase64: base64.StdEncoding.EncodeToString(pdf),
	}})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for range 2 {
		item, err := repo.Enqueue(ctx, model.Message{
			To:          []model.Address{{Email: "user@example.org"}},
			Subject:     "Monthly report",
			TextBody:    "Attached.",
			Attachments: attachments,
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, item.ID)
	}

	var raw string
	if err := conn.QueryRow(`SELECT attachments::text FROM email_outbox WHERE id = $1`, ids[0]).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "data_base64") || !strings.Contains(raw, "blob_id") {
		t.Fatalf("outbox row keeps the file inline: %s", raw)
	}
	var copies int
	if err := conn.QueryRow(`SELECT count(*) FROM email_attachment_blobs`).Scan(&copies); err != nil || copies != 1 {
		t.Fatalf("%d copies stored (%v), want 1", copies, err)
	}

	item, err := repo.GetByID(ctx, ids[1])
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := emailutil.LoadAttachmentBlobs(ctx, store, item.Message.Attachments)
	if err != nil {
		t.Fatal(err)
	}
	if string(loaded[0].Data) != string(pdf) {
		t.Fatalf("loaded %q", loaded[0].Data)
	}
}

// A stored file is deleted only when it is past the grace period and neither
// an outbox email nor a notification delivery refers to it. Storing a file
// again restarts its grace period.
func TestUnreferencedAttachmentBlobsArePruned(t *testing.T) {
	conn := migratedOutboxDatabase(t)
	store := db.NewStore(conn)
	repo := NewEmailRepository(&config.Config{}, store, *logger.NewLogger())
	ctx := context.Background()

	put := func(content string) string {
		t.Helper()
		stored, err := emailutil.StoreAttachmentBlobs(ctx, store, []model.Attachment{{FileName: content + ".pdf", Data: []byte(content)}})
		if err != nil {
			t.Fatal(err)
		}
		return stored[0].BlobID
	}
	age := func(id string) {
		t.Helper()
		if _, err := conn.Exec(`UPDATE email_attachment_blobs SET created_at = now() - interval '2 days' WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}

	ofOutbox, ofDelivery, unused, fresh, storedAgain := put("outbox"), put("delivery"), put("unused"), put("fresh"), put("again")
	for _, id := range []string{ofOutbox, ofDelivery, unused, storedAgain} {
		age(id)
	}
	if _, err := repo.Enqueue(ctx, model.Message{
		To: []model.Address{{Email: "user@example.org"}}, Subject: "s", TextBody: "b",
		Attachments: []model.Attachment{{FileName: "outbox.pdf", BlobID: ofOutbox}},
	}); err != nil {
		t.Fatal(err)
	}
	newDelivery(t, conn, `{"attachments":[{"file_name":"delivery.pdf","blob_id":"`+ofDelivery+`"}]}`)
	// Deliveries and emails with no attachments, or odd payloads, are skipped.
	newDelivery(t, conn, `{"attachments":"none"}`)
	newDelivery(t, conn, `{"attachments":["x", 1]}`)
	put("again")

	deleted, err := repo.DeleteUnreferencedAttachmentBlobs(ctx, time.Now().Add(-24*time.Hour), 500)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 1 || blobExists(t, conn, unused) {
		t.Fatalf("deleted %d files; the unused one still stored: %v", deleted, blobExists(t, conn, unused))
	}
	for _, id := range []string{ofOutbox, ofDelivery, fresh, storedAgain} {
		if !blobExists(t, conn, id) {
			t.Fatalf("file %s was deleted while still needed", id)
		}
	}
}
