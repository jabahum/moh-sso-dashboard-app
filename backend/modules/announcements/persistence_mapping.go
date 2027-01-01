package announcements

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// persistenceAdapter translates contract values around package-owned SQL queries.
type persistenceAdapter struct{ queries *announcementsRepository }

var _ Repository = (*persistenceAdapter)(nil)
var _ DeletedStatusReader = (*persistenceAdapter)(nil)

func (a *persistenceAdapter) Create(ctx context.Context, params CreateAnnouncementParams) (Announcement, error) {
	value, err := a.queries.db.CreateAnnouncement(ctx, toSQLCreateAnnouncementParams(params))
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) GetByID(ctx context.Context, id uuid.UUID) (Announcement, error) {
	value, err := a.queries.db.GetAnnouncementByID(ctx, id)
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) Update(ctx context.Context, params UpdateAnnouncementParams) (Announcement, error) {
	value, err := a.queries.db.UpdateAnnouncement(ctx, toSQLUpdateAnnouncementParams(params))
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) MarkEmailNotificationSent(ctx context.Context, id uuid.UUID) (Announcement, error) {
	value, err := a.queries.db.MarkAnnouncementEmailNotificationSent(ctx, id)
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) MarkSMSNotificationQueued(ctx context.Context, id uuid.UUID) (Announcement, error) {
	value, err := a.queries.db.MarkAnnouncementSMSNotificationQueued(ctx, id)
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) ListSMSRecipientsForUsers(ctx context.Context, userIDs []uuid.UUID) ([]AnnouncementSMSRecipient, error) {
	return a.queries.ListSMSRecipientsForUsers(ctx, userIDs)
}

func (a *persistenceAdapter) CreateAttachment(ctx context.Context, params CreateAnnouncementAttachmentParams) (AnnouncementAttachment, error) {
	value, err := a.queries.db.CreateAnnouncementAttachment(ctx, toSQLCreateAnnouncementAttachmentParams(params))
	return fromSQLAnnouncementAttachment(value), err
}

func (a *persistenceAdapter) ListAttachmentsByAnnouncementID(ctx context.Context, announcementID uuid.UUID) ([]AnnouncementAttachment, error) {
	value, err := a.queries.db.ListAnnouncementAttachmentsByAnnouncementID(ctx, announcementID)
	if value == nil {
		return nil, err
	}
	result := make([]AnnouncementAttachment, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncementAttachment(item)
	}
	return result, err
}

func (a *persistenceAdapter) ListEmailAttachments(ctx context.Context, announcementID uuid.UUID) ([]AnnouncementAttachment, error) {
	value, err := a.queries.db.ListAnnouncementEmailAttachments(ctx, announcementID)
	if value == nil {
		return nil, err
	}
	result := make([]AnnouncementAttachment, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncementAttachment(item)
	}
	return result, err
}

func (a *persistenceAdapter) CountAttachments(ctx context.Context, announcementID uuid.UUID) (int64, error) {
	return a.queries.db.CountAnnouncementAttachments(ctx, announcementID)
}

func (a *persistenceAdapter) GetAttachmentByID(ctx context.Context, params GetAnnouncementAttachmentByIDParams) (AnnouncementAttachment, error) {
	value, err := a.queries.db.GetAnnouncementAttachmentByID(ctx, toSQLGetAnnouncementAttachmentByIDParams(params))
	return fromSQLAnnouncementAttachment(value), err
}

func (a *persistenceAdapter) UpdateAttachment(ctx context.Context, params UpdateAnnouncementAttachmentParams) (AnnouncementAttachment, error) {
	value, err := a.queries.db.UpdateAnnouncementAttachment(ctx, toSQLUpdateAnnouncementAttachmentParams(params))
	return fromSQLAnnouncementAttachment(value), err
}

func (a *persistenceAdapter) SoftDeleteAttachment(ctx context.Context, params SoftDeleteAnnouncementAttachmentParams) (AnnouncementAttachment, error) {
	value, err := a.queries.db.SoftDeleteAnnouncementAttachment(ctx, toSQLSoftDeleteAnnouncementAttachmentParams(params))
	return fromSQLAnnouncementAttachment(value), err
}

