package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/config"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	emailutil "github.com/moh-sso-dashboard/internal/email"
	"github.com/moh-sso-dashboard/internal/model"
	notificationDeliveryRepository "github.com/moh-sso-dashboard/internal/repository/notification_delivery"
	notificationsRepo "github.com/moh-sso-dashboard/internal/repository/notifications"
)

type fakeNotificationDeliveryRepo struct {
	delivery    db.NotificationDelivery
	created     []db.NotificationDelivery
	markRetry   bool
	markCancel  bool
	retryParams db.MarkNotificationDeliveryRetryParams
	cancelledID uuid.UUID
	sent        []notificationDeliveryRepository.MarkSentWithProviderParams
	batches     [][]notificationDeliveryRepository.NewDelivery
	batchErr    error
}

func (f *fakeNotificationDeliveryRepo) CreateBatch(_ context.Context, notificationID uuid.UUID, rows []notificationDeliveryRepository.NewDelivery) error {
	if f.batchErr != nil {
		return f.batchErr
	}
	f.batches = append(f.batches, rows)
	for _, row := range rows {
		f.created = append(f.created, db.NotificationDelivery{
			ID: uuid.New(), NotificationID: notificationID, Channel: row.Channel, Status: row.Status,
			Recipient: row.Recipient, Payload: row.Payload, MaxAttempts: row.MaxAttempts, ScheduledAt: row.ScheduledAt,
			Provider:       sql.NullString{String: row.Provider, Valid: row.Provider != ""},
			ProviderStatus: sql.NullString{String: row.ProviderStatus, Valid: row.ProviderStatus != ""},
		})
	}
	return nil
}

func (f *fakeNotificationDeliveryRepo) Create(_ context.Context, arg db.CreateNotificationDeliveryParams) (db.NotificationDelivery, error) {
	delivery := db.NotificationDelivery{
		ID:             uuid.New(),
		NotificationID: arg.NotificationID,
		Channel:        arg.Channel,
		Status:         "",
		Recipient:      arg.Recipient,
		Payload:        arg.Payload,
		Attempts:       0,
		MaxAttempts:    5,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}
	if delivery.Status == "" {
		delivery.Status = string(model.NotificationDeliveryPending)
	}
	if status, ok := arg.DeliveryStatus.(sql.NullString); ok && status.Valid {
		delivery.Status = status.String
	}
	if maxAttempts, ok := arg.DeliveryMaxAttempts.(sql.NullInt32); ok && maxAttempts.Valid && maxAttempts.Int32 > 0 {
		delivery.MaxAttempts = maxAttempts.Int32
	}
	delivery.ScheduledAt = arg.ScheduledAt
	f.created = append(f.created, delivery)
	return delivery, nil
}

func (f *fakeNotificationDeliveryRepo) RecallAnnouncement(context.Context, uuid.UUID) (int64, error) {
	return 0, nil
}

func (f *fakeNotificationDeliveryRepo) ListByNotificationID(context.Context, uuid.UUID) ([]db.NotificationDelivery, error) {
	return nil, nil
}
func (f *fakeNotificationDeliveryRepo) GetByID(context.Context, uuid.UUID) (db.NotificationDelivery, error) {
	return f.delivery, nil
}
func (f *fakeNotificationDeliveryRepo) ClaimPending(context.Context, string, int32) ([]db.NotificationDelivery, error) {
	return nil, nil
}
func (f *fakeNotificationDeliveryRepo) MarkSent(context.Context, uuid.UUID) error { return nil }
func (f *fakeNotificationDeliveryRepo) MarkSentWithProvider(_ context.Context, arg notificationDeliveryRepository.MarkSentWithProviderParams) error {
	f.sent = append(f.sent, arg)
	return nil
}
func (f *fakeNotificationDeliveryRepo) MarkRetry(_ context.Context, arg db.MarkNotificationDeliveryRetryParams) error {
	f.markRetry = true
	f.retryParams = arg
	return nil
}
func (f *fakeNotificationDeliveryRepo) MarkFailed(context.Context, db.MarkNotificationDeliveryFailedParams) error {
	return nil
}
func (f *fakeNotificationDeliveryRepo) Cancel(_ context.Context, id uuid.UUID) error {
	f.markCancel = true
	f.cancelledID = id
	return nil
}
func (f *fakeNotificationDeliveryRepo) CountPendingByChannel(context.Context, string) (int64, error) {
	return 0, nil
}
func (f *fakeNotificationDeliveryRepo) List(context.Context, db.ListNotificationDeliveriesParams) ([]db.NotificationDelivery, error) {
	return nil, nil
}
func (f *fakeNotificationDeliveryRepo) Count(context.Context, db.CountNotificationDeliveriesParams) (int64, error) {
	return 0, nil
}
func (f *fakeNotificationDeliveryRepo) EmailOutboxForDeliveries(context.Context, []uuid.UUID) ([]db.ListEmailOutboxForDeliveriesRow, error) {
	return nil, nil
}

