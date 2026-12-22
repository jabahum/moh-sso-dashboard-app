package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/model"
)

const (
	inboxDefaultLimit = 20
	inboxMaxLimit     = 100
)

var (
	// ErrInvalidNotificationAudience is returned when a notification names an
	// audience that is not user:, role: or permission:.
	ErrInvalidNotificationAudience = errors.New("invalid notification audience")
	// ErrNotificationNotFound is returned when a notification is not in the
	// viewer's feed, including when it exists but is for someone else.
	ErrNotificationNotFound = errors.New("notification not found")
)

// notificationAudience decides who a new notification is for. An explicit
// audience wins; otherwise a UserID addresses one person, and anything else
// goes to its target role (admins when none is set).
func notificationAudience(n model.Notification) (string, error) {
	if strings.TrimSpace(n.Audience) != "" {
		audience, err := model.NormalizeAudience(n.Audience)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrInvalidNotificationAudience, err)
		}
		return audience, nil
	}
	if userID := strings.TrimSpace(n.UserID); userID != "" {
		return model.UserAudience(userID), nil
	}
	role := strings.TrimSpace(n.TargetRole)
	if role == "" {
		role = defaultNotificationTargetRole
	}
	return model.RoleAudience(role), nil
}

func validInboxViewer(viewer model.NotificationViewer) error {
	if strings.TrimSpace(viewer.UserID) == "" || len(viewer.Audiences) == 0 {
		return errors.New("notification viewer has no user")
	}
	return nil
}

func (s *notificationsService) ListInbox(
	ctx context.Context,
	viewer model.NotificationViewer,
	unreadOnly bool,
	limit, offset int32,
) ([]model.Notification, error) {
	if s == nil || s.notificationsRepo == nil {
		return nil, errors.New("notifications service or repository is nil")
	}
	if err := validInboxViewer(viewer); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = inboxDefaultLimit
	}
	if limit > inboxMaxLimit {
		limit = inboxMaxLimit
	}
	if offset < 0 {
		offset = 0
	}
	return s.notificationsRepo.ListInbox(ctx, viewer, unreadOnly, limit, offset)
}

func (s *notificationsService) CountInbox(
	ctx context.Context,
	viewer model.NotificationViewer,
	unreadOnly bool,
) (int64, error) {
	if s == nil || s.notificationsRepo == nil {
		return 0, errors.New("notifications service or repository is nil")
	}
	if err := validInboxViewer(viewer); err != nil {
		return 0, err
	}
	return s.notificationsRepo.CountInbox(ctx, viewer, unreadOnly)
}

func (s *notificationsService) GetInboxNotification(
	ctx context.Context,
	viewer model.NotificationViewer,
	notificationID string,
) (*model.Notification, error) {
	if s == nil || s.notificationsRepo == nil {
		return nil, errors.New("notifications service or repository is nil")
	}
	if err := validInboxViewer(viewer); err != nil {
		return nil, err
	}
	id, err := uuid.Parse(notificationID)
	if err != nil {
		return nil, ErrNotificationNotFound
	}
	n, err := s.notificationsRepo.GetInboxNotification(ctx, viewer, id)
	if err != nil {
		return nil, err
	}
	if n == nil {
		return nil, ErrNotificationNotFound
	}
	return n, nil
}

func (s *notificationsService) MarkInboxRead(
	ctx context.Context,
	viewer model.NotificationViewer,
	notificationID string,
) error {
	return s.changeInboxItem(ctx, viewer, notificationID, false)
}

func (s *notificationsService) DismissInboxNotification(
	ctx context.Context,
	viewer model.NotificationViewer,
	notificationID string,
) error {
	return s.changeInboxItem(ctx, viewer, notificationID, true)
}

func (s *notificationsService) changeInboxItem(
	ctx context.Context,
	viewer model.NotificationViewer,
	notificationID string,
	dismiss bool,
) error {
	if s == nil || s.notificationsRepo == nil {
		return errors.New("notifications service or repository is nil")
	}
	if err := validInboxViewer(viewer); err != nil {
		return err
	}
	id, err := uuid.Parse(notificationID)
	if err != nil {
		return ErrNotificationNotFound
	}
	var found bool
	if dismiss {
		found, err = s.notificationsRepo.DismissInbox(ctx, viewer, id)
	} else {
		found, err = s.notificationsRepo.MarkInboxRead(ctx, viewer, id)
	}
	if err != nil {
		return err
	}
	if !found {
		return ErrNotificationNotFound
	}
	return nil
}

func (s *notificationsService) MarkAllInboxRead(
	ctx context.Context,
	viewer model.NotificationViewer,
) (int64, error) {
	if s == nil || s.notificationsRepo == nil {
		return 0, errors.New("notifications service or repository is nil")
	}
	if err := validInboxViewer(viewer); err != nil {
		return 0, err
	}
	return s.notificationsRepo.MarkAllInboxRead(ctx, viewer)
}
