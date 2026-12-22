package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// notificationPruneBatch bounds each delete so a large backlog never holds
// long locks on the notifications table.
const notificationPruneBatch = 500

// PruneNotifications deletes notifications created before cutoff, with their
// deliveries and read state, in batches. It returns how many it deleted.
func (s *notificationsService) PruneNotifications(ctx context.Context, cutoff time.Time) (int64, error) {
	if s == nil || s.notificationsRepo == nil {
		return 0, errors.New("notifications service or repository is nil")
	}

	var total int64
	for {
		deleted, err := s.notificationsRepo.DeleteNotificationsCreatedBefore(ctx, cutoff, notificationPruneBatch)
		total += deleted
		if err != nil {
			return total, err
		}
		if deleted < notificationPruneBatch {
			return total, nil
		}
		if err := ctx.Err(); err != nil {
			return total, err
		}
	}
}

// RunNotificationRetention deletes notifications older than keep, at start
// and then every interval, until ctx ends. onError hears about failed runs.
func (s *notificationsService) RunNotificationRetention(
	ctx context.Context,
	keep time.Duration,
	interval time.Duration,
	onResult func(deleted int64, err error),
) {
	if keep <= 0 || interval <= 0 {
		return
	}
	run := func() {
		deleted, err := s.PruneNotifications(ctx, time.Now().Add(-keep))
		if onResult != nil && (deleted > 0 || err != nil) {
			onResult(deleted, err)
		}
	}
	run()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

// NotificationReads reports how many people read a notification and when it
// was first read (nil when nobody has).
func (s *notificationsService) NotificationReads(ctx context.Context, id uuid.UUID) (int, *time.Time, error) {
	if s == nil || s.notificationsRepo == nil {
		return 0, nil, errors.New("notifications service or repository is nil")
	}
	return s.notificationsRepo.NotificationReads(ctx, id)
}
