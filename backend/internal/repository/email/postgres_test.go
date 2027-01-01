package email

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
	"github.com/moh-sso-dashboard/internal/config"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
	"github.com/moh-sso-dashboard/internal/model"
)

// outboxTestDatabase returns a database whose fresh schema holds only the
// email_outbox table (migration 000020). Set MOH_REGISTRY_TEST_DATABASE_URL to
// run it.
func outboxTestDatabase(t *testing.T) *sql.DB {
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
	ctx := context.Background()
	schema := "outbox_test_" + uuid.NewString()[:8]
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

	migration, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", "000020_create_email_outbox_schema.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	return conn
}

func outboxStatus(t *testing.T, conn *sql.DB, id string) (status string, attempts int32, scheduledAt sql.NullTime) {
	t.Helper()
	err := conn.QueryRow(`SELECT status, attempts, scheduled_at FROM email_outbox WHERE id = $1`, id).Scan(&status, &attempts, &scheduledAt)
	if err != nil {
		t.Fatal(err)
	}
	return status, attempts, scheduledAt
}

func TestEmailOutboxPostgres(t *testing.T) {
	conn := outboxTestDatabase(t)
	repo := NewEmailRepository(&config.Config{}, db.NewStore(conn), *logger.NewLogger())
	ctx := context.Background()
	enqueue := func() string {
		t.Helper()
		item, err := repo.Enqueue(ctx, model.Message{
			To:       []model.Address{{Email: "user@example.org"}},
			Subject:  "Hello",
			TextBody: "Hello",
		})
		if err != nil {
			t.Fatal(err)
		}
		return item.ID
	}
	claim := func() []string {
		t.Helper()
		items, err := repo.ClaimNextBatch(ctx, 20)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]string, 0, len(items))
		for _, item := range items {
			ids = append(ids, item.ID)
		}
		return ids
	}

	t.Run("a retry waits out its backoff before it is claimed again", func(t *testing.T) {
		id := enqueue()
		if got := claim(); len(got) != 1 || got[0] != id {
			t.Fatalf("claimed %v, want %s", got, id)
		}
		if err := repo.MarkRetry(ctx, id, 1, "smtp unavailable", 30*time.Second); err != nil {
			t.Fatal(err)
		}
		status, attempts, scheduledAt := outboxStatus(t, conn, id)
		if status != "RETRYING" || attempts != 1 || !scheduledAt.Valid || time.Until(scheduledAt.Time) < 20*time.Second {
			t.Fatalf("after retry: %s, %d attempts, scheduled %v; want RETRYING, 1, ~30s ahead", status, attempts, scheduledAt)
		}
		if got := claim(); len(got) != 0 {
			t.Fatalf("claimed %v during the backoff", got)
		}
		if _, err := conn.Exec(`UPDATE email_outbox SET scheduled_at = now() - interval '1 second' WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
		if got := claim(); len(got) != 1 {
			t.Fatalf("claimed %v after the backoff, want the email", got)
		}
		if err := repo.MarkSent(ctx, id); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("emails stuck in PROCESSING are released and the attempt counted", func(t *testing.T) {
		retried, exhausted, recent := enqueue(), enqueue(), enqueue()
		if got := claim(); len(got) != 3 {
			t.Fatalf("claimed %v, want 3 emails", got)
		}
		if _, err := conn.Exec(`UPDATE email_outbox SET locked_at = now() - interval '16 minutes' WHERE id IN ($1, $2)`, retried, exhausted); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(`UPDATE email_outbox SET attempts = 4 WHERE id = $1`, exhausted); err != nil {
			t.Fatal(err)
		}
		released, err := repo.ResetStuckJobs(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if released != 2 {
			t.Fatalf("released %d emails, want 2", released)
		}
		for id, want := range map[string]struct {
			status   string
			attempts int32
		}{retried: {"RETRYING", 1}, exhausted: {"FAILED", 5}, recent: {"PROCESSING", 0}} {
			status, attempts, _ := outboxStatus(t, conn, id)
			if status != want.status || attempts != want.attempts {
				t.Fatalf("email %s: %s with %d attempts, want %s with %d", id, status, attempts, want.status, want.attempts)
			}
		}
		if got := claim(); len(got) != 1 || got[0] != retried {
			t.Fatalf("claimed %v after release, want only %s", got, retried)
		}
	})

	t.Run("only a FAILED email is requeued, in place", func(t *testing.T) {
		failed, pending := enqueue(), enqueue()
		if err := repo.MarkFailed(ctx, failed, 5, "smtp unavailable"); err != nil {
			t.Fatal(err)
		}
		var before int
		if err := conn.QueryRow(`SELECT count(*) FROM email_outbox`).Scan(&before); err != nil {
			t.Fatal(err)
		}
		if ok, err := repo.RequeueFailed(ctx, failed); err != nil || !ok {
			t.Fatalf("requeue failed email: %v, %v", ok, err)
		}
		if ok, err := repo.RequeueFailed(ctx, failed); err != nil || ok {
			t.Fatalf("second requeue of the same email: %v, %v; want false", ok, err)
		}
		if ok, err := repo.RequeueFailed(ctx, pending); err != nil || ok {
			t.Fatalf("requeue pending email: %v, %v; want false", ok, err)
		}
		status, attempts, _ := outboxStatus(t, conn, failed)
		if status != "PENDING" || attempts != 0 {
			t.Fatalf("requeued email: %s with %d attempts, want PENDING with 0", status, attempts)
		}
		var after int
		if err := conn.QueryRow(`SELECT count(*) FROM email_outbox`).Scan(&after); err != nil {
			t.Fatal(err)
		}
		if after != before {
			t.Fatalf("requeue changed the email count from %d to %d", before, after)
		}
	})

	t.Run("only sent emails past the retention are deleted", func(t *testing.T) {
		old, fresh := enqueue(), enqueue()
		for _, id := range []string{old, fresh} {
			if err := repo.MarkSent(ctx, id); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := conn.Exec(`UPDATE email_outbox SET sent_at = now() - interval '31 days' WHERE id = $1`, old); err != nil {
			t.Fatal(err)
		}
		deleted, err := repo.DeleteSentOlderThan(ctx, sql.NullTime{Time: time.Now().Add(-30 * 24 * time.Hour), Valid: true})
		if err != nil {
			t.Fatal(err)
		}
		if deleted != 1 {
			t.Fatalf("deleted %d emails, want 1", deleted)
		}
		if _, err := repo.GetByID(ctx, fresh); err != nil {
			t.Fatalf("recent sent email was deleted: %v", err)
		}
	})
}

// An email carrying a private link keeps no content once sent; an ordinary
// one keeps its content.
func TestPrivateEmailKeepsNoContentOnceSent(t *testing.T) {
	conn := outboxTestDatabase(t)
	repo := NewEmailRepository(&config.Config{}, db.NewStore(conn), *logger.NewLogger())
	ctx := context.Background()
	send := func(metadata map[string]string) *OutboxMessage {
		t.Helper()
		item, err := repo.Enqueue(ctx, model.Message{
			To: []model.Address{{Email: "user@example.org"}}, Subject: "Confirm",
			TextBody: "https://portal/confirm?token=secret", HTMLBody: "<a>secret</a>",
			TemplateData: model.TemplateData{"ActionURL": "secret"}, Metadata: metadata,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.MarkSent(ctx, item.ID); err != nil {
			t.Fatal(err)
		}
		got, err := repo.GetByID(ctx, item.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	private := send(map[string]string{model.MessagePrivateKey: "true"})
	if private.Message.TextBody != "" || private.Message.HTMLBody != "" || len(private.Message.TemplateData) != 0 {
		t.Fatalf("a sent private email kept its content: %+v", private.Message)
	}
	if private.Message.Subject != "Confirm" || private.Status != "SENT" {
		t.Fatalf("sent private email: %+v", private)
	}
	plain := send(nil)
	if plain.Message.TextBody == "" || plain.Message.HTMLBody == "" {
		t.Fatalf("an ordinary email lost its content: %+v", plain.Message)
	}
}
