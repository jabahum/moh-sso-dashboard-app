package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
	"github.com/moh-sso-dashboard/internal/model"
	notificationDeliveryRepo "github.com/moh-sso-dashboard/internal/repository/notification_delivery"
	"github.com/moh-sso-dashboard/internal/service"
	"github.com/mohuganda/moh-sso-dashboard/backend/core"
	"github.com/sqlc-dev/pqtype"
)

type NotificationEmailDeliveryWorker struct {
	status               *core.WorkerStatus
	heartbeat            func(context.Context)
	notificationDelivery notificationDeliveryRepo.NotificationDeliveryRepository
	emailSvc             service.EmailService
	pollDelay            time.Duration
	batchSize            int32
	maxRetries           int32
	logger               *logger.Logger
	lastStuckReset       time.Time
}

func NewNotificationEmailDeliveryWorker(
	notificationDelivery notificationDeliveryRepo.NotificationDeliveryRepository,
	emailSvc service.EmailService,
	pollDelay time.Duration,
	batchSize int32,
	maxRetries int32,
	logger *logger.Logger,
) (*NotificationEmailDeliveryWorker, error) {
	if notificationDelivery == nil {
		return nil, errors.New("notification delivery repository is required")
	}

	if emailSvc == nil {
		return nil, errors.New("email service is required")
	}

	if logger == nil {
		return nil, errors.New("logger is required")
	}

	if pollDelay <= 0 {
		pollDelay = 5 * time.Second
	}

	if batchSize <= 0 {
		batchSize = 20
	}

	if maxRetries <= 0 {
		maxRetries = 3
	}

	return &NotificationEmailDeliveryWorker{
		notificationDelivery: notificationDelivery,
		emailSvc:             emailSvc,
		pollDelay:            pollDelay,
		batchSize:            batchSize,
		maxRetries:           maxRetries,
		logger:               logger,
	}, nil
}

func (w *NotificationEmailDeliveryWorker) Start(ctx context.Context) error {
	if w == nil {
		return errors.New("notification email delivery worker is nil")
	}

	defer w.status.Stop()

	w.logger.Info(
		"notification email delivery worker started",
		"poll_delay", w.pollDelay.String(),
		"batch_size", w.batchSize,
		"max_retries", w.maxRetries,
	)

	for {
		select {
		case <-ctx.Done():
			w.logger.Info("notification email delivery worker stopped")
			return ctx.Err()
		default:
		}

		if err := w.process(ctx); err != nil {
			w.logger.Error(
				"notification email delivery worker error",
				"error", err,
			)
		}

		sleepWithContext(ctx, w.pollDelay)
	}
}

func (w *NotificationEmailDeliveryWorker) process(ctx context.Context) error {
	resetStuckDeliveries(ctx, w.notificationDelivery, w.logger, string(model.NotificationChannelEmail), &w.lastStuckReset)
	items, err := w.notificationDelivery.ClaimPending(
		ctx,
		string(model.NotificationChannelEmail),
		w.batchSize,
	)
	if ctx.Err() == nil {
		w.status.RecordPoll(time.Now(), err)
	}
	if err != nil {
		return fmt.Errorf("claim email notification deliveries: %w", err)
	}

	if w.heartbeat != nil {
		w.heartbeat(ctx)
	}
	if len(items) == 0 {
		return nil
	}

	for i, item := range items {
		if ctx.Err() != nil {
			releaseDeliveries(w.notificationDelivery, w.logger, items[i:])
			return nil
		}
		if w.heartbeat != nil {
			w.heartbeat(ctx)
		}
		if err := w.processOne(ctx, item); err != nil {
			w.logger.Error(
				"failed to process notification email delivery",
				"error", err,
				"delivery_id", item.ID,
				"notification_id", item.NotificationID,
			)
		}
	}

	return nil
}

func (w *NotificationEmailDeliveryWorker) processOne(
	ctx context.Context,
	item db.NotificationDelivery,
) error {
	// A delivery that has started is finished and recorded even when the
	// worker is asked to stop, so it is never left PROCESSING.
	ctx = context.WithoutCancel(ctx)
	msg, err := notificationDeliveryToEmailMessage(item)
	if err != nil {
		return w.failOrRetry(ctx, item, err)
	}

	ctx = platformMessageContext(ctx, msg.Metadata)
	logPlatformAttempt(ctx, "notification_dispatch_attempt", item.ID.String())
	if err := w.emailSvc.Queue(ctx, msg); err != nil {
		return w.failOrRetry(ctx, item, err)
	}

	if err := w.notificationDelivery.MarkSentWithProvider(
		ctx,
		notificationDeliveryRepo.MarkSentWithProviderParams{
			ID:             item.ID,
			Provider:       sqlNullString("email_queue"),
			ProviderStatus: sqlNullString("QUEUED"),
		},
	); err != nil {
		return fmt.Errorf("mark notification email delivery sent: %w", err)
	}

	w.logger.Info(
		"notification email delivery queued",
		"delivery_id", item.ID,
		"notification_id", item.NotificationID,
		"to_count", len(msg.To),
	)

	return nil
}

