package notification_delivery

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
)

// The delivery state rules the workers and the console rely on: a retry or
// cancel never touches a delivery being sent, a worker's outcome never
// overwrites a state set meanwhile, a stopping worker's untried claims go back
// without using an attempt, and a dead worker's deliveries are released
// (email queued again, SMS failed so it is not sent twice).
func TestDeliveryStateRules(t *testing.T) {
	conn := migratedDatabase(t)
	ctx := context.Background()
	repo := NewNotificationDeliveryRepository(db.NewStore(conn), *logger.NewLogger())
	notificationID := newNotification(t, conn)
	add := func(channel, status string, attempts int) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := conn.QueryRow(`INSERT INTO notification_deliveries (notification_id, channel, status, attempts, max_attempts, locked_at)
			VALUES ($1, $2, $3, $4, 5, CASE WHEN $3 = 'PROCESSING' THEN now() END) RETURNING id`, notificationID, channel, status, attempts).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	state := func(id uuid.UUID) (string, int32) {
		t.Helper()
		var status string
		var attempts int32
		if err := conn.QueryRow(`SELECT status, attempts FROM notification_deliveries WHERE id = $1`, id).Scan(&status, &attempts); err != nil {
			t.Fatal(err)
		}
		return status, attempts
	}

	// Retry: waiting and failed deliveries only; a failed one starts afresh.
	for status, allowed := range map[string]bool{"PENDING": true, "RETRY": true, "FAILED": true, "PROCESSING": false, "SENT": false, "CANCELLED": false} {
		id := add("email", status, 5)
		ok, err := repo.Requeue(ctx, id)
		if err != nil || ok != allowed {
			t.Fatalf("requeue %s: ok=%v err=%v", status, ok, err)
		}
		got, attempts := state(id)
		if allowed && (got != "RETRY" || (status == "FAILED") != (attempts == 0)) {
			t.Fatalf("requeue %s left %s with %d attempts", status, got, attempts)
		}
		if !allowed && got != status {
			t.Fatalf("a refused requeue changed %s to %s", status, got)
		}
	}

	// Cancel: waiting deliveries only.
	for status, allowed := range map[string]bool{"PENDING": true, "RETRY": true, "FAILED": false, "PROCESSING": false, "SENT": false} {
		id := add("sms", status, 0)
		ok, err := repo.Cancel(ctx, id)
		if err != nil || ok != allowed {
			t.Fatalf("cancel %s: ok=%v err=%v", status, ok, err)
		}
		if got, _ := state(id); (got == "CANCELLED") != allowed {
			t.Fatalf("cancel %s left %s", status, got)
		}
	}

	// A worker's outcome applies only while it holds the delivery.
	cancelled := add("email", "CANCELLED", 1)
	if err := repo.MarkRetry(ctx, db.MarkNotificationDeliveryRetryParams{ID: cancelled, LastError: sql.NullString{String: "x", Valid: true}, Column3: "30 seconds"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.MarkSentWithProvider(ctx, MarkSentWithProviderParams{ID: cancelled}); err != nil {
		t.Fatal(err)
	}
	if got, _ := state(cancelled); got != "CANCELLED" {
		t.Fatalf("a worker outcome overwrote CANCELLED with %s", got)
	}
	held := add("email", "PROCESSING", 0)
	if err := repo.MarkSentWithProvider(ctx, MarkSentWithProviderParams{ID: held}); err != nil {
		t.Fatal(err)
	}
	if got, _ := state(held); got != "SENT" {
		t.Fatalf("the worker's own outcome was dropped: %s", got)
	}

	// Release hands untried claims back without using an attempt.
	fresh, tried := add("email", "PROCESSING", 0), add("email", "PROCESSING", 2)
	if err := repo.Release(ctx, []uuid.UUID{fresh, tried, held}); err != nil {
		t.Fatal(err)
	}
	if got, attempts := state(fresh); got != "PENDING" || attempts != 0 {
		t.Fatalf("released fresh delivery: %s/%d", got, attempts)
	}
	if got, attempts := state(tried); got != "RETRY" || attempts != 2 {
		t.Fatalf("released retried delivery: %s/%d", got, attempts)
	}
	if got, _ := state(held); got != "SENT" {
		t.Fatalf("release touched a sent delivery: %s", got)
	}

	// A dead worker's deliveries: only old claims of the given channel.
	stuckEmail, stuckSMS, recentEmail := add("email", "PROCESSING", 1), add("sms", "PROCESSING", 0), add("email", "PROCESSING", 0)
	if _, err := conn.Exec(`UPDATE notification_deliveries SET locked_at = now() - interval '20 minutes' WHERE id IN ($1, $2)`, stuckEmail, stuckSMS); err != nil {
		t.Fatal(err)
	}
	if n, err := repo.ResetStuck(ctx, "email"); err != nil || n != 1 {
		t.Fatalf("reset email: n=%d err=%v", n, err)
	}
	if got, attempts := state(stuckEmail); got != "RETRY" || attempts != 2 {
		t.Fatalf("stuck email: %s/%d, want RETRY with the try counted", got, attempts)
	}
	if got, _ := state(recentEmail); got != "PROCESSING" {
		t.Fatalf("a delivery being sent now was reset: %s", got)
	}
	if n, err := repo.ResetStuck(ctx, "sms"); err != nil || n != 1 {
		t.Fatalf("reset sms: n=%d err=%v", n, err)
	}
	if got, _ := state(stuckSMS); got != "FAILED" {
		t.Fatalf("stuck sms: %s, want FAILED so it is not sent twice", got)
	}
}
