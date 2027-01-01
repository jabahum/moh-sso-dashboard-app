package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	prefs "github.com/moh-sso-dashboard/internal/repository/notification_preferences"
)

// Phone verification limits.
const (
	PhoneVerificationCodeTTL      = 10 * time.Minute
	PhoneVerificationResendAfter  = time.Minute
	PhoneVerificationMaxAttempts  = 5
	PhoneVerificationMaxSends     = 5
	PhoneVerificationSendWindow   = time.Hour
	phoneVerificationCodeDigits   = 6
	phoneVerificationCodeMaxValue = 1_000_000
)

var (
	ErrPhoneNumberMissing        = errors.New("add a phone number to your notification settings first")
	ErrPhoneAlreadyVerified      = errors.New("this phone number is already verified")
	ErrPhoneVerificationNoSMS    = errors.New("SMS is not available, so phone numbers cannot be verified right now")
	ErrPhoneVerificationNotFound = errors.New("request a new verification code")
	ErrPhoneVerificationExpired  = errors.New("the verification code has expired; request a new one")
	ErrPhoneVerificationLocked   = errors.New("too many wrong codes; request a new one")
	ErrPhoneVerificationWrong    = errors.New("the verification code is not correct")
	ErrPhoneChangedSinceCode     = errors.New("the phone number changed after the code was sent; request a new one")
)

// PhoneVerificationRateLimited is returned when a code was sent too recently
// or too often; RetryAfter says when another can be sent.
type PhoneVerificationRateLimited struct{ RetryAfter time.Duration }

func (e *PhoneVerificationRateLimited) Error() string {
	return fmt.Sprintf("a code was sent recently; try again in %d seconds", int(e.RetryAfter.Round(time.Second).Seconds()))
}

// PhoneVerificationSent describes a code that was just sent.
type PhoneVerificationSent struct {
	SentTo      string    `json:"sent_to"`
	ExpiresAt   time.Time `json:"expires_at"`
	ResendAfter time.Time `json:"resend_after"`
}

// PhoneVerificationService lets a person confirm, by a code sent by SMS, that
// the phone number in their notification preferences is theirs. Announcement
// SMS goes only to verified numbers.
type PhoneVerificationService struct {
	preferences  prefs.NotificationPreferencesRepository
	codes        prefs.PhoneVerificationRepository
	sms          SMSService
	platformName string
	required     bool
	now          func() time.Time
	newCode      func() (string, error)
}

func NewPhoneVerificationService(
	preferences prefs.NotificationPreferencesRepository,
	codes prefs.PhoneVerificationRepository,
	sms SMSService,
	platformName string,
	required bool,
) *PhoneVerificationService {
	if strings.TrimSpace(platformName) == "" {
		platformName = "the portal"
	}
	return &PhoneVerificationService{preferences: preferences, codes: codes, sms: sms,
		platformName: strings.TrimSpace(platformName), required: required, now: time.Now, newCode: randomVerificationCode}
}

// Required reports whether announcement SMS reaches only verified numbers
// (SMS_REQUIRE_VERIFIED_PHONE). Verification is offered either way.
func (s *PhoneVerificationService) Required() bool { return s != nil && s.required }

// SendCode sends a new code to the person's saved phone number.
func (s *PhoneVerificationService) SendCode(ctx context.Context, userID string) (PhoneVerificationSent, error) {
	if s == nil || s.preferences == nil || s.codes == nil {
		return PhoneVerificationSent{}, errors.New("phone verification is not configured")
	}
	if s.sms == nil || !s.sms.Enabled() {
		return PhoneVerificationSent{}, ErrPhoneVerificationNoSMS
	}
	preference, err := s.preferences.GetByUserID(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && strings.TrimSpace(preference.PhoneNumber.String) == "") {
		return PhoneVerificationSent{}, ErrPhoneNumberMissing
	}
	if err != nil {
		return PhoneVerificationSent{}, err
	}
	if preference.PhoneVerified {
		return PhoneVerificationSent{}, ErrPhoneAlreadyVerified
	}
	phone := strings.TrimSpace(preference.PhoneNumber.String)

	now := s.now()
	code, err := s.newCode()
	if err != nil {
		return PhoneVerificationSent{}, err
	}
	expires := now.Add(PhoneVerificationCodeTTL)
	// Reserved before sending, so a failed send still counts towards the
	// limits; the limits are checked in the same step as the write.
	reserved, err := s.codes.Reserve(ctx, prefs.PhoneVerificationCode{
		UserID: userID, PhoneNumber: phone, CodeHash: phoneVerificationCodeHash(userID, phone, code),
		ExpiresAt: expires, SentAt: now,
	}, prefs.SendLimits{ResendAfter: PhoneVerificationResendAfter, Window: PhoneVerificationSendWindow,
		MaxSends: PhoneVerificationMaxSends})
	if err != nil {
		return PhoneVerificationSent{}, err
	}
	if !reserved {
		return PhoneVerificationSent{}, s.rateLimited(ctx, userID, now)
	}
	message := fmt.Sprintf("%s is your %s verification code. It expires in %d minutes. Do not share it.",
		code, s.platformName, int(PhoneVerificationCodeTTL.Minutes()))
	if _, err := s.sms.Send(ctx, SMSMessage{To: phone, Body: message,
		Metadata: map[string]string{"purpose": "phone_verification"}}); err != nil {
		return PhoneVerificationSent{}, fmt.Errorf("send verification code: %w", err)
	}
	return PhoneVerificationSent{SentTo: maskPhoneNumber(phone), ExpiresAt: expires,
		ResendAfter: now.Add(PhoneVerificationResendAfter)}, nil
}