func (f *fakeNotificationDeliveryRepo) ListMetrics(context.Context) ([]db.ListNotificationDeliveryMetricsRow, error) {
	return nil, nil
}

type fakeNotificationsRepo struct {
	saved []model.Notification

	// pruneBatches is what each DeleteNotificationsCreatedBefore call returns.
	pruneBatches []int64
	pruneCalls   []time.Time

	visible    map[uuid.UUID]bool
	lastViewer model.NotificationViewer
	lastLimit  int32
	lastOffset int32
	lastUnread bool
}

func (f *fakeNotificationsRepo) Notify(_ context.Context, notification model.Notification) (*model.Notification, error) {
	if notification.ID == uuid.Nil {
		notification.ID = uuid.New()
	}
	notification.CreatedAt = time.Now()
	f.saved = append(f.saved, notification)
	return &notification, nil
}
func (f *fakeNotificationsRepo) GetNotificationByID(context.Context, uuid.UUID) (*model.Notification, error) {
	return nil, nil
}
func (f *fakeNotificationsRepo) DeleteNotification(context.Context, uuid.UUID) error { return nil }
func (f *fakeNotificationsRepo) DeleteOldNotifications(context.Context) error        { return nil }
func (f *fakeNotificationsRepo) DeleteNotificationsCreatedBefore(_ context.Context, before time.Time, _ int32) (int64, error) {
	f.pruneCalls = append(f.pruneCalls, before)
	if len(f.pruneBatches) == 0 {
		return 0, nil
	}
	deleted := f.pruneBatches[0]
	f.pruneBatches = f.pruneBatches[1:]
	return deleted, nil
}
func (f *fakeNotificationsRepo) NotificationReads(context.Context, uuid.UUID) (int, *time.Time, error) {
	return 0, nil, nil
}
func (f *fakeNotificationsRepo) ListInbox(_ context.Context, viewer model.NotificationViewer, unreadOnly bool, limit, offset int32) ([]model.Notification, error) {
	f.lastViewer, f.lastLimit, f.lastOffset, f.lastUnread = viewer, limit, offset, unreadOnly
	return nil, nil
}
func (f *fakeNotificationsRepo) CountInbox(_ context.Context, viewer model.NotificationViewer, unreadOnly bool) (int64, error) {
	f.lastViewer, f.lastUnread = viewer, unreadOnly
	return 0, nil
}
func (f *fakeNotificationsRepo) GetInboxNotification(_ context.Context, viewer model.NotificationViewer, id uuid.UUID) (*model.Notification, error) {
	f.lastViewer = viewer
	if f.visible[id] {
		return &model.Notification{ID: id}, nil
	}
	return nil, nil
}
func (f *fakeNotificationsRepo) MarkInboxRead(_ context.Context, viewer model.NotificationViewer, id uuid.UUID) (bool, error) {
	f.lastViewer = viewer
	return f.visible[id], nil
}
func (f *fakeNotificationsRepo) MarkAllInboxRead(_ context.Context, viewer model.NotificationViewer) (int64, error) {
	f.lastViewer = viewer
	return 0, nil
}
func (f *fakeNotificationsRepo) DismissInbox(_ context.Context, viewer model.NotificationViewer, id uuid.UUID) (bool, error) {
	f.lastViewer = viewer
	return f.visible[id], nil
}

var _ notificationDeliveryRepository.NotificationDeliveryRepository = (*fakeNotificationDeliveryRepo)(nil)
var _ notificationsRepo.NotificationsRepository = (*fakeNotificationsRepo)(nil)

func TestRetryNotificationDeliveryRejectsSent(t *testing.T) {
	deliveryID := uuid.New()
	repo := &fakeNotificationDeliveryRepo{
		delivery: db.NotificationDelivery{
			ID:     deliveryID,
			Status: string(model.NotificationDeliverySent),
		},
	}
	svc := NewNotificationsService(nil, nil, repo, nil, nil)

	err := svc.RetryNotificationDelivery(context.Background(), deliveryID)
	if err == nil {
		t.Fatal("expected retrying a sent delivery to fail")
	}
	if repo.markRetry {
		t.Fatal("sent delivery should not be marked for retry")
	}
}

