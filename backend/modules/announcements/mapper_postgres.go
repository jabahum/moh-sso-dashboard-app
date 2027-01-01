package announcements

import (
	"database/sql"
	"time"

	db "github.com/mohuganda/moh-sso-dashboard/backend/modules/announcements/internal/postgres"
)

func fromSQLAnnouncement(value db.Announcement) Announcement {
	return Announcement{
		ID:                      value.ID,
		Title:                   value.Title,
		Message:                 value.Message,
		Summary:                 value.Summary,
		Level:                   AnnouncementLevel(value.Level),
		Tag:                     value.Tag,
		LinkUrl:                 value.LinkUrl,
		Priority:                value.Priority,
		IsPinned:                value.IsPinned,
		Status:                  AnnouncementStatus(value.Status),
		PublishAt:               value.PublishAt,
		ExpiresAt:               value.ExpiresAt,
		AudienceType:            AnnouncementAudienceType(value.AudienceType),
		CreatedBy:               value.CreatedBy,
		UpdatedBy:               value.UpdatedBy,
		PublishedBy:             value.PublishedBy,
		ArchivedBy:              value.ArchivedBy,
		CreatedAt:               value.CreatedAt,
		UpdatedAt:               value.UpdatedAt,
		PublishedAt:             value.PublishedAt,
		ArchivedAt:              value.ArchivedAt,
		DeletedAt:               value.DeletedAt,
		DeletedBy:               value.DeletedBy,
		Version:                 value.Version,
		NotifyByEmail:           value.NotifyByEmail,
		EmailNotificationSentAt: value.EmailNotificationSentAt,
		LinkLabel:               value.LinkLabel,
		NotifyBySms:             value.NotifyBySms,
		SmsMessage:              value.SmsMessage,
		SmsNotificationQueuedAt: value.SmsNotificationQueuedAt,
	}
}

func fromSQLAnnouncementAttachment(value db.AnnouncementAttachment) AnnouncementAttachment {
	return AnnouncementAttachment{
		ID:               value.ID,
		AnnouncementID:   value.AnnouncementID,
		FileName:         value.FileName,
		OriginalFileName: value.OriginalFileName,
		ContentType:      value.ContentType,
		FileSize:         value.FileSize,
		StorageProvider:  value.StorageProvider,
		StorageKey:       value.StorageKey,
		Checksum:         value.Checksum,
		UploadedBy:       value.UploadedBy,
		IncludeInEmail:   value.IncludeInEmail,
		Inline:           value.Inline,
		ContentID:        value.ContentID,
		SortOrder:        value.SortOrder,
		CreatedAt:        value.CreatedAt,
		DeletedAt:        value.DeletedAt,
		DeletedBy:        value.DeletedBy,
	}
}

func toSQLCreateAnnouncementAttachmentParams(value CreateAnnouncementAttachmentParams) db.CreateAnnouncementAttachmentParams {
	return db.CreateAnnouncementAttachmentParams{
		ID:               value.ID,
		AnnouncementID:   value.AnnouncementID,
		FileName:         value.FileName,
		OriginalFileName: value.OriginalFileName,
		ContentType:      value.ContentType,
		FileSize:         value.FileSize,
		StorageProvider:  value.StorageProvider,
		StorageKey:       value.StorageKey,
		Checksum:         value.Checksum,
		UploadedBy:       value.UploadedBy,
		IncludeInEmail:   value.IncludeInEmail,
		Inline:           value.Inline,
		ContentID:        value.ContentID,
		SortOrder:        value.SortOrder,
	}
}

func toSQLCreateAnnouncementParams(value CreateAnnouncementParams) db.CreateAnnouncementParams {
	return db.CreateAnnouncementParams{
		Title:         value.Title,
		Message:       value.Message,
		Summary:       value.Summary,
		Level:         db.AnnouncementLevel(value.Level),
		Tag:           value.Tag,
		LinkUrl:       value.LinkUrl,
		LinkLabel:     value.LinkLabel,
		Priority:      value.Priority,
		IsPinned:      value.IsPinned,
		Status:        db.AnnouncementStatus(value.Status),
		PublishAt:     utcSQLTime(value.PublishAt),
		ExpiresAt:     utcSQLTime(value.ExpiresAt),
		AudienceType:  db.AnnouncementAudienceType(value.AudienceType),
		NotifyByEmail: value.NotifyByEmail,
		NotifyBySms:   value.NotifyBySms,
		SmsMessage:    value.SmsMessage,
		CreatedBy:     value.CreatedBy,
	}
}

func toSQLDraftAnnouncementParams(value DraftAnnouncementParams) db.DraftAnnouncementParams {
	return db.DraftAnnouncementParams{
		ID:        value.ID,
		UpdatedBy: value.UpdatedBy,
	}
}

func toSQLGetAnnouncementAttachmentByIDParams(value GetAnnouncementAttachmentByIDParams) db.GetAnnouncementAttachmentByIDParams {
	return db.GetAnnouncementAttachmentByIDParams{
		ID:             value.ID,
		AnnouncementID: value.AnnouncementID,
	}
}

func fromSQLGetAnnouncementStatsRow(value db.GetAnnouncementStatsRow) GetAnnouncementStatsRow {
	return GetAnnouncementStatsRow{
		Total:          value.Total,
		DraftCount:     value.DraftCount,
		ScheduledCount: value.ScheduledCount,
		PublishedCount: value.PublishedCount,
		ArchivedCount:  value.ArchivedCount,
		ActiveCount:    value.ActiveCount,
	}
}

