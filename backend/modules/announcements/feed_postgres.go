package announcements

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/lib/pq"
	db "github.com/mohuganda/moh-sso-dashboard/backend/modules/announcements/internal/postgres"
)

// FeedCandidateQuery describes the reader of a feed. The database answers
// every audience it can decide on its own (everyone, admins, named users,
// roles and clients); group and health-context announcements come back as
// candidates for the module to check, because their membership lives with the
// host.
type FeedCandidateQuery struct {
	UserID    uuid.UUID
	IsAdmin   bool
	Roles     []string
	ClientIDs []string
	// SelectRole and SelectClient narrow the feed to one role's or one
	// client's announcements; they never widen what the reader may see.
	SelectRole   string
	SelectClient string
	Limit        int32
	Offset       int32
}

// FeedCandidateLister is implemented by the PostgreSQL repository. Other
// repositories fall back to reading every active announcement and checking
// each one.
type FeedCandidateLister interface {
	ListFeedCandidates(ctx context.Context, query FeedCandidateQuery) ([]Announcement, error)
}

// AttachmentBatchLister loads the attachments of several announcements at once.
type AttachmentBatchLister interface {
	ListAttachmentsForAnnouncements(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]AnnouncementAttachment, error)
}

var (
	_ FeedCandidateLister   = (*persistenceAdapter)(nil)
	_ AttachmentBatchLister = (*persistenceAdapter)(nil)
)

// hostCheckedAudience reports whether only the host can say who is in the
// audience, so each reader has to be checked against it.
func hostCheckedAudience(audience AnnouncementAudienceType) bool {
	switch audience {
	case AnnouncementAudienceTypeSPECIFICGROUPS,
		AnnouncementAudienceTypeSPECIFICHEALTHCONTEXTS,
		AnnouncementAudienceTypeHEALTHCONTEXTANDDESCENDANTS:
		return true
	}
	return false
}

const feedCandidatesSQL = `
SELECT a.id, a.title, a.message, a.summary, a.level, a.tag, a.link_url, a.priority, a.is_pinned,
       a.status, a.publish_at, a.expires_at, a.audience_type, a.created_by, a.updated_by,
       a.published_by, a.archived_by, a.created_at, a.updated_at, a.published_at, a.archived_at,
       a.deleted_at, a.deleted_by, a.version, a.notify_by_email, a.email_notification_sent_at,
       a.link_label, a.notify_by_sms, a.sms_message, a.sms_notification_queued_at
FROM announcements a
WHERE a.deleted_at IS NULL
  AND a.status = 'PUBLISHED'
  AND (a.publish_at IS NULL OR a.publish_at <= now())
  AND (a.expires_at IS NULL OR a.expires_at > now())
  AND (
    a.audience_type = 'ALL_USERS'
    OR (a.audience_type = 'ADMINS_ONLY' AND $2)
    OR (a.audience_type = 'SPECIFIC_USERS' AND EXISTS (
          SELECT 1 FROM announcement_users u WHERE u.announcement_id = a.id AND u.user_id = $1))
    OR (a.audience_type = 'SPECIFIC_ROLES' AND EXISTS (
          SELECT 1 FROM announcement_roles r
          WHERE r.announcement_id = a.id AND lower(trim(r.role_name)) = ANY($3::text[])))
    OR (a.audience_type = 'SPECIFIC_CLIENTS' AND EXISTS (
          SELECT 1 FROM announcement_clients c
          WHERE c.announcement_id = a.id AND lower(c.client_id::text) = ANY($4::text[])))
    OR a.audience_type IN ('SPECIFIC_GROUPS', 'SPECIFIC_HEALTH_CONTEXTS', 'HEALTH_CONTEXT_AND_DESCENDANTS')
  )
  AND (
    ($5 = '' AND $6 = '')
    OR a.audience_type = 'ALL_USERS'
    OR (a.audience_type = 'ADMINS_ONLY' AND $5 = 'admin')
    OR (a.audience_type = 'SPECIFIC_ROLES' AND $5 <> '' AND EXISTS (
          SELECT 1 FROM announcement_roles r
          WHERE r.announcement_id = a.id AND lower(trim(r.role_name)) = $5))
    OR (a.audience_type = 'SPECIFIC_CLIENTS' AND $6 <> '' AND EXISTS (
          SELECT 1 FROM announcement_clients c
          WHERE c.announcement_id = a.id AND lower(c.client_id::text) = $6))
  )
ORDER BY a.is_pinned DESC, a.priority DESC, a.publish_at DESC NULLS LAST, a.created_at DESC, a.id
LIMIT $7 OFFSET $8`