func (w *NotificationEmailDeliveryWorker) failOrRetry(
	ctx context.Context,
	item db.NotificationDelivery,
	cause error,
) error {
	nextAttempts := item.Attempts + 1

	if nextAttempts >= item.MaxAttempts {
		if err := w.notificationDelivery.MarkFailed(
			ctx,
			db.MarkNotificationDeliveryFailedParams{
				ID: item.ID,
				LastError: sql.NullString{
					String: cause.Error(),
					Valid:  true,
				},
			},
		); err != nil {
			return fmt.Errorf("mark notification delivery failed: %w", err)
		}

		w.logger.Error(
			"notification email delivery failed permanently",
			"error", cause,
			"delivery_id", item.ID,
			"notification_id", item.NotificationID,
			"attempts", nextAttempts,
			"max_attempts", item.MaxAttempts,
		)

		return cause
	}

	delay := retryDelay(nextAttempts)

	if err := w.notificationDelivery.MarkRetry(
		ctx,
		db.MarkNotificationDeliveryRetryParams{
			ID: item.ID,
			LastError: sql.NullString{
				String: cause.Error(),
				Valid:  true,
			},
			Column3: delay.String(),
		},
	); err != nil {
		return fmt.Errorf("mark notification delivery retry: %w", err)
	}

	w.logger.Error(
		"notification email delivery scheduled for retry",
		"error", cause,
		"delivery_id", item.ID,
		"notification_id", item.NotificationID,
		"attempts", nextAttempts,
		"retry_after", delay.String(),
	)

	return cause
}

// stuckDeliveryResetInterval is how often a worker releases deliveries another
// worker left PROCESSING when it died mid-send.
const stuckDeliveryResetInterval = time.Minute

// resetStuckDeliveries releases the channel's deliveries left PROCESSING by a
// worker that died mid-send, at most once per stuckDeliveryResetInterval.
func resetStuckDeliveries(
	ctx context.Context,
	repo notificationDeliveryRepo.NotificationDeliveryRepository,
	log *logger.Logger,
	channel string,
	last *time.Time,
) {
	now := time.Now()
	if !last.IsZero() && now.Sub(*last) < stuckDeliveryResetInterval {
		return
	}
	*last = now
	released, err := repo.ResetStuck(ctx, channel)
	if err != nil {
		log.Error("failed to release stuck notification deliveries", "channel", channel, "error", err)
		return
	}
	if released > 0 {
		log.Warn("released notification deliveries stuck in processing", "channel", channel, "count", released)
	}
}

// releaseDeliveries hands back claimed deliveries a stopping worker did not
// try, without using an attempt.
func releaseDeliveries(
	repo notificationDeliveryRepo.NotificationDeliveryRepository,
	log *logger.Logger,
	items []db.NotificationDelivery,
) {
	if len(items) == 0 {
		return
	}
	ids := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	if err := repo.Release(context.Background(), ids); err != nil {
		log.Error("failed to hand back claimed notification deliveries", "count", len(ids), "error", err)
	}
}

func retryDelay(attempts int32) time.Duration {
	switch {
	case attempts <= 1:
		return 30 * time.Second
	case attempts == 2:
		return 2 * time.Minute
	default:
		return 5 * time.Minute
	}
}

type emailRecipient struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type emailPayload struct {
	ApplicationID string             `json:"application_id"`
	RequestID     string             `json:"request_id"`
	CorrelationID string             `json:"correlation_id"`
	Subject       string             `json:"subject"`
	TextBody      string             `json:"text_body"`
	HTMLBody      string             `json:"html_body"`
	Headers       map[string]string  `json:"headers"`
	Attachments   []model.Attachment `json:"attachments"`
}

func notificationDeliveryToEmailMessage(
	item db.NotificationDelivery,
) (model.Message, error) {
	var recipient emailRecipient
	if err := unmarshalNullRawMessage(item.Recipient, &recipient); err != nil {
		return model.Message{}, fmt.Errorf("decode recipient: %w", err)
	}

	if strings.TrimSpace(recipient.Email) == "" {
		return model.Message{}, errors.New("email recipient is required")
	}

	var payload emailPayload
	if err := unmarshalNullRawMessage(item.Payload, &payload); err != nil {
		return model.Message{}, fmt.Errorf("decode payload: %w", err)
	}

	var templateData map[string]any
	if err := unmarshalNullRawMessage(item.TemplateData, &templateData); err != nil {
		return model.Message{}, fmt.Errorf("decode template data: %w", err)
	}

	templateName := ""
	if item.TemplateName.Valid {
		templateName = strings.TrimSpace(item.TemplateName.String)
	}

	subject := strings.TrimSpace(payload.Subject)
	if subject == "" {
		subject = "Notification"
	}

	textBody := strings.TrimSpace(payload.TextBody)
	if textBody == "" {
		textBody = "You have a new notification."
	}

	msg := model.Message{
		To: []model.Address{
			{
				Name:  strings.TrimSpace(recipient.Name),
				Email: strings.TrimSpace(recipient.Email),
			},
		},
		Subject:      subject,
		TextBody:     textBody,
		HTMLBody:     payload.HTMLBody,
		TemplateName: templateName,
		TemplateData: templateData,
		Headers:      payload.Headers,
		Attachments:  payload.Attachments,
		Metadata: map[string]string{
			"source":         "notification-delivery-worker",
			"application_id": payload.ApplicationID, "request_id": payload.RequestID, "correlation_id": payload.CorrelationID,
			"notification_id":  item.NotificationID.String(),
			"delivery_id":      item.ID.String(),
			"delivery_channel": item.Channel,
		},
	}

	return msg, nil
}

func unmarshalNullRawMessage(value pqtype.NullRawMessage, target any) error {
	if !value.Valid || len(value.RawMessage) == 0 {
		return nil
	}

	return json.Unmarshal(value.RawMessage, target)
}

func (w *NotificationEmailDeliveryWorker) SetHeartbeat(callback func(context.Context)) {
	w.heartbeat = callback
}

func (w *NotificationEmailDeliveryWorker) SetStatus(status *core.WorkerStatus) { w.status = status }