func TestCancelNotificationDeliveryRejectsSent(t *testing.T) {
	deliveryID := uuid.New()
	repo := &fakeNotificationDeliveryRepo{
		delivery: db.NotificationDelivery{
			ID:     deliveryID,
			Status: string(model.NotificationDeliverySent),
		},
	}
	svc := NewNotificationsService(nil, nil, repo, nil, nil)

	err := svc.CancelNotificationDelivery(context.Background(), deliveryID)
	if err == nil {
		t.Fatal("expected cancelling a sent delivery to fail")
	}
	if repo.markCancel {
		t.Fatal("sent delivery should not be cancelled")
	}
}

func TestQueueTestSMSCreatesSMSDelivery(t *testing.T) {
	notifications := &fakeNotificationsRepo{}
	deliveries := &fakeNotificationDeliveryRepo{}
	svc := NewNotificationsService(
		&config.Config{SMS: config.SMSConfig{Enabled: true}},
		notifications,
		deliveries,
		nil,
		nil,
	)

	notificationID, err := svc.QueueTestSMS(context.Background(), "+256700000000", "hello")
	if err != nil {
		t.Fatalf("queue test sms: %v", err)
	}
	if notificationID == uuid.Nil {
		t.Fatal("expected notification id")
	}
	if len(notifications.saved) != 1 {
		t.Fatalf("expected one notification, got %d", len(notifications.saved))
	}
	if len(deliveries.created) != 2 {
		t.Fatalf("expected in-app and sms deliveries, got %d", len(deliveries.created))
	}

	var smsDelivery *db.NotificationDelivery
	for i := range deliveries.created {
		if deliveries.created[i].Channel == string(model.NotificationChannelSMS) {
			smsDelivery = &deliveries.created[i]
		}
	}
	if smsDelivery == nil {
		t.Fatal("expected sms delivery")
	}
	if smsDelivery.MaxAttempts != 3 {
		t.Fatalf("expected sms max attempts 3, got %#v", smsDelivery.MaxAttempts)
	}
}

func TestQueueTestSMSRequiresEnabledSMS(t *testing.T) {
	svc := NewNotificationsService(&config.Config{}, &fakeNotificationsRepo{}, &fakeNotificationDeliveryRepo{}, nil, nil)

	if _, err := svc.QueueTestSMS(context.Background(), "+256700000000", "hello"); err == nil {
		t.Fatal("expected disabled sms to fail")
	}
}

func TestRetryNotificationDeliveryMarksRetry(t *testing.T) {
	deliveryID := uuid.New()
	repo := &fakeNotificationDeliveryRepo{
		delivery: db.NotificationDelivery{
			ID:     deliveryID,
			Status: string(model.NotificationDeliveryFailed),
		},
	}
	svc := NewNotificationsService(nil, nil, repo, nil, nil)

	if err := svc.RetryNotificationDelivery(context.Background(), deliveryID); err != nil {
		t.Fatalf("retry delivery: %v", err)
	}
	if !repo.markRetry {
		t.Fatal("expected delivery to be marked retry")
	}
	if !repo.retryParams.LastError.Valid || repo.retryParams.LastError.String == "" {
		t.Fatal("expected retry reason")
	}
}

func TestCancelNotificationDeliveryMarksCancelled(t *testing.T) {
	deliveryID := uuid.New()
	repo := &fakeNotificationDeliveryRepo{
		delivery: db.NotificationDelivery{
			ID:     deliveryID,
			Status: string(model.NotificationDeliveryPending),
		},
	}
	svc := NewNotificationsService(nil, nil, repo, nil, nil)

	if err := svc.CancelNotificationDelivery(context.Background(), deliveryID); err != nil {
		t.Fatalf("cancel delivery: %v", err)
	}
	if !repo.markCancel || repo.cancelledID != deliveryID {
		t.Fatal("expected delivery to be cancelled")
	}
}

