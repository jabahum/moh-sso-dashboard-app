package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/config"
	"github.com/moh-sso-dashboard/internal/model"
	notificationPreferencesRepository "github.com/moh-sso-dashboard/internal/repository/notification_preferences"
)

type fakeNotificationPreferencesRepo struct {
	disabled map[string]bool
	quiet    map[string][2]string
	err      error
	upserted []notificationPreferencesRepository.UpsertNotificationPreferencesParams
}

func (f *fakeNotificationPreferencesRepo) GetByUserID(context.Context, string) (notificationPreferencesRepository.NotificationPreference, error) {
	return notificationPreferencesRepository.NotificationPreference{}, sql.ErrNoRows
}

func (f *fakeNotificationPreferencesRepo) Upsert(_ context.Context, arg notificationPreferencesRepository.UpsertNotificationPreferencesParams) (notificationPreferencesRepository.NotificationPreference, error) {
	f.upserted = append(f.upserted, arg)
	return notificationPreferencesRepository.NotificationPreference{UserID: arg.UserID, EmailEnabled: arg.EmailEnabled}, nil
}

func (f *fakeNotificationPreferencesRepo) ListForSMS(context.Context, notificationPreferencesRepository.ListNotificationPreferencesForSMSParams) ([]notificationPreferencesRepository.NotificationPreference, error) {
	return nil, nil
}

func (f *fakeNotificationPreferencesRepo) EmailDisabledFor(_ context.Context, email string) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return f.disabled[strings.ToLower(email)], nil
}

func (f *fakeNotificationPreferencesRepo) QuietHoursFor(_ context.Context, email string) (string, string, error) {
	if f.err != nil {
		return "", "", f.err
	}
	window := f.quiet[strings.ToLower(email)]
	return window[0], window[1], nil
}

const testAdminEmail = "alerts@health.example"

func newPolicyTestService(prefs notificationPreferencesRepository.NotificationPreferencesRepository) (*notificationsService, *fakeNotificationDeliveryRepo) {
	deliveries := &fakeNotificationDeliveryRepo{}
	cfg := &config.Config{}
	cfg.Notification.SystemAdminEmail = testAdminEmail
	svc := NewNotificationsService(cfg, &fakeNotificationsRepo{deliveries: deliveries}, deliveries, prefs, nil)
	return svc.(*notificationsService), deliveries
}

func emailTo(address string) model.NotificationDeliveryRequest {
	return model.NotificationDeliveryRequest{
		Channel:   model.NotificationChannelEmail,
		Recipient: map[string]any{"email": address},
		Payload:   map[string]any{"subject": "s", "text_body": "b"},
	}
}

func inApp() model.NotificationDeliveryRequest {
	return model.NotificationDeliveryRequest{
		Channel:   model.NotificationChannelInApp,
		Recipient: map[string]any{"target_role": "admin"},
	}
}

func channels(deliveries []model.NotificationDeliveryRequest) []string {
	out := make([]string, 0, len(deliveries))
	for _, d := range deliveries {
		out = append(out, string(d.Channel))
	}
	return out
}

func TestEmailPolicyDropsRoutineAdminAlerts(t *testing.T) {
	svc, _ := newPolicyTestService(nil)

	for _, routine := range []string{"SYSTEM_STARTUP", "DOCUMENT_CREATED", "CLIENT_TOLE_UPDATED", "USER_DISABLED", "AUTH_LOGIN_FAILED"} {
		kept := svc.applyEmailPolicy(context.Background(), routine, []model.NotificationDeliveryRequest{inApp(), emailTo("Alerts@Health.Example")})
		if got := channels(kept); len(got) != 1 || got[0] != string(model.NotificationChannelInApp) {
			t.Fatalf("%s: want only the in-app delivery, got %v", routine, got)
		}
	}
}

func TestEmailPolicyKeepsActionableAdminAlerts(t *testing.T) {
	svc, _ := newPolicyTestService(nil)

	for _, actionable := range []string{string(model.AccountRequested), string(model.BackupFailed), string(model.ClientDeleted), string(model.LoginFailedRepeated), "SURVEILLANCE_ALERT_IMPORT_FAILED"} {
		kept := svc.applyEmailPolicy(context.Background(), actionable, []model.NotificationDeliveryRequest{inApp(), emailTo(testAdminEmail)})
		if len(kept) != 2 {
			t.Fatalf("%s: want in-app and email, got %v", actionable, channels(kept))
		}
	}
}

func TestEmailPolicyKeepsEmailsToOtherPeople(t *testing.T) {
	svc, _ := newPolicyTestService(&fakeNotificationPreferencesRepo{})

	// An announcement emailed to a user is not an admin alert.
	kept := svc.applyEmailPolicy(context.Background(), "ANNOUNCEMENT_PUBLISHED", []model.NotificationDeliveryRequest{emailTo("nurse@health.example")})
	if len(kept) != 1 {
		t.Fatalf("want the user email kept, got %v", channels(kept))
	}
}

