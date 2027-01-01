package notification_delivery

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	"github.com/sqlc-dev/pqtype"
)

// NewDelivery is one delivery to store with its notification. A delivery stored
// as SENT (in-app ones) gets sent_at set at once.
type NewDelivery struct {
	Channel        string
	Status         string
	Recipient      pqtype.NullRawMessage
	TemplateName   string
	TemplateData   pqtype.NullRawMessage
	Payload        pqtype.NullRawMessage
	ScheduledAt    sql.NullTime
	MaxAttempts    int32
	Provider       string
	ProviderStatus string
}

type MarkSentWithProviderParams struct {
	ID                uuid.UUID
	Provider          sql.NullString
	ProviderMessageID sql.NullString
	ProviderStatus    sql.NullString
	ProviderResponse  pqtype.NullRawMessage
}

type NotificationDeliveryRepository interface {
	Create(ctx context.Context, arg db.CreateNotificationDeliveryParams) (db.NotificationDelivery, error)
	// ListByNotificationID returns one page of a notification's deliveries,
	// oldest first; CountByNotificationID says how many there are in all.
	ListByNotificationID(ctx context.Context, notificationID uuid.UUID, limit, offset int32) ([]db.NotificationDelivery, error)
	CountByNotificationID(ctx context.Context, notificationID uuid.UUID) (int64, error)
	GetByID(ctx context.Context, id uuid.UUID) (db.NotificationDelivery, error)

	ClaimPending(ctx context.Context, channel string, limit int32) ([]db.NotificationDelivery, error)

	// The worker's outcomes. Each applies only while the delivery is still
	// PROCESSING, so none overwrites a state set in the meantime.
	MarkSent(ctx context.Context, id uuid.UUID) error
	MarkSentWithProvider(ctx context.Context, arg MarkSentWithProviderParams) error
	MarkRetry(ctx context.Context, arg db.MarkNotificationDeliveryRetryParams) error
	MarkFailed(ctx context.Context, arg db.MarkNotificationDeliveryFailedParams) error
	// Release hands back claimed deliveries a worker did not try, without
	// using an attempt.
	Release(ctx context.Context, ids []uuid.UUID) error
	// ResetStuck releases the channel's deliveries left PROCESSING by a worker
	// that died mid-send, and returns how many it released.
	ResetStuck(ctx context.Context, channel string) (int64, error)

	// An administrator's cancel and retry. Each reports false when the
	// delivery is not in a state that allows it (see the queries).
	Cancel(ctx context.Context, id uuid.UUID) (bool, error)
	Requeue(ctx context.Context, id uuid.UUID) (bool, error)
	// RecallAnnouncement withdraws a deleted announcement's email and SMS that
	// are not sent yet, including emails waiting in the outbox, and returns
	// how many it withdrew.
	RecallAnnouncement(ctx context.Context, announcementID uuid.UUID) (int64, error)

	CountPendingByChannel(ctx context.Context, channel string) (int64, error)
	List(ctx context.Context, arg db.ListNotificationDeliveriesParams) ([]db.NotificationDelivery, error)
	Count(ctx context.Context, arg db.CountNotificationDeliveriesParams) (int64, error)
	ListMetrics(ctx context.Context) ([]db.ListNotificationDeliveryMetricsRow, error)
	// EmailOutboxForDeliveries returns the newest outbox email of each given
	// email delivery that has one.
	EmailOutboxForDeliveries(ctx context.Context, deliveryIDs []uuid.UUID) ([]db.ListEmailOutboxForDeliveriesRow, error)
}