func (a *persistenceAdapter) SoftDelete(ctx context.Context, id uuid.UUID, deletedBy uuid.UUID) error {
	return a.queries.SoftDelete(ctx, id, deletedBy)
}

// StatusIncludingDeleted implements DeletedStatusReader.
func (a *persistenceAdapter) StatusIncludingDeleted(ctx context.Context, id uuid.UUID) (AnnouncementStatus, error) {
	status, err := a.queries.db.GetAnnouncementStatusAnyState(ctx, id)
	return AnnouncementStatus(status), err
}

func (a *persistenceAdapter) Restore(ctx context.Context, id uuid.UUID, updatedBy uuid.UUID) (Announcement, error) {
	value, err := a.queries.Restore(ctx, id, updatedBy)
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) ListAdmin(ctx context.Context, params ListAnnouncementsAdminParams) ([]Announcement, error) {
	value, err := a.queries.db.ListAnnouncementsAdmin(ctx, toSQLListAnnouncementsAdminParams(params))
	if value == nil {
		return nil, err
	}
	result := make([]Announcement, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncement(item)
	}
	return result, err
}

func (a *persistenceAdapter) CountAdmin(ctx context.Context) (int64, error) {
	return a.queries.db.CountAnnouncementsAdmin(ctx)
}

func (a *persistenceAdapter) ListByStatus(ctx context.Context, params ListAnnouncementsByStatusParams) ([]Announcement, error) {
	value, err := a.queries.db.ListAnnouncementsByStatus(ctx, toSQLListAnnouncementsByStatusParams(params))
	if value == nil {
		return nil, err
	}
	result := make([]Announcement, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncement(item)
	}
	return result, err
}

func (a *persistenceAdapter) CountByStatus(ctx context.Context, status AnnouncementStatus) (int64, error) {
	return a.queries.CountByStatus(ctx, AnnouncementStatus(status))
}

func (a *persistenceAdapter) SearchAdmin(ctx context.Context, params SearchAnnouncementsAdminParams) ([]Announcement, error) {
	value, err := a.queries.db.SearchAnnouncementsAdmin(ctx, toSQLSearchAnnouncementsAdminParams(params))
	if value == nil {
		return nil, err
	}
	result := make([]Announcement, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncement(item)
	}
	return result, err
}

func (a *persistenceAdapter) CountSearchAdmin(ctx context.Context, search string) (int64, error) {
	return a.queries.CountSearchAdmin(ctx, search)
}

func (a *persistenceAdapter) ListActivePublished(ctx context.Context, params ListActivePublishedAnnouncementsParams) ([]Announcement, error) {
	value, err := a.queries.db.ListActivePublishedAnnouncements(ctx, toSQLListActivePublishedAnnouncementsParams(params))
	if value == nil {
		return nil, err
	}
	result := make([]Announcement, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncement(item)
	}
	return result, err
}

func (a *persistenceAdapter) CountActivePublished(ctx context.Context) (int64, error) {
	return a.queries.db.CountActivePublishedAnnouncements(ctx)
}

func (a *persistenceAdapter) ListCreatedByUser(ctx context.Context, params ListAnnouncementsCreatedByUserParams) ([]Announcement, error) {
	value, err := a.queries.db.ListAnnouncementsCreatedByUser(ctx, toSQLListAnnouncementsCreatedByUserParams(params))
	if value == nil {
		return nil, err
	}
	result := make([]Announcement, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncement(item)
	}
	return result, err
}

func (a *persistenceAdapter) CountCreatedByUser(ctx context.Context, userID uuid.UUID) (int64, error) {
	return a.queries.db.CountAnnouncementsCreatedByUser(ctx, userID)
}

func (a *persistenceAdapter) ClaimDueScheduled(ctx context.Context, limit int32) ([]Announcement, error) {
	value, err := a.queries.db.ClaimDueScheduledAnnouncements(ctx, limit)
	result := make([]Announcement, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncement(item)
	}
	return result, err
}