func lowerAll(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.ToLower(strings.TrimSpace(value)); value != "" {
			out = append(out, value)
		}
	}
	return out
}

func (a *persistenceAdapter) ListFeedCandidates(ctx context.Context, query FeedCandidateQuery) ([]Announcement, error) {
	rawDB, err := a.queries.rawDB()
	if err != nil {
		return nil, err
	}
	rows, err := rawDB.QueryContext(ctx, feedCandidatesSQL,
		query.UserID, query.IsAdmin, pq.Array(lowerAll(query.Roles)), pq.Array(lowerAll(query.ClientIDs)),
		strings.ToLower(strings.TrimSpace(query.SelectRole)), strings.ToLower(strings.TrimSpace(query.SelectClient)),
		query.Limit, query.Offset)
	if err != nil {
		return nil, fmt.Errorf("list feed announcements: %w", err)
	}
	defer rows.Close()
	items := []Announcement{}
	for rows.Next() {
		var i db.Announcement
		if err := rows.Scan(&i.ID, &i.Title, &i.Message, &i.Summary, &i.Level, &i.Tag, &i.LinkUrl,
			&i.Priority, &i.IsPinned, &i.Status, &i.PublishAt, &i.ExpiresAt, &i.AudienceType,
			&i.CreatedBy, &i.UpdatedBy, &i.PublishedBy, &i.ArchivedBy, &i.CreatedAt, &i.UpdatedAt,
			&i.PublishedAt, &i.ArchivedAt, &i.DeletedAt, &i.DeletedBy, &i.Version, &i.NotifyByEmail,
			&i.EmailNotificationSentAt, &i.LinkLabel, &i.NotifyBySms, &i.SmsMessage,
			&i.SmsNotificationQueuedAt); err != nil {
			return nil, err
		}
		items = append(items, fromSQLAnnouncement(i))
	}
	return items, rows.Err()
}

const attachmentsForAnnouncementsSQL = `
SELECT id, announcement_id, file_name, original_file_name, content_type, file_size, storage_provider,
       storage_key, checksum, uploaded_by, include_in_email, inline, content_id, sort_order,
       created_at, deleted_at, deleted_by
FROM announcement_attachments
WHERE announcement_id = ANY($1::uuid[])
  AND deleted_at IS NULL
ORDER BY announcement_id, sort_order ASC, created_at ASC`

func (a *persistenceAdapter) ListAttachmentsForAnnouncements(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]AnnouncementAttachment, error) {
	out := make(map[uuid.UUID][]AnnouncementAttachment, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rawDB, err := a.queries.rawDB()
	if err != nil {
		return nil, err
	}
	values := make([]string, len(ids))
	for i, id := range ids {
		values[i] = id.String()
	}
	rows, err := rawDB.QueryContext(ctx, attachmentsForAnnouncementsSQL, pq.Array(values))
	if err != nil {
		return nil, fmt.Errorf("list feed attachments: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var i db.AnnouncementAttachment
		if err := rows.Scan(&i.ID, &i.AnnouncementID, &i.FileName, &i.OriginalFileName, &i.ContentType,
			&i.FileSize, &i.StorageProvider, &i.StorageKey, &i.Checksum, &i.UploadedBy,
			&i.IncludeInEmail, &i.Inline, &i.ContentID, &i.SortOrder, &i.CreatedAt, &i.DeletedAt,
			&i.DeletedBy); err != nil {
			return nil, err
		}
		item := fromSQLAnnouncementAttachment(i)
		out[item.AnnouncementID] = append(out[item.AnnouncementID], item)
	}
	return out, rows.Err()
}