// rateLimited says how long the person must wait for another code.
func (s *PhoneVerificationService) rateLimited(ctx context.Context, userID string, now time.Time) error {
	previous, err := s.codes.Get(ctx, userID)
	if err != nil {
		return &PhoneVerificationRateLimited{RetryAfter: PhoneVerificationResendAfter}
	}
	if wait := previous.SentAt.Add(PhoneVerificationResendAfter).Sub(now); wait > 0 {
		return &PhoneVerificationRateLimited{RetryAfter: wait}
	}
	if wait := previous.WindowStartedAt.Add(PhoneVerificationSendWindow).Sub(now); wait > 0 {
		return &PhoneVerificationRateLimited{RetryAfter: wait}
	}
	return &PhoneVerificationRateLimited{RetryAfter: PhoneVerificationResendAfter}
}

// ConfirmCode checks the code and, when it matches, marks the phone number
// verified.
func (s *PhoneVerificationService) ConfirmCode(ctx context.Context, userID, code string) error {
	if s == nil || s.codes == nil {
		return errors.New("phone verification is not configured")
	}
	code = strings.TrimSpace(code)
	pending, ok, err := s.codes.UseAttempt(ctx, userID, PhoneVerificationMaxAttempts)
	if err != nil {
		return err
	}
	if !ok {
		existing, err := s.codes.Get(ctx, userID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrPhoneVerificationNotFound
		}
		if err != nil {
			return err
		}
		if !s.now().Before(existing.ExpiresAt) {
			return ErrPhoneVerificationExpired
		}
		return ErrPhoneVerificationLocked
	}
	if !s.now().Before(pending.ExpiresAt) {
		return ErrPhoneVerificationExpired
	}
	want := phoneVerificationCodeHash(userID, pending.PhoneNumber, code)
	if len(code) != phoneVerificationCodeDigits || subtle.ConstantTimeCompare([]byte(want), []byte(pending.CodeHash)) != 1 {
		if pending.Attempts >= PhoneVerificationMaxAttempts {
			return ErrPhoneVerificationLocked
		}
		return ErrPhoneVerificationWrong
	}
	verified, err := s.codes.MarkVerified(ctx, userID, pending.PhoneNumber)
	if err != nil {
		return err
	}
	if err := s.codes.Delete(ctx, userID); err != nil {
		return err
	}
	if !verified {
		return ErrPhoneChangedSinceCode
	}
	return nil
}

// IsPhoneVerificationUserError reports whether err is one the person can act
// on (shown to them as is).
func IsPhoneVerificationUserError(err error) bool {
	for _, known := range []error{ErrPhoneNumberMissing, ErrPhoneAlreadyVerified, ErrPhoneVerificationNotFound,
		ErrPhoneVerificationExpired, ErrPhoneVerificationLocked, ErrPhoneVerificationWrong, ErrPhoneChangedSinceCode} {
		if errors.Is(err, known) {
			return true
		}
	}
	return false
}

func phoneVerificationCodeHash(userID, phone, code string) string {
	sum := sha256.Sum256([]byte(userID + "\x00" + phone + "\x00" + code))
	return hex.EncodeToString(sum[:])
}

func randomVerificationCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(phoneVerificationCodeMaxValue))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", phoneVerificationCodeDigits, n.Int64()), nil
}

// maskPhoneNumber keeps the last three digits: "+256•••••••123".
func maskPhoneNumber(phone string) string {
	if len(phone) <= 4 {
		return phone
	}
	prefix := ""
	if strings.HasPrefix(phone, "+") {
		prefix = phone[:min(4, len(phone)-3)]
	}
	return prefix + strings.Repeat("•", len(phone)-len(prefix)-3) + phone[len(phone)-3:]
}