func (a *persistenceAdapter) ClaimDueNotifications(ctx context.Context, limit int32, lease time.Duration) ([]DueNotification, error) {
	value, err := a.queries.ClaimDueNotifications(ctx, limit, lease)
	result := make([]DueNotification, len(value))
	for i, item := range value {
		result[i] = DueNotification{ID: item.ID, EmailAttachmentsExcluded: item.EmailAttachmentsExcluded}
	}
	return result, err
}

func (a *persistenceAdapter) CompleteNotifications(ctx context.Context, id uuid.UUID, emailQueued, smsQueued bool) (Announcement, error) {
	value, err := a.queries.db.CompleteAnnouncementNotifications(ctx, id, emailQueued, smsQueued)
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) SetEmailAttachmentsExcluded(ctx context.Context, id uuid.UUID, excluded bool) error {
	return a.queries.db.SetAnnouncementEmailAttachmentsExcluded(ctx, id, excluded)
}

func (a *persistenceAdapter) PublishNow(ctx context.Context, id uuid.UUID, publishedBy uuid.UUID) (Announcement, error) {
	value, err := a.queries.PublishNow(ctx, id, publishedBy)
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) Draft(ctx context.Context, params DraftAnnouncementParams) (Announcement, error) {
	value, err := a.queries.db.DraftAnnouncement(ctx, toSQLDraftAnnouncementParams(params))
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) Schedule(ctx context.Context, params ScheduleAnnouncementParams) (Announcement, error) {
	value, err := a.queries.db.ScheduleAnnouncement(ctx, toSQLScheduleAnnouncementParams(params))
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) Archive(ctx context.Context, id uuid.UUID, archivedBy uuid.UUID) (Announcement, error) {
	value, err := a.queries.Archive(ctx, id, archivedBy)
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) UnarchiveToDraft(ctx context.Context, id uuid.UUID, updatedBy uuid.UUID) (Announcement, error) {
	value, err := a.queries.UnarchiveToDraft(ctx, id, updatedBy)
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) UpdateStatus(ctx context.Context, params UpdateAnnouncementStatusParams) (Announcement, error) {
	value, err := a.queries.db.UpdateAnnouncementStatus(ctx, toSQLUpdateAnnouncementStatusParams(params))
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) SetPinned(ctx context.Context, id uuid.UUID, isPinned bool, updatedBy uuid.UUID) (Announcement, error) {
	value, err := a.queries.SetPinned(ctx, id, isPinned, updatedBy)
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) SetPriority(ctx context.Context, id uuid.UUID, priority int32, updatedBy uuid.UUID) (Announcement, error) {
	value, err := a.queries.SetPriority(ctx, id, priority, updatedBy)
	return fromSQLAnnouncement(value), err
}

func (a *persistenceAdapter) AddClientAudience(ctx context.Context, announcementID uuid.UUID, clientID uuid.UUID) error {
	return a.queries.AddClientAudience(ctx, announcementID, clientID)
}

func (a *persistenceAdapter) ReplaceClientAudience(ctx context.Context, announcementID uuid.UUID, clientIDs []uuid.UUID) error {
	return a.queries.ReplaceClientAudience(ctx, announcementID, clientIDs)
}

func (a *persistenceAdapter) ListClientAudience(ctx context.Context, announcementID uuid.UUID) ([]uuid.UUID, error) {
	return a.queries.db.ListAnnouncementClients(ctx, announcementID)
}

func (a *persistenceAdapter) AddRoleAudience(ctx context.Context, announcementID uuid.UUID, roleName string) error {
	return a.queries.AddRoleAudience(ctx, announcementID, roleName)
}

func (a *persistenceAdapter) ReplaceRoleAudience(ctx context.Context, announcementID uuid.UUID, roleNames []string) error {
	return a.queries.ReplaceRoleAudience(ctx, announcementID, roleNames)
}

func (a *persistenceAdapter) ListRoleAudience(ctx context.Context, announcementID uuid.UUID) ([]string, error) {
	return a.queries.db.ListAnnouncementRoles(ctx, announcementID)
}

