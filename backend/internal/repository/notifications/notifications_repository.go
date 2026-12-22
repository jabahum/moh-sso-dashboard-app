package notifications

import (
	"context"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/model"
)

type NotificationsRepository interface {
	Notify(ctx context.Context, notification model.Notification) (*model.Notification, error)
	GetNotificationByID(ctx context.Context, id uuid.UUID) (*model.Notification, error)
	DeleteNotification(ctx context.Context, id uuid.UUID) error
	DeleteOldNotifications(ctx context.Context) error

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
