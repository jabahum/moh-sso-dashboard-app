package notification_delivery

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
)

// A notification's deliveries are read a page at a time, oldest first, with
// the total beside them.
func TestNotificationDeliveriesArePagedPostgres(t *testing.T) {
	conn := outcomeTestDatabase(t)
	ctx := context.Background()
	repo := NewNotificationDeliveryRepository(db.NewStore(conn), *logger.NewLogger())

	notificationID, other := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{notificationID, other} {
		if _, err := conn.ExecContext(ctx, `INSERT INTO notifications (id, type, title, message, target_role) VALUES ($1, 'test', 'T', 'M', 'admin')`, id); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now().UTC().Add(-time.Hour)
	want := make([]uuid.UUID, 0, 7)
	for i := 0; i < 7; i++ {
		id := uuid.New()
		want = append(want, id)
		if _, err := conn.ExecContext(ctx, `INSERT INTO notification_deliveries (id, notification_id, channel, status, created_at)
			VALUES ($1, $2, 'email', 'PENDING', $3)`, id, notificationID, start.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO notification_deliveries (id, notification_id, channel, status) VALUES ($1, $2, 'sms', 'SENT')`, uuid.New(), other); err != nil {
		t.Fatal(err)
	}

	var got []uuid.UUID
	for offset := int32(0); offset < 9; offset += 3 {
		page, err := repo.ListByNotificationID(ctx, notificationID, 3, offset)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) > 3 {
			t.Fatalf("page at %d has %d rows", offset, len(page))
		}
		for _, d := range page {
			got = append(got, d.ID)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("paged through %d deliveries, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("delivery %d out of order", i)
		}
	}
	if total, err := repo.CountByNotificationID(ctx, notificationID); err != nil || total != 7 {
		t.Fatalf("total %d %v", total, err)
	}
}
