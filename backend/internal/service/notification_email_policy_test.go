package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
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
	lookups  [][]string
}

func (f *fakeNotificationPreferencesRepo) GetByUserID(context.Context, string) (notificationPreferencesRepository.NotificationPreference, error) {
	return notificationPreferencesRepository.NotificationPreference{}, sql.ErrNoRows
}

func (f *fakeNotificationPreferencesRepo) Upsert(_ context.Context, arg notificationPreferencesRepository.UpsertNotificationPreferencesParams) (notificationPreferencesRepository.NotificationPreference, error) {
	f.upserted = append(f.upserted, arg)
	return notificationPreferencesRepository.NotificationPreference{UserID: arg.UserID, EmailEnabled: arg.EmailEnabled}, nil
}

func (f *fakeNotificationPreferencesRepo) EmailSettingsFor(_ context.Context, emails []string) (map[string]notificationPreferencesRepository.EmailSettings, error) {
	f.lookups = append(f.lookups, emails)
	if f.err != nil {
		return nil, f.err
	}
	out := map[string]notificationPreferencesRepository.EmailSettings{}
	for _, email := range emails {
		email = strings.ToLower(email)
		disabled, hasDisabled := f.disabled[email]
		window, hasQuiet := f.quiet[email]
		if !hasDisabled && !hasQuiet {
			continue
		}
		out[email] = notificationPreferencesRepository.EmailSettings{EmailEnabled: !disabled, QuietHoursStart: window[0], QuietHoursEnd: window[1]}
	}
	return out, nil
}

// applyPolicy runs the email policy as Notify does, after one preference lookup.
func applyPolicy(svc *notificationsService, notificationType string, deliveries []model.NotificationDeliveryRequest) []model.NotificationDeliveryRequest {
	ctx := context.Background()
	return svc.applyEmailPolicy(ctx, notificationType, deliveries, svc.emailPreferencesFor(ctx, deliveries))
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
		kept := applyPolicy(svc, routine, []model.NotificationDeliveryRequest{inApp(), emailTo("Alerts@Health.Example")})
		if got := channels(kept); len(got) != 1 || got[0] != string(model.NotificationChannelInApp) {
			t.Fatalf("%s: want only the in-app delivery, got %v", routine, got)
		}
	}
}

func TestEmailPolicyKeepsActionableAdminAlerts(t *testing.T) {
	svc, _ := newPolicyTestService(nil)

	for _, actionable := range []string{string(model.AccountRequested), string(model.BackupFailed), string(model.ClientDeleted), string(model.LoginFailedRepeated), "SURVEILLANCE_ALERT_IMPORT_FAILED"} {
		kept := applyPolicy(svc, actionable, []model.NotificationDeliveryRequest{inApp(), emailTo(testAdminEmail)})
		if len(kept) != 2 {
			t.Fatalf("%s: want in-app and email, got %v", actionable, channels(kept))
		}
	}
}

func TestEmailPolicyKeepsEmailsToOtherPeople(t *testing.T) {
	svc, _ := newPolicyTestService(&fakeNotificationPreferencesRepo{})

	// An announcement emailed to a user is not an admin alert.
	kept := applyPolicy(svc, "ANNOUNCEMENT_PUBLISHED", []model.NotificationDeliveryRequest{emailTo("nurse@health.example")})
	if len(kept) != 1 {
		t.Fatalf("want the user email kept, got %v", channels(kept))
	}
}

func TestEmailPolicyHonoursEmailSwitchedOff(t *testing.T) {
	prefs := &fakeNotificationPreferencesRepo{disabled: map[string]bool{"nurse@health.example": true, testAdminEmail: true}}
	svc, _ := newPolicyTestService(prefs)

	kept := applyPolicy(svc, "ANNOUNCEMENT_PUBLISHED", []model.NotificationDeliveryRequest{inApp(), emailTo("NURSE@health.example"), emailTo("doctor@health.example")})
	if len(kept) != 2 || recipientEmail(kept[1].Recipient) != "doctor@health.example" {
		t.Fatalf("want in-app and the doctor's email, got %+v", kept)
	}

	kept = applyPolicy(svc, string(model.BackupFailed), []model.NotificationDeliveryRequest{emailTo(testAdminEmail)})
	if len(kept) != 0 {
		t.Fatalf("want the admin alert dropped when the admin switched email off, got %v", channels(kept))
	}
}

