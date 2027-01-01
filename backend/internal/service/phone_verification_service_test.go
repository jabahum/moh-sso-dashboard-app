package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	prefs "github.com/moh-sso-dashboard/internal/repository/notification_preferences"
)

type fakePreferences struct {
	prefs.NotificationPreferencesRepository
	row prefs.NotificationPreference
}

func (f *fakePreferences) GetByUserID(context.Context, string) (prefs.NotificationPreference, error) {
	if f.row.UserID == "" {
		return prefs.NotificationPreference{}, sql.ErrNoRows
	}
	return f.row, nil
}

type fakeCodes struct {
	code     *prefs.PhoneVerificationCode
	verified string
}

func (f *fakeCodes) Get(context.Context, string) (prefs.PhoneVerificationCode, error) {
	if f.code == nil {
		return prefs.PhoneVerificationCode{}, sql.ErrNoRows
	}
	return *f.code, nil
}
func (f *fakeCodes) Reserve(_ context.Context, code prefs.PhoneVerificationCode, limits prefs.SendLimits) (bool, error) {
	code.SendCount, code.WindowStartedAt = 1, code.SentAt
	if p := f.code; p != nil {
		if code.SentAt.Sub(p.SentAt) < limits.ResendAfter {
			return false, nil
		}
		if code.SentAt.Sub(p.WindowStartedAt) < limits.Window {
			if p.SendCount >= limits.MaxSends {
				return false, nil
			}
			code.SendCount, code.WindowStartedAt = p.SendCount+1, p.WindowStartedAt
		}
	}
	f.code = &code
	return true, nil
}
func (f *fakeCodes) UseAttempt(_ context.Context, _ string, max int) (prefs.PhoneVerificationCode, bool, error) {
	if f.code == nil || f.code.Attempts >= max {
		return prefs.PhoneVerificationCode{}, false, nil
	}
	f.code.Attempts++
	return *f.code, true, nil
}
func (f *fakeCodes) Delete(context.Context, string) error { f.code = nil; return nil }
func (f *fakeCodes) MarkVerified(_ context.Context, _ string, phone string) (bool, error) {
	f.verified = phone
	return phone == "+256700000123", nil
}

type fakeSMS struct {
	enabled bool
	sent    []SMSMessage
}

func (f *fakeSMS) Send(_ context.Context, m SMSMessage) (SMSResult, error) {
	f.sent = append(f.sent, m)
	return SMSResult{}, nil
}
func (f *fakeSMS) NormalizePhoneNumber(p string) (string, error) { return p, nil }
func (f *fakeSMS) Enabled() bool                                 { return f.enabled }

func verificationFixture(phone string, verified bool) (*PhoneVerificationService, *fakeCodes, *fakeSMS, *time.Time) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	codes, sms := &fakeCodes{}, &fakeSMS{enabled: true}
	s := NewPhoneVerificationService(&fakePreferences{row: prefs.NotificationPreference{UserID: "u1",
		PhoneNumber: sql.NullString{String: phone, Valid: phone != ""}, PhoneVerified: verified}}, codes, sms, "Portal", true)
	s.now = func() time.Time { return now }
	s.newCode = func() (string, error) { return "042817", nil }
	return s, codes, sms, &now
}

