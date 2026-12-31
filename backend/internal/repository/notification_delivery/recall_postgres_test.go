package notification_delivery

import (
	"context"
	"testing"

	"github.com/google/uuid"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
)

// Deleting an announcement withdraws its email and SMS that are not sent yet,
// including emails waiting in the outbox, and nothing else.
func TestRecallAnnouncementWithdrawsOnlyUnsentSends(t *testing.T) {
	conn := migratedDatabase(t)
	ctx := context.Background()
	repo := NewNotificationDeliveryRepository(db.NewStore(conn), *logger.NewLogger())
	announcement, other := uuid.New(), uuid.New()

	notification := func(kind string, announcementID uuid.UUID) uuid.UUID {
		var id uuid.UUID
		if err := conn.QueryRow(`INSERT INTO notifications (type, title, message, target_role, metadata)
			VALUES ($1, 't', 'm', 'admin', jsonb_build_object('announcement_id', $2::text)) RETURNING id`, kind, announcementID.String()).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	delivery := func(notificationID uuid.UUID, channel, status string) uuid.UUID {
		var id uuid.UUID
		if err := conn.QueryRow(`INSERT INTO notification_deliveries (notification_id, channel, status, max_attempts)
			VALUES ($1, $2, $3, 5) RETURNING id`, notificationID, channel, status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	outbox := func(deliveryID uuid.UUID, status string) uuid.UUID {
		var id uuid.UUID
		if err := conn.QueryRow(`INSERT INTO email_outbox (to_addresses, subject, status, metadata)
			VALUES ('[]', 's', $2, jsonb_build_object('delivery_id', $1::text)) RETURNING id`, deliveryID.String(), status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	published := notification("ANNOUNCEMENT_PUBLISHED", announcement)
	pendingEmail := delivery(published, "email", "PENDING")
	retrySMS := delivery(published, "sms", "RETRY")
	sendingSMS := delivery(published, "sms", "PROCESSING")
	handedOff := delivery(published, "email", "SENT")
	waiting := outbox(handedOff, "PENDING")
	alreadySent := outbox(delivery(published, "email", "SENT"), "SENT")
	inApp := delivery(published, "in_app", "SENT")
	otherAnnouncement := delivery(notification("ANNOUNCEMENT_PUBLISHED", other), "email", "PENDING")
	adminAlert := delivery(notification("ANNOUNCEMENT_UPDATED", announcement), "email", "PENDING")

	withdrawn, err := repo.RecallAnnouncement(ctx, announcement)
	if err != nil {
		t.Fatal(err)
	}
	if withdrawn != 3 {
		t.Fatalf("withdrew %d, want 3", withdrawn)
	}
	status := func(table string, id uuid.UUID) string {
		var value string
		if err := conn.QueryRow(`SELECT status FROM `+table+` WHERE id = $1`, id).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	for id, want := range map[uuid.UUID]string{
		pendingEmail: "CANCELLED", retrySMS: "CANCELLED", sendingSMS: "PROCESSING", handedOff: "SENT",
		inApp: "SENT", otherAnnouncement: "PENDING", adminAlert: "PENDING",
	} {
		if got := status("notification_deliveries", id); got != want {
			t.Errorf("delivery %s: %s, want %s", id, got, want)
		}
	}
	if got := status("email_outbox", waiting); got != "CANCELLED" {
		t.Errorf("waiting outbox email: %s", got)
	}
	if got := status("email_outbox", alreadySent); got != "SENT" {
		t.Errorf("sent outbox email: %s", got)
	}
	var outcome string
	if err := conn.QueryRow(`SELECT notification_delivery_outcome($1, 'email', 'SENT')`, handedOff).Scan(&outcome); err != nil || outcome != "CANCELLED" {
		t.Errorf("withdrawn email outcome = %q (%v)", outcome, err)
	}
	if again, err := repo.RecallAnnouncement(ctx, announcement); err != nil || again != 0 {
		t.Fatalf("second recall withdrew %d (%v)", again, err)
	}
}
