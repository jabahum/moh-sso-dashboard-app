package notifications

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
	"github.com/moh-sso-dashboard/internal/model"
	notificationDelivery "github.com/moh-sso-dashboard/internal/repository/notification_delivery"
	"github.com/sqlc-dev/pqtype"
)

type notificationsRepository struct {
	db     db.Store
	logger *logger.Logger
}

func NewNotificationsRepository(
	db db.Store,
	log logger.Logger,
) NotificationsRepository {
	return &notificationsRepository{
		db:     db,
		logger: &log,
	}
}

func (r *notificationsRepository) Notify(
	ctx context.Context,
	notification model.Notification,
	deliveries []notificationDelivery.NewDelivery,
) (*model.Notification, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("notifications repository or database is nil")
	}

	params := db.CreateNotificationParams{
		Type:    notification.Type,
		Title:   notification.Title,
		Message: notification.Message,
		Severity: sql.NullString{
			String: notification.Severity,
			Valid:  notification.Severity != "",
		},
		TargetRole: notification.TargetRole,
		Metadata: pqtype.NullRawMessage{
			RawMessage: notification.Metadata,
			Valid:      notification.Metadata != nil,
		},
		Audience: notification.Audience,
	}

	if len(deliveries) == 0 {
		n, err := r.db.CreateNotification(ctx, params)
		if err != nil {
			return nil, fmt.Errorf("create notification: %w", err)
		}
		return mapDBNotification(n), nil
	}

	// The notification and its deliveries are stored together: a failure
	// leaves neither, so a caller that tries again does not add a second copy
	// of the notice to everyone's bell.
	sqlStore, ok := r.db.(*db.SQLStore)
	if !ok || sqlStore == nil {
		return nil, errors.New("notifications repository has no database for deliveries")
	}
	tx, err := sqlStore.DB().BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin notification: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	n, err := db.New(tx).CreateNotification(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("create notification: %w", err)
	}
	if err := notificationDelivery.InsertDeliveries(ctx, tx, n.ID, deliveries); err != nil {
		return nil, fmt.Errorf("queue notification deliveries: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit notification: %w", err)
	}

	return mapDBNotification(n), nil
}

func (r *notificationsRepository) GetNotificationByID(
	ctx context.Context,
	id uuid.UUID,
) (*model.Notification, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("notifications repository or database is nil")
	}

	n, err := r.db.GetNotificationByID(ctx, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get notification by id: %w", err)
	}

	return mapDBNotification(n), nil
}

func (r *notificationsRepository) DeleteNotification(
	ctx context.Context,
	id uuid.UUID,
) error {
	if r == nil || r.db == nil {
		return errors.New("notifications repository or database is nil")
	}
	return r.db.DeleteNotificationByID(ctx, id)
}

func (r *notificationsRepository) DeleteOldNotifications(
	ctx context.Context,
) error {
	if r == nil || r.db == nil {
		return errors.New("notifications repository or database is nil")
	}
	return r.db.DeleteOldNotifications(ctx)
}

func (r *notificationsRepository) DeleteNotificationsCreatedBefore(ctx context.Context, before time.Time, batch int32) (int64, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("notifications repository or database is nil")
	}
	return r.db.DeleteNotificationsCreatedBefore(ctx, db.DeleteNotificationsCreatedBeforeParams{CreatedBefore: before, BatchSize: batch})
}

func (r *notificationsRepository) NotificationReads(ctx context.Context, id uuid.UUID) (int, *time.Time, error) {
	if r == nil || r.db == nil {
		return 0, nil, errors.New("notifications repository or database is nil")
	}
	row, err := r.db.GetNotificationReads(ctx, id)
	if err != nil || row.ReadCount == 0 {
		return 0, nil, err
	}
	first := row.FirstReadAt
	return int(row.ReadCount), &first, nil
}

