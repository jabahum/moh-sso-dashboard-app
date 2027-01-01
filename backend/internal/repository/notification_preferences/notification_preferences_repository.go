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

// EmailSettings are the email settings saved with one address.
type EmailSettings struct {
	// EmailEnabled is false when anyone with the address switched email off.
	EmailEnabled bool
	// QuietHoursStart and QuietHoursEnd ("HH:MM") are the newest quiet hours
	// set for the address, or empty when none are.
	QuietHoursStart string
	QuietHoursEnd   string
}

type NotificationPreferencesRepository interface {
	GetByUserID(ctx context.Context, userID string) (NotificationPreference, error)
	Upsert(ctx context.Context, arg UpsertNotificationPreferencesParams) (NotificationPreference, error)
	// EmailSettingsFor returns, in one query, the settings saved for each of
	// the given addresses, keyed by lower-case address. Addresses nobody
	// saved settings for are left out.
	EmailSettingsFor(ctx context.Context, emails []string) (map[string]EmailSettings, error)
}
