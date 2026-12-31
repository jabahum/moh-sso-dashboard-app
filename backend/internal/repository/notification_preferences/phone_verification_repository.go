package notification_preferences

import (
	"context"
	"database/sql"
	"errors"
	"time"

	storepkg "github.com/moh-sso-dashboard/internal/db/sqlc"
)

// PhoneVerificationCode is the pending code for confirming a person's phone
// number. Only the code's hash is stored.
type PhoneVerificationCode struct {
	UserID          string
	PhoneNumber     string
	CodeHash        string
	ExpiresAt       time.Time
	Attempts        int
	SentAt          time.Time
	SendCount       int
	WindowStartedAt time.Time
}

type PhoneVerificationRepository interface {
	// Get returns sql.ErrNoRows when the person has no pending code.
	Get(ctx context.Context, userID string) (PhoneVerificationCode, error)
	Save(ctx context.Context, code PhoneVerificationCode) error
	RecordFailedAttempt(ctx context.Context, userID string) error
	Delete(ctx context.Context, userID string) error
	// MarkVerified marks the phone number verified if it is still the one in
	// the person's preferences, reporting whether it was.
	MarkVerified(ctx context.Context, userID, phoneNumber string) (bool, error)
}

type phoneVerificationRepository struct{ db *sql.DB }

func NewPhoneVerificationRepository(store storepkg.Store) PhoneVerificationRepository {
	var primaryDB *sql.DB
	if sqlStore, ok := store.(*storepkg.SQLStore); ok && sqlStore != nil {
		primaryDB = sqlStore.DB()
	}
	return NewPhoneVerificationRepositoryForDB(primaryDB)
}

func NewPhoneVerificationRepositoryForDB(db *sql.DB) PhoneVerificationRepository {
	return &phoneVerificationRepository{db: db}
}

var errPhoneVerificationDBNil = errors.New("phone verification database is nil")

func (r *phoneVerificationRepository) Get(ctx context.Context, userID string) (PhoneVerificationCode, error) {
	if r == nil || r.db == nil {
		return PhoneVerificationCode{}, errPhoneVerificationDBNil
	}
	var code PhoneVerificationCode
	err := r.db.QueryRowContext(ctx, `
		SELECT user_id, phone_number, code_hash, expires_at, attempts, sent_at, send_count, window_started_at
		FROM phone_verification_codes
		WHERE user_id = $1
	`, userID).Scan(&code.UserID, &code.PhoneNumber, &code.CodeHash, &code.ExpiresAt, &code.Attempts,
		&code.SentAt, &code.SendCount, &code.WindowStartedAt)
	return code, err
}

func (r *phoneVerificationRepository) Save(ctx context.Context, code PhoneVerificationCode) error {
	if r == nil || r.db == nil {
		return errPhoneVerificationDBNil
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO phone_verification_codes
			(user_id, phone_number, code_hash, expires_at, attempts, sent_at, send_count, window_started_at)
		VALUES ($1, $2, $3, $4, 0, $5, $6, $7)
		ON CONFLICT (user_id) DO UPDATE SET
			phone_number = EXCLUDED.phone_number,
			code_hash = EXCLUDED.code_hash,
			expires_at = EXCLUDED.expires_at,
			attempts = 0,
			sent_at = EXCLUDED.sent_at,
			send_count = EXCLUDED.send_count,
			window_started_at = EXCLUDED.window_started_at
	`, code.UserID, code.PhoneNumber, code.CodeHash, code.ExpiresAt, code.SentAt, code.SendCount, code.WindowStartedAt)
	return err
}

func (r *phoneVerificationRepository) RecordFailedAttempt(ctx context.Context, userID string) error {
	if r == nil || r.db == nil {
		return errPhoneVerificationDBNil
	}
	_, err := r.db.ExecContext(ctx, `UPDATE phone_verification_codes SET attempts = attempts + 1 WHERE user_id = $1`, userID)
	return err
}

func (r *phoneVerificationRepository) Delete(ctx context.Context, userID string) error {
	if r == nil || r.db == nil {
		return errPhoneVerificationDBNil
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM phone_verification_codes WHERE user_id = $1`, userID)
	return err
}

func (r *phoneVerificationRepository) MarkVerified(ctx context.Context, userID, phoneNumber string) (bool, error) {
	if r == nil || r.db == nil {
		return false, errPhoneVerificationDBNil
	}
	result, err := r.db.ExecContext(ctx, `
		UPDATE notification_preferences
		SET phone_verified = TRUE, updated_at = now()
		WHERE user_id = $1 AND phone_number = $2
	`, userID, phoneNumber)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}