func TestPhoneVerificationSendsAndConfirms(t *testing.T) {
	s, codes, sms, _ := verificationFixture("+256700000123", false)
	sent, err := s.SendCode(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(sms.sent) != 1 || sms.sent[0].To != "+256700000123" || !strings.Contains(sms.sent[0].Body, "042817") {
		t.Fatalf("sms %+v", sms.sent)
	}
	if strings.Contains(codes.code.CodeHash, "042817") || sent.SentTo != "+256••••••123" {
		t.Fatalf("code stored in clear or phone not masked: %+v %+v", codes.code, sent)
	}
	if err := s.ConfirmCode(context.Background(), "u1", " 042817 "); err != nil {
		t.Fatal(err)
	}
	if codes.verified != "+256700000123" || codes.code != nil {
		t.Fatalf("not marked verified or code kept: %+v", codes)
	}
}

func TestPhoneVerificationRefusals(t *testing.T) {
	ctx := context.Background()
	if s, _, _, _ := verificationFixture("", false); !errors.Is(firstErr(s.SendCode(ctx, "u1")), ErrPhoneNumberMissing) {
		t.Fatal("missing phone")
	}
	if s, _, _, _ := verificationFixture("+256700000123", true); !errors.Is(firstErr(s.SendCode(ctx, "u1")), ErrPhoneAlreadyVerified) {
		t.Fatal("already verified")
	}
	s, _, sms, _ := verificationFixture("+256700000123", false)
	sms.enabled = false
	if !errors.Is(firstErr(s.SendCode(ctx, "u1")), ErrPhoneVerificationNoSMS) {
		t.Fatal("sms disabled")
	}
	s, _, _, _ = verificationFixture("+256700000123", false)
	if !errors.Is(s.ConfirmCode(ctx, "u1", "042817"), ErrPhoneVerificationNotFound) {
		t.Fatal("confirm without a code")
	}
}

func TestPhoneVerificationLimits(t *testing.T) {
	ctx := context.Background()
	s, codes, sms, now := verificationFixture("+256700000123", false)
	if _, err := s.SendCode(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	var limited *PhoneVerificationRateLimited
	if _, err := s.SendCode(ctx, "u1"); !errors.As(err, &limited) || limited.RetryAfter != time.Minute {
		t.Fatalf("resend within a minute: %v", err)
	}
	for i := 2; i <= PhoneVerificationMaxSends; i++ {
		*now = now.Add(PhoneVerificationResendAfter)
		if _, err := s.SendCode(ctx, "u1"); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}
	*now = now.Add(PhoneVerificationResendAfter)
	if _, err := s.SendCode(ctx, "u1"); !errors.As(err, &limited) {
		t.Fatalf("sixth send in an hour: %v", err)
	}
	*now = now.Add(PhoneVerificationSendWindow)
	if _, err := s.SendCode(ctx, "u1"); err != nil || codes.code.SendCount != 1 {
		t.Fatalf("new window: %v %+v", err, codes.code)
	}
	if len(sms.sent) != PhoneVerificationMaxSends+1 {
		t.Fatalf("sent %d", len(sms.sent))
	}

	// Wrong codes lock the code after the last allowed attempt.
	for i := 1; i < PhoneVerificationMaxAttempts; i++ {
		if err := s.ConfirmCode(ctx, "u1", "000000"); !errors.Is(err, ErrPhoneVerificationWrong) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if err := s.ConfirmCode(ctx, "u1", "000000"); !errors.Is(err, ErrPhoneVerificationLocked) {
		t.Fatalf("last attempt: %v", err)
	}
	if err := s.ConfirmCode(ctx, "u1", "042817"); !errors.Is(err, ErrPhoneVerificationLocked) {
		t.Fatalf("right code after lock: %v", err)
	}

	// Codes expire.
	*now = now.Add(PhoneVerificationSendWindow)
	if _, err := s.SendCode(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(PhoneVerificationCodeTTL)
	if err := s.ConfirmCode(ctx, "u1", "042817"); !errors.Is(err, ErrPhoneVerificationExpired) {
		t.Fatalf("expired: %v", err)
	}
}

func TestPhoneVerificationNoticesChangedNumber(t *testing.T) {
	s, codes, _, _ := verificationFixture("+256700000999", false)
	if _, err := s.SendCode(context.Background(), "u1"); err != nil {
		t.Fatal(err)
	}
	// The fake store reports the saved number no longer matches.
	if err := s.ConfirmCode(context.Background(), "u1", "042817"); !errors.Is(err, ErrPhoneChangedSinceCode) || codes.code != nil {
		t.Fatalf("changed number: %v %+v", err, codes.code)
	}
}

func firstErr(_ PhoneVerificationSent, err error) error { return err }
