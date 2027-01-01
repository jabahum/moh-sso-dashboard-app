package notification_preferences

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/lib/pq"
	storepkg "github.com/moh-sso-dashboard/internal/db/sqlc"
)

type repository struct {
	db *sql.DB
}

func NewNotificationPreferencesRepository(store storepkg.Store) NotificationPreferencesRepository {
	var primaryDB *sql.DB
	if sqlStore, ok := store.(*storepkg.SQLStore); ok && sqlStore != nil {
		primaryDB = sqlStore.DB()
	}

	return &repository{db: primaryDB}
}

func (r *repository) GetByUserID(ctx context.Context, userID string) (NotificationPreference, error) {
	if r == nil || r.db == nil {
		return NotificationPreference{}, errors.New("notification preferences database is nil")
	}

	row := r.db.QueryRowContext(ctx, `
		SELECT
			id,
			user_id,
			email,
			email_enabled,
			sms_enabled,
			phone_number,
			phone_verified,
			quiet_hours_start,
			quiet_hours_end,
			created_at,
			updated_at
		FROM notification_preferences
		WHERE user_id = $1
		LIMIT 1
	`, userID)

	return scanNotificationPreference(row)
}

func (r *repository) Upsert(
	ctx context.Context,
	arg UpsertNotificationPreferencesParams,
) (NotificationPreference, error) {
	if r == nil || r.db == nil {
		return NotificationPreference{}, errors.New("notification preferences database is nil")
	}

	row := r.db.QueryRowContext(ctx, `
		INSERT INTO notification_preferences (
			user_id,
			email,
			email_enabled,
			sms_enabled,
			phone_number,
			phone_verified,
			quiet_hours_start,
			quiet_hours_end
		) VALUES (
			$1,
			$2,
			$3,
			$4,
			$5,
			$6,
			$7,
			$8
		)
		ON CONFLICT (user_id) DO UPDATE SET
			email = COALESCE(EXCLUDED.email, notification_preferences.email),
			email_enabled = EXCLUDED.email_enabled,
			sms_enabled = EXCLUDED.sms_enabled,
			phone_number = EXCLUDED.phone_number,
			phone_verified = CASE
				WHEN COALESCE(notification_preferences.phone_number, '') IS DISTINCT FROM COALESCE(EXCLUDED.phone_number, '')
				THEN FALSE
				ELSE notification_preferences.phone_verified
			END,
			quiet_hours_start = EXCLUDED.quiet_hours_start,
			quiet_hours_end = EXCLUDED.quiet_hours_end,
			updated_at = now()
		RETURNING
			id,
			user_id,
			email,
			email_enabled,
			sms_enabled,
			phone_number,
			phone_verified,
			quiet_hours_start,
			quiet_hours_end,
			created_at,
			updated_at
	`,
		arg.UserID,
		sql.NullString{String: arg.Email, Valid: arg.Email != ""},
		arg.EmailEnabled,
		arg.SMSEnabled,
		arg.PhoneNumber,
		arg.PhoneVerified,
		arg.QuietHoursStart,
		arg.QuietHoursEnd,
	)

	return scanNotificationPreference(row)
}

func (r *repository) EmailSettingsFor(ctx context.Context, emails []string) (map[string]EmailSettings, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("notification preferences database is nil")
	}

	seen := make(map[string]bool, len(emails))
	addresses := make([]string, 0, len(emails))
	for _, email := range emails {
		email = strings.ToLower(strings.TrimSpace(email))
		if email == "" || seen[email] {
			continue
		}
		seen[email] = true
		addresses = append(addresses, email)
	}
	settings := make(map[string]EmailSettings, len(addresses))
	if len(addresses) == 0 {
		return settings, nil
	}

	// idx_notification_preferences_lower_email (migration 000091) finds the rows.
	rows, err := r.db.QueryContext(ctx, `
		SELECT
			lower(email),
			bool_and(email_enabled),
			COALESCE((ARRAY_AGG(quiet_hours_start ORDER BY updated_at DESC)
				FILTER (WHERE COALESCE(quiet_hours_start, '') <> '' AND COALESCE(quiet_hours_end, '') <> ''))[1], ''),
			COALESCE((ARRAY_AGG(quiet_hours_end ORDER BY updated_at DESC)
				FILTER (WHERE COALESCE(quiet_hours_start, '') <> '' AND COALESCE(quiet_hours_end, '') <> ''))[1], '')
		FROM notification_preferences
		WHERE lower(email) = ANY($1::text[])
		GROUP BY lower(email)
	`, pq.Array(addresses))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			email   string
			setting EmailSettings
		)
		if err := rows.Scan(&email, &setting.EmailEnabled, &setting.QuietHoursStart, &setting.QuietHoursEnd); err != nil {
			return nil, err
		}
		settings[email] = setting
	}
	return settings, rows.Err()
}

type notificationPreferenceScanner interface {
	Scan(dest ...any) error
}

func scanNotificationPreference(scanner notificationPreferenceScanner) (NotificationPreference, error) {
	var preference NotificationPreference
	err := scanner.Scan(
		&preference.ID,
		&preference.UserID,
		&preference.Email,
		&preference.EmailEnabled,
		&preference.SMSEnabled,
		&preference.PhoneNumber,
		&preference.PhoneVerified,
		&preference.QuietHoursStart,
		&preference.QuietHoursEnd,
		&preference.CreatedAt,
		&preference.UpdatedAt,
	)
	if err != nil {
		return NotificationPreference{}, err
	}

	return preference, nil
}
