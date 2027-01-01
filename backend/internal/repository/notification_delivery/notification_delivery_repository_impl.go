package notification_delivery

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
	"github.com/sqlc-dev/pqtype"
)

type notificationDeliveryRepository struct {
	store  db.Store
	db     *sql.DB
	logger *logger.Logger
}

func NewNotificationDeliveryRepository(
	store db.Store,
	logger logger.Logger,
) NotificationDeliveryRepository {
	var primaryDB *sql.DB
	if sqlStore, ok := store.(*db.SQLStore); ok && sqlStore != nil {
		primaryDB = sqlStore.DB()
	}

	return &notificationDeliveryRepository{
		store:  store,
		db:     primaryDB,
		logger: &logger,
	}
}

func (r *notificationDeliveryRepository) Create(
	ctx context.Context,
	arg db.CreateNotificationDeliveryParams,
) (db.NotificationDelivery, error) {
	delivery, err := r.store.CreateNotificationDelivery(ctx, arg)
	if err != nil {
		r.logger.Error(
			"failed to create notification delivery",
			"error", err,
			"notification_id", arg.NotificationID,
			"channel", arg.Channel,
		)

		return db.NotificationDelivery{}, fmt.Errorf("create notification delivery: %w", err)
	}

	r.logger.Info(
		"notification delivery created",
		"delivery_id", delivery.ID,
		"notification_id", delivery.NotificationID,
		"channel", delivery.Channel,
		"status", delivery.Status,
	)

	return delivery, nil
}

// deliveryBatchSize bounds the rows one INSERT carries.
const deliveryBatchSize = 500

// InsertDeliveries stores a notification's deliveries inside the caller's
// transaction, so the notification and its deliveries are stored together.
func InsertDeliveries(ctx context.Context, tx *sql.Tx, notificationID uuid.UUID, deliveries []NewDelivery) error {
	for start := 0; start < len(deliveries); start += deliveryBatchSize {
		end := min(start+deliveryBatchSize, len(deliveries))
		if err := insertDeliveryRows(ctx, tx, notificationID, deliveries[start:end]); err != nil {
			return err
		}
	}
	return nil
}

