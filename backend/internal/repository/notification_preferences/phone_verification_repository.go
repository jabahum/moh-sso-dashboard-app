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
	// Reserve stores a new code (ExpiresAt, SentAt and CodeHash set) in place
	// of the pending one if the send limits allow it, reporting whether they
	// did. The check and the write are one statement, so parallel requests
	// cannot get past the limits together.
	Reserve(ctx context.Context, code PhoneVerificationCode, limits SendLimits) (bool, error)
	// UseAttempt counts one try against the pending code, if it has tries
	// left, and returns the code with the new count. false means there is no
	// pending code or no tries left. The try is counted before the code is
	// compared, so parallel guesses cannot exceed maxAttempts.
	UseAttempt(ctx context.Context, userID string, maxAttempts int) (PhoneVerificationCode, bool, error)
	Delete(ctx context.Context, userID string) error
	// MarkVerified marks the phone number verified if it is still the one in
	// the person's preferences, reporting whether it was.
	MarkVerified(ctx context.Context, userID, phoneNumber string) (bool, error)
}

// SendLimits are how often a person may be sent a code: not again within
// ResendAfter, and at most MaxSends within Window.
type SendLimits struct {
	ResendAfter time.Duration
	Window      time.Duration
	MaxSends    int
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

func (r *phoneVerificationRepository) Reserve(ctx context.Context, code PhoneVerificationCode, limits SendLimits) (bool, error) {
	if r == nil || r.db == nil {
		return false, errPhoneVerificationDBNil
	}
	// ON CONFLICT locks the pending row, so its WHERE sees the latest send.
	var userID string
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO phone_verification_codes AS p
			(user_id, phone_number, code_hash, expires_at, attempts, sent_at, send_count, window_started_at)
		VALUES ($1, $2, $3, $4, 0, $5, 1, $5)
		ON CONFLICT (user_id) DO UPDATE SET
			phone_number = EXCLUDED.phone_number,
			code_hash = EXCLUDED.code_hash,
			expires_at = EXCLUDED.expires_at,
			attempts = 0,
			sent_at = EXCLUDED.sent_at,
			send_count = CASE WHEN EXCLUDED.sent_at - p.window_started_at < $6 * interval '1 second'
				THEN p.send_count + 1 ELSE 1 END,
			window_started_at = CASE WHEN EXCLUDED.sent_at - p.window_started_at < $6 * interval '1 second'
				THEN p.window_started_at ELSE EXCLUDED.sent_at END
		WHERE p.sent_at <= EXCLUDED.sent_at - $7 * interval '1 second'
			AND (EXCLUDED.sent_at - p.window_started_at >= $6 * interval '1 second' OR p.send_count < $8)
		RETURNING user_id
	`, code.UserID, code.PhoneNumber, code.CodeHash, code.ExpiresAt, code.SentAt,
		limits.Window.Seconds(), limits.ResendAfter.Seconds(), limits.MaxSends).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (r *phoneVerificationRepository) UseAttempt(ctx context.Context, userID string, maxAttempts int) (PhoneVerificationCode, bool, error) {
	if r == nil || r.db == nil {
		return PhoneVerificationCode{}, false, errPhoneVerificationDBNil
	}
	var code PhoneVerificationCode
	err := r.db.QueryRowContext(ctx, `
		UPDATE phone_verification_codes SET attempts = attempts + 1
		WHERE user_id = $1 AND attempts < $2
		RETURNING user_id, phone_number, code_hash, expires_at, attempts, sent_at, send_count, window_started_at
	`, userID, maxAttempts).Scan(&code.UserID, &code.PhoneNumber, &code.CodeHash, &code.ExpiresAt, &code.Attempts,
		&code.SentAt, &code.SendCount, &code.WindowStartedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return PhoneVerificationCode{}, false, nil
	}
	return code, err == nil, err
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