func TestNotifyStoresInAppDeliverySentAndLeavesOtherChannelsPending(t *testing.T) {
	notifications := &fakeNotificationsRepo{}
	deliveries := &fakeNotificationDeliveryRepo{}
	svc := NewNotificationsService(
		&config.Config{SMS: config.SMSConfig{Enabled: true}},
		notifications,
		deliveries,
		nil,
		nil,
	)

	// One in-app and one SMS delivery, queued together.
	if _, err := svc.QueueTestSMS(context.Background(), "+256700000000", "hello"); err != nil {
		t.Fatalf("queue test sms: %v", err)
	}
	if len(deliveries.batches) != 1 || len(deliveries.batches[0]) != 2 {
		t.Fatalf("expected one batch of two deliveries, got %+v", deliveries.batches)
	}
	for _, created := range deliveries.created {
		switch created.Channel {
		case string(model.NotificationChannelInApp):
			if created.Status != string(model.NotificationDeliverySent) || created.Provider.String != InAppDeliveryProvider || created.ProviderStatus.String != "STORED" {
				t.Fatalf("in-app delivery not stored as sent: %+v", created)
			}
		default:
			if created.Status != string(model.NotificationDeliveryPending) || created.Provider.Valid {
				t.Fatalf("%s delivery not left pending: %+v", created.Channel, created)
			}
		}
	}

	// The default delivery (no explicit deliveries) is in-app and stored as sent.
	deliveries.created = nil
	if _, err := svc.Notify(context.Background(), model.Notification{Type: "INFO", Title: "t", Message: "m", TargetRole: "admin"}); err != nil {
		t.Fatalf("notify: %v", err)
	}
	if len(deliveries.created) != 1 || deliveries.created[0].Status != string(model.NotificationDeliverySent) {
		t.Fatalf("expected the default in-app delivery stored as sent, got %+v", deliveries.created)
	}
}

// A failed queue is reported to the caller, not logged and skipped.
func TestNotifyReportsFailedDeliveryQueue(t *testing.T) {
	deliveries := &fakeNotificationDeliveryRepo{batchErr: errors.New("db down")}
	svc := NewNotificationsService(&config.Config{}, &fakeNotificationsRepo{}, deliveries, nil, nil)
	if _, err := svc.Notify(context.Background(), model.Notification{Type: "INFO", Title: "t", Message: "m", TargetRole: "admin"}); err == nil {
		t.Fatal("a failed delivery queue must be returned")
	}
}

// fakeBlobs is an in-memory attachment store.
type fakeBlobs struct{ puts map[string][]byte }

func (f *fakeBlobs) PutEmailAttachmentBlob(_ context.Context, arg db.PutEmailAttachmentBlobParams) error {
	if f.puts == nil {
		f.puts = map[string][]byte{}
	}
	f.puts[arg.ID] = arg.Data
	return nil
}
func (f *fakeBlobs) GetEmailAttachmentBlob(_ context.Context, id string) ([]byte, error) {
	return f.puts[id], nil
}

// Deliveries to many people that share a file store it once and carry only
// a reference to it.
func TestNotifyStoresSharedAttachmentsOnce(t *testing.T) {
	deliveries := &fakeNotificationDeliveryRepo{}
	svc := NewNotificationsService(&config.Config{}, &fakeNotificationsRepo{}, deliveries, nil, nil)
	blobs := &fakeBlobs{}
	svc.(interface {
		SetAttachmentBlobs(emailutil.AttachmentBlobs)
	}).SetAttachmentBlobs(blobs)
	file := model.Attachment{FileName: "notice.pdf", ContentType: "application/pdf", DataBase64: "JVBERi0xLjQ="}
	notification := model.Notification{Type: "ANNOUNCEMENT_PUBLISHED", Title: "t", Message: "m", TargetRole: "admin"}
	for i := 0; i < 3; i++ {
		notification.Deliveries = append(notification.Deliveries, model.NotificationDeliveryRequest{
			Channel:     model.NotificationChannelEmail,
			Recipient:   map[string]any{"email": fmt.Sprintf("p%d@example.org", i)},
			Attachments: []model.Attachment{file},
		})
	}
	if _, err := svc.Notify(context.Background(), notification); err != nil {
		t.Fatal(err)
	}
	if len(blobs.puts) != 1 {
		t.Fatalf("stored %d copies of one file", len(blobs.puts))
	}
	for _, created := range deliveries.created {
		body := string(created.Payload.RawMessage)
		if strings.Contains(body, "data_base64") || !strings.Contains(body, `"blob_id"`) {
			t.Fatalf("delivery carries the file instead of a reference: %s", body)
		}
	}
}