func insertDeliveryRows(ctx context.Context, tx *sql.Tx, notificationID uuid.UUID, rows []NewDelivery) error {
	n := len(rows)
	channels, statuses := make([]string, n), make([]string, n)
	recipients, templateNames, templateData, payloads := make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	scheduled, providers, providerStatuses := make([]string, n), make([]string, n), make([]string, n)
	maxAttempts := make([]int64, n)
	raw := func(value pqtype.NullRawMessage) string {
		if !value.Valid {
			return ""
		}
		return string(value.RawMessage)
	}
	for i, row := range rows {
		channels[i], statuses[i] = row.Channel, row.Status
		recipients[i], templateNames[i], templateData[i], payloads[i] = raw(row.Recipient), row.TemplateName, raw(row.TemplateData), raw(row.Payload)
		if row.ScheduledAt.Valid {
			scheduled[i] = row.ScheduledAt.Time.UTC().Format(time.RFC3339Nano)
		}
		providers[i], providerStatuses[i] = row.Provider, row.ProviderStatus
		maxAttempts[i] = int64(row.MaxAttempts)
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO notification_deliveries (
			notification_id, channel, status, recipient, template_name, template_data, payload,
			scheduled_at, attempts, max_attempts, sent_at, provider, provider_status
		)
		SELECT $1, d.channel, d.status, NULLIF(d.recipient, '')::jsonb, NULLIF(d.template_name, ''),
		       NULLIF(d.template_data, '')::jsonb, NULLIF(d.payload, '')::jsonb,
		       NULLIF(d.scheduled_at, '')::timestamptz, 0, d.max_attempts,
		       CASE WHEN d.status = 'SENT' THEN now() END, NULLIF(d.provider, ''), NULLIF(d.provider_status, '')
		FROM unnest($2::text[], $3::text[], $4::text[], $5::text[], $6::text[], $7::text[], $8::text[], $9::int[], $10::text[], $11::text[])
		     AS d(channel, status, recipient, template_name, template_data, payload, scheduled_at, max_attempts, provider, provider_status)
	`, notificationID, pq.Array(channels), pq.Array(statuses), pq.Array(recipients), pq.Array(templateNames),
		pq.Array(templateData), pq.Array(payloads), pq.Array(scheduled), pq.Array(maxAttempts), pq.Array(providers), pq.Array(providerStatuses))
	if err != nil {
		return fmt.Errorf("insert notification deliveries: %w", err)
	}
	return nil
}

func (r *notificationDeliveryRepository) ListByNotificationID(
	ctx context.Context,
	notificationID uuid.UUID,
	limit, offset int32,
) ([]db.NotificationDelivery, error) {
	deliveries, err := r.store.ListNotificationDeliveriesByNotificationID(ctx, db.ListNotificationDeliveriesByNotificationIDParams{
		NotificationID: notificationID,
		RowLimit:       limit,
		RowOffset:      offset,
	})
	if err != nil {
		return nil, fmt.Errorf("list notification deliveries by notification id: %w", err)
	}

	return deliveries, nil
}

func (r *notificationDeliveryRepository) CountByNotificationID(ctx context.Context, notificationID uuid.UUID) (int64, error) {
	count, err := r.store.CountNotificationDeliveriesByNotificationID(ctx, notificationID)
	if err != nil {
		return 0, fmt.Errorf("count notification deliveries by notification id: %w", err)
	}
	return count, nil
}

func (r *notificationDeliveryRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (db.NotificationDelivery, error) {
	delivery, err := r.store.GetNotificationDeliveryByID(ctx, id)
	if err != nil {
		return db.NotificationDelivery{}, fmt.Errorf("get notification delivery by id: %w", err)
	}

	return delivery, nil
}

func (r *notificationDeliveryRepository) ClaimPending(
	ctx context.Context,
	channel string,
	limit int32,
) ([]db.NotificationDelivery, error) {
	deliveries, err := r.store.ClaimPendingNotificationDeliveries(
		ctx,
		db.ClaimPendingNotificationDeliveriesParams{
			Channel: channel,
			Limit:   limit,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("claim pending notification deliveries: %w", err)
	}

	return deliveries, nil
}

func (r *notificationDeliveryRepository) MarkSent(
	ctx context.Context,
	id uuid.UUID,
) error {
	if err := r.store.MarkNotificationDeliverySent(ctx, id); err != nil {
		return fmt.Errorf("mark notification delivery sent: %w", err)
	}

	return nil
}

func (r *notificationDeliveryRepository) MarkSentWithProvider(
	ctx context.Context,
	arg MarkSentWithProviderParams,
) error {
	if r.db == nil {
		return r.MarkSent(ctx, arg.ID)
	}

	_, err := r.db.ExecContext(ctx, `
		UPDATE notification_deliveries
		SET
			status = 'SENT',
			sent_at = now(),
			locked_at = NULL,
			last_error = NULL,
			provider = $2,
			provider_message_id = $3,
			provider_status = $4,
			provider_response = $5,
			updated_at = now()
		WHERE id = $1
		  AND status = 'PROCESSING'
	`, arg.ID, arg.Provider, arg.ProviderMessageID, arg.ProviderStatus, arg.ProviderResponse)
	if err != nil {
		return fmt.Errorf("mark notification delivery sent with provider: %w", err)
	}

	return nil
}

func (r *notificationDeliveryRepository) MarkRetry(
	ctx context.Context,
	arg db.MarkNotificationDeliveryRetryParams,
) error {
	if err := r.store.MarkNotificationDeliveryRetry(ctx, arg); err != nil {
		return fmt.Errorf("mark notification delivery retry: %w", err)
	}

	return nil
}

func (r *notificationDeliveryRepository) MarkFailed(
	ctx context.Context,
	arg db.MarkNotificationDeliveryFailedParams,
) error {
	if err := r.store.MarkNotificationDeliveryFailed(ctx, arg); err != nil {
		return fmt.Errorf("mark notification delivery failed: %w", err)
	}

	return nil
}

func (r *notificationDeliveryRepository) RecallAnnouncement(ctx context.Context, announcementID uuid.UUID) (int64, error) {
	withdrawn, err := r.store.RecallAnnouncementDeliveries(ctx, announcementID.String())
	if err != nil {
		return 0, fmt.Errorf("recall announcement deliveries: %w", err)
	}
	return withdrawn, nil
}

func (r *notificationDeliveryRepository) Cancel(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.store.CancelNotificationDelivery(ctx, id)
	if err != nil {
		return false, fmt.Errorf("cancel notification delivery: %w", err)
	}
	return n > 0, nil
}

func (r *notificationDeliveryRepository) Requeue(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.store.RequeueNotificationDelivery(ctx, id)
	if err != nil {
		return false, fmt.Errorf("requeue notification delivery: %w", err)
	}
	return n > 0, nil
}

func (r *notificationDeliveryRepository) Release(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	if err := r.store.ReleaseNotificationDeliveries(ctx, ids); err != nil {
		return fmt.Errorf("release notification deliveries: %w", err)
	}
	return nil
}

func (r *notificationDeliveryRepository) ResetStuck(ctx context.Context, channel string) (int64, error) {
	n, err := r.store.ResetStuckNotificationDeliveries(ctx, channel)
	if err != nil {
		return 0, fmt.Errorf("reset stuck notification deliveries: %w", err)
	}
	return n, nil
}

func (r *notificationDeliveryRepository) CountPendingByChannel(
	ctx context.Context,
	channel string,
) (int64, error) {
	count, err := r.store.CountPendingNotificationDeliveriesByChannel(ctx, channel)
	if err != nil {
		return 0, fmt.Errorf("count pending notification deliveries by channel: %w", err)
	}

	return count, nil
}

func (r *notificationDeliveryRepository) List(
	ctx context.Context,
	arg db.ListNotificationDeliveriesParams,
) ([]db.NotificationDelivery, error) {
	deliveries, err := r.store.ListNotificationDeliveries(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("list notification deliveries: %w", err)
	}

	return deliveries, nil
}

func (r *notificationDeliveryRepository) Count(
	ctx context.Context,
	arg db.CountNotificationDeliveriesParams,
) (int64, error) {
	count, err := r.store.CountNotificationDeliveries(ctx, arg)
	if err != nil {
		return 0, fmt.Errorf("count notification deliveries: %w", err)
	}

	return count, nil
}

func (r *notificationDeliveryRepository) ListMetrics(
	ctx context.Context,
) ([]db.ListNotificationDeliveryMetricsRow, error) {
	metrics, err := r.store.ListNotificationDeliveryMetrics(ctx)
	if err != nil {
		return nil, fmt.Errorf("list notification delivery metrics: %w", err)
	}

	return metrics, nil
}

func (r *notificationDeliveryRepository) EmailOutboxForDeliveries(
	ctx context.Context,
	deliveryIDs []uuid.UUID,
) ([]db.ListEmailOutboxForDeliveriesRow, error) {
	if len(deliveryIDs) == 0 {
		return []db.ListEmailOutboxForDeliveriesRow{}, nil
	}
	ids := make([]string, len(deliveryIDs))
	for i, id := range deliveryIDs {
		ids[i] = id.String()
	}
	rows, err := r.store.ListEmailOutboxForDeliveries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list outbox emails for deliveries: %w", err)
	}
	return rows, nil
}
