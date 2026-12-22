package notification_preferences

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
)

type NotificationPreference struct {
	ID              uuid.UUID
	UserID          string
	Email           sql.NullString
	EmailEnabled    bool
	SMSEnabled      bool
	PhoneNumber     sql.NullString
	PhoneVerified   bool
	QuietHoursStart sql.NullString
	QuietHoursEnd   sql.NullString
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type UpsertNotificationPreferencesParams struct {
	UserID string
	// Email is the user's address; empty keeps the one already saved.
	Email           string
	EmailEnabled    bool
	SMSEnabled      bool
	PhoneNumber     sql.NullString
	PhoneVerified   bool
	QuietHoursStart sql.NullString
	QuietHoursEnd   sql.NullString
}

type ListNotificationPreferencesForSMSParams struct {
	Limit  int32
	Offset int32
}

type NotificationPreferencesRepository interface {
	GetByUserID(ctx context.Context, userID string) (NotificationPreference, error)
	Upsert(ctx context.Context, arg UpsertNotificationPreferencesParams) (NotificationPreference, error)
	ListForSMS(ctx context.Context, arg ListNotificationPreferencesForSMSParams) ([]NotificationPreference, error)
	// EmailDisabledFor reports whether a user with this email address has
	// switched email notifications off.
	EmailDisabledFor(ctx context.Context, email string) (bool, error)
	// QuietHoursFor returns the quiet hours ("HH:MM") set by the person with
	// this email, or empty strings when they set none.
	QuietHoursFor(ctx context.Context, email string) (start, end string, err error)
}