func (a *persistenceAdapter) AddUserAudience(ctx context.Context, announcementID uuid.UUID, userID uuid.UUID) error {
	return a.queries.AddUserAudience(ctx, announcementID, userID)
}

func (a *persistenceAdapter) ReplaceUserAudience(ctx context.Context, announcementID uuid.UUID, userIDs []uuid.UUID) error {
	return a.queries.ReplaceUserAudience(ctx, announcementID, userIDs)
}

func (a *persistenceAdapter) ListUserAudience(ctx context.Context, announcementID uuid.UUID) ([]uuid.UUID, error) {
	return a.queries.db.ListAnnouncementUsers(ctx, announcementID)
}

func (a *persistenceAdapter) AddGroupAudience(ctx context.Context, announcementID uuid.UUID, groupID uuid.UUID) error {
	return a.queries.AddGroupAudience(ctx, announcementID, groupID)
}

func (a *persistenceAdapter) ReplaceGroupAudience(ctx context.Context, announcementID uuid.UUID, groupIDs []uuid.UUID) error {
	return a.queries.ReplaceGroupAudience(ctx, announcementID, groupIDs)
}

func (a *persistenceAdapter) ListGroupAudience(ctx context.Context, announcementID uuid.UUID) ([]uuid.UUID, error) {
	return a.queries.ListGroupAudience(ctx, announcementID)
}

func (a *persistenceAdapter) ReplaceHealthContextAudience(ctx context.Context, announcementID uuid.UUID, contextIDs []uuid.UUID, includeDescendants bool) error {
	return a.queries.ReplaceHealthContextAudience(ctx, announcementID, contextIDs, includeDescendants)
}

func (a *persistenceAdapter) ListHealthContextAudience(ctx context.Context, announcementID uuid.UUID) ([]AnnouncementHealthContextAudience, error) {
	return a.queries.ListHealthContextAudience(ctx, announcementID)
}

func (a *persistenceAdapter) SaveAudienceSnapshot(ctx context.Context, announcementID uuid.UUID, channel string, recipientUserIDs []string) error {
	return a.queries.SaveAudienceSnapshot(ctx, announcementID, channel, recipientUserIDs)
}

func (a *persistenceAdapter) ListForClient(ctx context.Context, params ListAnnouncementsForClientParams) ([]Announcement, error) {
	value, err := a.queries.db.ListAnnouncementsForClient(ctx, toSQLListAnnouncementsForClientParams(params))
	if value == nil {
		return nil, err
	}
	result := make([]Announcement, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncement(item)
	}
	return result, err
}

func (a *persistenceAdapter) ListForRole(ctx context.Context, params ListAnnouncementsForRoleParams) ([]Announcement, error) {
	value, err := a.queries.db.ListAnnouncementsForRole(ctx, toSQLListAnnouncementsForRoleParams(params))
	if value == nil {
		return nil, err
	}
	result := make([]Announcement, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncement(item)
	}
	return result, err
}

func (a *persistenceAdapter) ListForUser(ctx context.Context, params ListAnnouncementsForUserParams) ([]Announcement, error) {
	value, err := a.queries.db.ListAnnouncementsForUser(ctx, toSQLListAnnouncementsForUserParams(params))
	if value == nil {
		return nil, err
	}
	result := make([]Announcement, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncement(item)
	}
	return result, err
}

func (a *persistenceAdapter) ListPublicAnnouncements(ctx context.Context, limit int32, offset int32) ([]Announcement, error) {
	value, err := a.queries.ListPublicAnnouncements(ctx, limit, offset)
	if value == nil {
		return nil, err
	}
	result := make([]Announcement, len(value))
	for i, item := range value {
		result[i] = fromSQLAnnouncement(item)
	}
	return result, err
}

func (a *persistenceAdapter) GetStats(ctx context.Context) (GetAnnouncementStatsRow, error) {
	value, err := a.queries.db.GetAnnouncementStats(ctx)
	return fromSQLGetAnnouncementStatsRow(value), err
}