func toSQLListActivePublishedAnnouncementsParams(value ListActivePublishedAnnouncementsParams) db.ListActivePublishedAnnouncementsParams {
	return db.ListActivePublishedAnnouncementsParams{
		Limit:  value.Limit,
		Offset: value.Offset,
	}
}

func toSQLListAnnouncementsAdminParams(value ListAnnouncementsAdminParams) db.ListAnnouncementsAdminParams {
	return db.ListAnnouncementsAdminParams{
		Limit:  value.Limit,
		Offset: value.Offset,
	}
}

func toSQLListAnnouncementsByStatusParams(value ListAnnouncementsByStatusParams) db.ListAnnouncementsByStatusParams {
	return db.ListAnnouncementsByStatusParams{
		Status: db.AnnouncementStatus(value.Status),
		Limit:  value.Limit,
		Offset: value.Offset,
	}
}

func toSQLListAnnouncementsCreatedByUserParams(value ListAnnouncementsCreatedByUserParams) db.ListAnnouncementsCreatedByUserParams {
	return db.ListAnnouncementsCreatedByUserParams{
		CreatedBy: value.CreatedBy,
		Limit:     value.Limit,
		Offset:    value.Offset,
	}
}

func toSQLListAnnouncementsForClientParams(value ListAnnouncementsForClientParams) db.ListAnnouncementsForClientParams {
	return db.ListAnnouncementsForClientParams{
		ClientID: value.ClientID,
		Limit:    value.Limit,
		Offset:   value.Offset,
	}
}

func toSQLListAnnouncementsForRoleParams(value ListAnnouncementsForRoleParams) db.ListAnnouncementsForRoleParams {
	return db.ListAnnouncementsForRoleParams{
		RoleName:   value.RoleName,
		PageOffset: value.PageOffset,
		PageLimit:  value.PageLimit,
	}
}

func toSQLListAnnouncementsForUserParams(value ListAnnouncementsForUserParams) db.ListAnnouncementsForUserParams {
	return db.ListAnnouncementsForUserParams{
		UserID: value.UserID,
		Limit:  value.Limit,
		Offset: value.Offset,
	}
}

func toSQLScheduleAnnouncementParams(value ScheduleAnnouncementParams) db.ScheduleAnnouncementParams {
	return db.ScheduleAnnouncementParams{
		ID:        value.ID,
		PublishAt: utcSQLTime(value.PublishAt),
		UpdatedBy: value.UpdatedBy,
	}
}

func toSQLSearchAnnouncementsAdminParams(value SearchAnnouncementsAdminParams) db.SearchAnnouncementsAdminParams {
	return db.SearchAnnouncementsAdminParams{
		SearchText: value.SearchText,
		PageOffset: value.PageOffset,
		PageLimit:  value.PageLimit,
	}
}

func toSQLSoftDeleteAnnouncementAttachmentParams(value SoftDeleteAnnouncementAttachmentParams) db.SoftDeleteAnnouncementAttachmentParams {
	return db.SoftDeleteAnnouncementAttachmentParams{
		ID:             value.ID,
		AnnouncementID: value.AnnouncementID,
		DeletedBy:      value.DeletedBy,
	}
}

func toSQLUpdateAnnouncementAttachmentParams(value UpdateAnnouncementAttachmentParams) db.UpdateAnnouncementAttachmentParams {
	return db.UpdateAnnouncementAttachmentParams{
		ID:             value.ID,
		AnnouncementID: value.AnnouncementID,
		IncludeInEmail: value.IncludeInEmail,
		Inline:         value.Inline,
		ContentID:      value.ContentID,
		SortOrder:      value.SortOrder,
	}
}

func toSQLUpdateAnnouncementParams(value UpdateAnnouncementParams) db.UpdateAnnouncementParams {
	return db.UpdateAnnouncementParams{
		ID:            value.ID,
		Title:         value.Title,
		Message:       value.Message,
		Summary:       value.Summary,
		Level:         db.AnnouncementLevel(value.Level),
		Tag:           value.Tag,
		LinkUrl:       value.LinkUrl,
		LinkLabel:     value.LinkLabel,
		Priority:      value.Priority,
		IsPinned:      value.IsPinned,
		PublishAt:     utcSQLTime(value.PublishAt),
		ExpiresAt:     utcSQLTime(value.ExpiresAt),
		AudienceType:  db.AnnouncementAudienceType(value.AudienceType),
		NotifyByEmail: value.NotifyByEmail,
		NotifyBySms:   value.NotifyBySms,
		SmsMessage:    value.SmsMessage,
		UpdatedBy:     value.UpdatedBy,
	}
}

func toSQLUpdateAnnouncementStatusParams(value UpdateAnnouncementStatusParams) db.UpdateAnnouncementStatusParams {
	return db.UpdateAnnouncementStatusParams{
		ID:        value.ID,
		Status:    db.AnnouncementStatus(value.Status),
		UpdatedBy: value.UpdatedBy,
	}
}

// The existing schema stores lifecycle times as UTC timestamp without time zone.
// Normalize bound instants so PostgreSQL does not discard an RFC3339 offset.
func utcSQLTime(value sql.NullTime) sql.NullTime {
	if value.Valid {
		value.Time = value.Time.In(time.UTC)
	}
	return value
}
