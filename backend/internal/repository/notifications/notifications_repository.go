package notifications

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/model"
	notificationDelivery "github.com/moh-sso-dashboard/internal/repository/notification_delivery"
)

type NotificationsRepository interface {
	// Notify stores a notification together with its deliveries, in one
	// transaction: either both are stored or neither is.
	Notify(ctx context.Context, notification model.Notification, deliveries []notificationDelivery.NewDelivery) (*model.Notification, error)
	GetNotificationByID(ctx context.Context, id uuid.UUID) (*model.Notification, error)
	DeleteNotification(ctx context.Context, id uuid.UUID) error
	DeleteOldNotifications(ctx context.Context) error
	// DeleteNotificationsCreatedBefore deletes up to batch notifications older
	// than before, oldest first, and reports how many it deleted.
	DeleteNotificationsCreatedBefore(ctx context.Context, before time.Time, batch int32) (int64, error)
	// NotificationReads reports how many people read a notification and when
	// it was first read (nil when nobody has).
	NotificationReads(ctx context.Context, id uuid.UUID) (int, *time.Time, error)

	// A person's feed. Only notifications whose audience is in
	// viewer.Audiences are visible; read and dismissed state is the viewer's own.
	ListInbox(ctx context.Context, viewer model.NotificationViewer, unreadOnly bool, limit, offset int32) ([]model.Notification, error)
	CountInbox(ctx context.Context, viewer model.NotificationViewer, unreadOnly bool) (int64, error)
	// GetInboxNotification returns nil when the notification is not in the viewer's feed.
	GetInboxNotification(ctx context.Context, viewer model.NotificationViewer, id uuid.UUID) (*model.Notification, error)
	// MarkInboxRead and DismissInbox report false when the notification is not
	// visible to the viewer.
	MarkInboxRead(ctx context.Context, viewer model.NotificationViewer, id uuid.UUID) (bool, error)
	MarkAllInboxRead(ctx context.Context, viewer model.NotificationViewer) (int64, error)
	DismissInbox(ctx context.Context, viewer model.NotificationViewer, id uuid.UUID) (bool, error)
}