func TestEmailPolicyKeepsEmailWhenPreferenceLookupFails(t *testing.T) {
	svc, _ := newPolicyTestService(&fakeNotificationPreferencesRepo{err: errors.New("db down")})

	kept := applyPolicy(svc, string(model.BackupFailed), []model.NotificationDeliveryRequest{emailTo(testAdminEmail)})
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

func TestLoginFailureTrackerSweepsOtherSourcesOnlyNowAndThen(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	tracker := newLoginFailureTracker(3, 15*time.Minute)
	tracker.now = func() time.Time { return now }

	tracker.Record("old")
	now = now.Add(16 * time.Minute)
	tracker.Record("new")
	if _, ok := tracker.failures["old"]; ok {
		t.Fatal("a source whose failures all left the window is swept")
	}

	// Within the sweep interval only the recorded source is touched.
	tracker.Record("stale")
	now = now.Add(20 * time.Second)
	tracker.Record("new")
	if _, ok := tracker.failures["stale"]; !ok {
		t.Fatal("other sources wait for the next sweep")
	}
}

// fakeCounter stands in for the shared (Redis) counter: one count and one
// claim per key, shared by every service built on it.
type fakeCounter struct {
	mu     sync.Mutex
	counts map[string]int64
	claims map[string]bool
	err    error
}

func newFakeCounter() *fakeCounter {
	return &fakeCounter{counts: map[string]int64{}, claims: map[string]bool{}}
}

func (f *fakeCounter) Incr(_ context.Context, key string, _ time.Duration) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return 0, f.err
	}
	f.counts[key]++
	return f.counts[key], nil
}

func (f *fakeCounter) Claim(_ context.Context, key string, _ time.Duration) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return false, f.err
	}
	if f.claims[key] {
		return false, nil
	}
	f.claims[key] = true
	return true, nil
}

func TestLoginFailuresCountAcrossReplicas(t *testing.T) {
	counter := newFakeCounter()
	var replicas []*notificationsService
	for i := 0; i < 3; i++ {
		deliveries := &fakeNotificationDeliveryRepo{}
		cfg := &config.Config{}
		cfg.Notification.SystemAdminEmail = testAdminEmail
		svc := NewNotificationsService(cfg, &fakeNotificationsRepo{deliveries: deliveries}, deliveries, nil, counter)
		replicas = append(replicas, svc.(*notificationsService))
	}

	// Failures from one address land on different replicas. The shared count
	// reaches the threshold once, on whichever replica takes that failure.
	var wg sync.WaitGroup
	for i := 0; i < repeatedLoginFailureThreshold*2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			replicas[i%len(replicas)].NotifyLoginFailed(context.Background(), "portal", "10.0.0.9", "ua", nil)
		}(i)
	}
	wg.Wait()

	alerts := 0
	for _, replica := range replicas {
		alerts += len(replica.notificationsRepo.(*fakeNotificationsRepo).saved)
	}
	if alerts != 1 {
		t.Fatalf("want one alert across the replicas, got %d", alerts)
	}
	if got := counter.counts[loginFailureKeyPrefix+"10.0.0.9"]; got != int64(repeatedLoginFailureThreshold*2) {
		t.Fatalf("shared count %d, want %d", got, repeatedLoginFailureThreshold*2)
	}
}

func TestLoginFailuresFallBackToThisProcessWhenTheCounterFails(t *testing.T) {
	counter := newFakeCounter()
	counter.err = errors.New("redis down")
	deliveries := &fakeNotificationDeliveryRepo{}
	svc := NewNotificationsService(&config.Config{}, &fakeNotificationsRepo{deliveries: deliveries}, deliveries, nil, counter).(*notificationsService)

	for i := 0; i < repeatedLoginFailureThreshold; i++ {
		svc.NotifyLoginFailed(context.Background(), "portal", "10.0.0.9", "ua", nil)
	}
	if saved := len(svc.notificationsRepo.(*fakeNotificationsRepo).saved); saved != 1 {
		t.Fatalf("want the alert from the in-process count, got %d", saved)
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

func TestNotifyLooksUpEmailPreferencesOnce(t *testing.T) {
	previous := quietHoursNow
	quietHoursNow = func() time.Time { return time.Date(2026, 12, 22, 20, 30, 0, 0, time.UTC) } // 23:30 in Kampala
	defer func() { quietHoursNow = previous }()

	prefs := &fakeNotificationPreferencesRepo{
		disabled: map[string]bool{"doctor@health.example": true},
		quiet:    map[string][2]string{"nurse@health.example": {"22:00", "07:00"}},
	}
	svc, deliveries := newPolicyTestService(prefs)

	if _, err := svc.Notify(context.Background(), model.Notification{
		Type: "ANNOUNCEMENT_PUBLISHED", Title: "News", Message: "m", Severity: "info",
		Deliveries: []model.NotificationDeliveryRequest{
			inApp(), emailTo("nurse@health.example"), emailTo("Doctor@health.example"), emailTo("clerk@health.example"),
		},
	}); err != nil {
		t.Fatal(err)
	}
	if len(prefs.lookups) != 1 || len(prefs.lookups[0]) != 3 {
		t.Fatalf("want one lookup of the three addresses, got %v", prefs.lookups)
	}
	var held, emails int
	for _, d := range deliveries.created {
		if d.Channel != string(model.NotificationChannelEmail) {
			continue
		}
		emails++
		if d.ScheduledAt.Valid {
			held++
		}
	}
	if emails != 2 || held != 1 {
		t.Fatalf("want the doctor's email dropped and the nurse's held: %d emails, %d held", emails, held)
	}
}