func (r *notificationsRepository) ListInbox(
	ctx context.Context,
	viewer model.NotificationViewer,
	unreadOnly bool,
	limit, offset int32,
) ([]model.Notification, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("notifications repository or database is nil")
	}
	rows, err := r.db.ListInboxNotifications(ctx, db.ListInboxNotificationsParams{
		UserID:     viewer.UserID,
		Audiences:  viewer.Audiences,
		UnreadOnly: unreadOnly,
		RowLimit:   limit,
		RowOffset:  offset,
	})
	if err != nil {
		return nil, fmt.Errorf("list inbox notifications: %w", err)
	}
	out := make([]model.Notification, 0, len(rows))
	for _, row := range rows {
		out = append(out, inboxNotification(db.GetInboxNotificationRow(row)))
	}
	return out, nil
}

func (r *notificationsRepository) CountInbox(
	ctx context.Context,
	viewer model.NotificationViewer,
	unreadOnly bool,
) (int64, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("notifications repository or database is nil")
	}
	count, err := r.db.CountInboxNotifications(ctx, db.CountInboxNotificationsParams{
		UserID:     viewer.UserID,
		Audiences:  viewer.Audiences,
		UnreadOnly: unreadOnly,
	})
	if err != nil {
		return 0, fmt.Errorf("count inbox notifications: %w", err)
	}
	return count, nil
}

func (r *notificationsRepository) GetInboxNotification(
	ctx context.Context,
	viewer model.NotificationViewer,
	id uuid.UUID,
) (*model.Notification, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("notifications repository or database is nil")
	}
	row, err := r.db.GetInboxNotification(ctx, db.GetInboxNotificationParams{
		UserID:    viewer.UserID,
		Audiences: viewer.Audiences,
		ID:        id,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get inbox notification: %w", err)
	}
	n := inboxNotification(row)
	return &n, nil
}

func (r *notificationsRepository) MarkInboxRead(
	ctx context.Context,
	viewer model.NotificationViewer,
	id uuid.UUID,
) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("notifications repository or database is nil")
	}
	rows, err := r.db.MarkInboxNotificationRead(ctx, db.MarkInboxNotificationReadParams{
		UserID:    viewer.UserID,
		Audiences: viewer.Audiences,
		ID:        id,
	})
	if err != nil {
		return false, fmt.Errorf("mark inbox notification read: %w", err)
	}
	return rows > 0, nil
}

func (r *notificationsRepository) MarkAllInboxRead(
	ctx context.Context,
	viewer model.NotificationViewer,
) (int64, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("notifications repository or database is nil")
	}
	rows, err := r.db.MarkAllInboxNotificationsRead(ctx, db.MarkAllInboxNotificationsReadParams{
		UserID:    viewer.UserID,
		Audiences: viewer.Audiences,
	})
	if err != nil {
		return 0, fmt.Errorf("mark all inbox notifications read: %w", err)
	}
	return rows, nil
}

func (r *notificationsRepository) DismissInbox(
	ctx context.Context,
	viewer model.NotificationViewer,
	id uuid.UUID,
) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("notifications repository or database is nil")
	}
	rows, err := r.db.DismissInboxNotification(ctx, db.DismissInboxNotificationParams{
		UserID:    viewer.UserID,
		Audiences: viewer.Audiences,
		ID:        id,
	})
	if err != nil {
		return false, fmt.Errorf("dismiss inbox notification: %w", err)
	}
	return rows > 0, nil
}

func inboxNotification(row db.GetInboxNotificationRow) model.Notification {
	var metadata json.RawMessage
	if row.Metadata.Valid {
		metadata = row.Metadata.RawMessage
	}
	return model.Notification{
		ID:         row.ID,
		Type:       row.Type,
		Title:      row.Title,
		Message:    row.Message,
		Severity:   row.Severity.String,
		TargetRole: row.TargetRole,
		Audience:   row.Audience,
		Metadata:   metadata,
		Read:       row.IsRead,
		CreatedAt:  row.CreatedAt.Time,
	}
}

func mapDBNotification(n db.Notification) *model.Notification {
	var metadata json.RawMessage
	if n.Metadata.Valid {
		metadata = n.Metadata.RawMessage
	}

	return &model.Notification{
		ID:         n.ID,
		Type:       n.Type,
		Title:      n.Title,
		Message:    n.Message,
		Severity:   n.Severity.String,
		TargetRole: n.TargetRole,
		Audience:   n.Audience,
		Metadata:   metadata,
		Read:       n.Read.Bool,
		CreatedAt:  n.CreatedAt.Time,
	}
}