func TestEmailPolicyHonoursEmailSwitchedOff(t *testing.T) {
	prefs := &fakeNotificationPreferencesRepo{disabled: map[string]bool{"nurse@health.example": true, testAdminEmail: true}}
	svc, _ := newPolicyTestService(prefs)

	kept := svc.applyEmailPolicy(context.Background(), "ANNOUNCEMENT_PUBLISHED", []model.NotificationDeliveryRequest{inApp(), emailTo("NURSE@health.example"), emailTo("doctor@health.example")})
	if len(kept) != 2 || recipientEmail(kept[1].Recipient) != "doctor@health.example" {
		t.Fatalf("want in-app and the doctor's email, got %+v", kept)
	}

	kept = svc.applyEmailPolicy(context.Background(), string(model.BackupFailed), []model.NotificationDeliveryRequest{emailTo(testAdminEmail)})
	if len(kept) != 0 {
		t.Fatalf("want the admin alert dropped when the admin switched email off, got %v", channels(kept))
	}
}

func TestEmailPolicyKeepsEmailWhenPreferenceLookupFails(t *testing.T) {
	svc, _ := newPolicyTestService(&fakeNotificationPreferencesRepo{err: errors.New("db down")})

	kept := svc.applyEmailPolicy(context.Background(), string(model.BackupFailed), []model.NotificationDeliveryRequest{emailTo(testAdminEmail)})
	if len(kept) != 1 {
		t.Fatalf("want the alert kept when the lookup fails, got %v", channels(kept))
	}
}

func TestNotifyQueuesNoEmailForStartup(t *testing.T) {
	svc, deliveries := newPolicyTestService(nil)

	svc.NotifySystemStartup(context.Background(), "1.0.0")
	svc.NotifySystemShutdown(context.Background(), "signal")

	if len(deliveries.created) != 1 || deliveries.created[0].Channel != string(model.NotificationChannelInApp) {
		t.Fatalf("want one in-app delivery for a restart, got %d deliveries", len(deliveries.created))
	}
}

func TestNotifyLoginFailedAlertsOncePerBurst(t *testing.T) {
	svc, deliveries := newPolicyTestService(nil)
	notifications := svc.notificationsRepo.(*fakeNotificationsRepo)

	for i := 0; i < repeatedLoginFailureThreshold+3; i++ {
		svc.NotifyLoginFailed(context.Background(), "portal", "10.0.0.9", "ua", errors.New("invalid_grant"))
	}
	// Another address stays below the threshold.
	svc.NotifyLoginFailed(context.Background(), "portal", "10.0.0.10", "ua", nil)

	if len(notifications.saved) != 1 {
		t.Fatalf("want one notification for the burst, got %d", len(notifications.saved))
	}
	if notifications.saved[0].Type != string(model.LoginFailedRepeated) {
		t.Fatalf("unexpected type %s", notifications.saved[0].Type)
	}

	var emails int
	for _, d := range deliveries.created {
		if d.Channel == string(model.NotificationChannelEmail) {
			emails++
		}
	}
	if emails != 1 {
		t.Fatalf("want one email for the burst, got %d", emails)
	}
}

func TestLoginFailureTrackerResetsAfterWindow(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	tracker := newLoginFailureTracker(3, 15*time.Minute)
	tracker.now = func() time.Time { return now }

	for i, want := range []bool{false, false, true, false} {
		if _, reached := tracker.Record("ip"); reached != want {
			t.Fatalf("failure %d: reached=%v, want %v", i+1, reached, want)
		}
	}

	now = now.Add(16 * time.Minute)
	if count, reached := tracker.Record("ip"); count != 1 || reached {
		t.Fatalf("after the window: count=%d reached=%v, want 1 false", count, reached)
	}
	if len(tracker.failures) != 1 {
		t.Fatalf("old entries should be pruned, have %d keys", len(tracker.failures))
	}
}

func TestUpdateNotificationPreferencesSavesEmail(t *testing.T) {
	prefs := &fakeNotificationPreferencesRepo{}
	svc, _ := newPolicyTestService(prefs)
	off := false

	if _, err := svc.UpdateNotificationPreferences(context.Background(), uuid.NewString(), UpdateNotificationPreferencesInput{
		Email:        " Nurse@Health.Example ",
		EmailEnabled: &off,
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(prefs.upserted) != 1 || prefs.upserted[0].Email != "nurse@health.example" || prefs.upserted[0].EmailEnabled {
		t.Fatalf("unexpected upsert %+v", prefs.upserted)
	}
}

func TestAuditDoesNotNotifyForRefreshOrSignInFailures(t *testing.T) {
	audit := &AuditService{}
	for _, action := range []string{"auth.refresh_failed", "auth.login"} {
		if n := audit.auditNotificationFromAction(uuid.NullUUID{}, action, map[string]interface{}{"success": false}); n != nil {
			t.Fatalf("%s: want no notification, got %s", action, n.Type)
		}
	}
}
