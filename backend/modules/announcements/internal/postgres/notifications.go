package postgres

import (
	"context"

	"github.com/google/uuid"
)

// DueAnnouncementNotification is a published announcement whose email, SMS
// and admin notice are waiting to be queued.
type DueAnnouncementNotification struct {
	ID                       uuid.UUID
	EmailAttachmentsExcluded bool
}

// claimDueAnnouncementNotifications leases up to $1 announcements whose
// notifications are due, by moving notifications_due_at $2 seconds ahead.
// Concurrent callers skip each other's rows. An announcement published more
// than a day ago, expired, unpublished or deleted is no longer sent.
const claimDueAnnouncementNotifications = `
UPDATE announcements
SET notifications_due_at = now() + make_interval(secs => $2)
WHERE id IN (
    SELECT id
    FROM announcements
    WHERE notifications_due_at IS NOT NULL
      AND notifications_due_at <= now()
      AND deleted_at IS NULL
      AND status = 'PUBLISHED'
      AND (expires_at IS NULL OR expires_at > now())
      AND published_at > now() - interval '1 day'
    ORDER BY notifications_due_at
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)
  AND notifications_due_at <= now()
RETURNING id, email_attachments_excluded
`

func (q *Queries) ClaimDueAnnouncementNotifications(ctx context.Context, limit int32, leaseSeconds float64) ([]DueAnnouncementNotification, error) {
	rows, err := q.db.QueryContext(ctx, claimDueAnnouncementNotifications, limit, leaseSeconds)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []DueAnnouncementNotification{}
	for rows.Next() {
		var item DueAnnouncementNotification
		if err := rows.Scan(&item.ID, &item.EmailAttachmentsExcluded); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// completeAnnouncementNotifications records which channels were queued and
// clears the due time.
const completeAnnouncementNotifications = `
UPDATE announcements
SET
    email_notification_sent_at = CASE WHEN $2 THEN COALESCE(email_notification_sent_at, now()) ELSE email_notification_sent_at END,
    sms_notification_queued_at = CASE WHEN $3 THEN COALESCE(sms_notification_queued_at, now()) ELSE sms_notification_queued_at END,
    notifications_due_at = NULL
WHERE id = $1
RETURNING id, title, message, summary, level, tag, link_url, priority, is_pinned, status, publish_at, expires_at, audience_type, created_by, updated_by, published_by, archived_by, created_at, updated_at, published_at, archived_at, deleted_at, deleted_by, version, notify_by_email, email_notification_sent_at, link_label, notify_by_sms, sms_message, sms_notification_queued_at
`

func (q *Queries) CompleteAnnouncementNotifications(ctx context.Context, id uuid.UUID, emailQueued, smsQueued bool) (Announcement, error) {
	row := q.db.QueryRowContext(ctx, completeAnnouncementNotifications, id, emailQueued, smsQueued)
	var i Announcement
	err := row.Scan(
		&i.ID, &i.Title, &i.Message, &i.Summary, &i.Level, &i.Tag, &i.LinkUrl, &i.Priority, &i.IsPinned, &i.Status,
		&i.PublishAt, &i.ExpiresAt, &i.AudienceType, &i.CreatedBy, &i.UpdatedBy, &i.PublishedBy, &i.ArchivedBy,
		&i.CreatedAt, &i.UpdatedAt, &i.PublishedAt, &i.ArchivedAt, &i.DeletedAt, &i.DeletedBy, &i.Version,
		&i.NotifyByEmail, &i.EmailNotificationSentAt, &i.LinkLabel, &i.NotifyBySms, &i.SmsMessage, &i.SmsNotificationQueuedAt,
	)
	return i, err
}

const setAnnouncementEmailAttachmentsExcluded = `
UPDATE announcements SET email_attachments_excluded = $2 WHERE id = $1
`

func (q *Queries) SetAnnouncementEmailAttachmentsExcluded(ctx context.Context, id uuid.UUID, excluded bool) error {
	_, err := q.db.ExecContext(ctx, setAnnouncementEmailAttachmentsExcluded, id, excluded)
	return err
}
