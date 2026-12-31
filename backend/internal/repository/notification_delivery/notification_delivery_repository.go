package notification_delivery

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	"github.com/sqlc-dev/pqtype"
)

// NewDelivery is one delivery to store with CreateBatch. A delivery stored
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
	// CreateBatch stores all of a notification's deliveries in one
	// transaction: either every delivery is queued or none is.
	CreateBatch(ctx context.Context, notificationID uuid.UUID, deliveries []NewDelivery) error

	ListByNotificationID(ctx context.Context, notificationID uuid.UUID) ([]db.NotificationDelivery, error)
	GetByID(ctx context.Context, id uuid.UUID) (db.NotificationDelivery, error)

	ClaimPending(ctx context.Context, channel string, limit int32) ([]db.NotificationDelivery, error)

	MarkSent(ctx context.Context, id uuid.UUID) error
	MarkSentWithProvider(ctx context.Context, arg MarkSentWithProviderParams) error
	MarkRetry(ctx context.Context, arg db.MarkNotificationDeliveryRetryParams) error
	MarkFailed(ctx context.Context, arg db.MarkNotificationDeliveryFailedParams) error
	Cancel(ctx context.Context, id uuid.UUID) error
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
