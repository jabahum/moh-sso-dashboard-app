package service

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/moh-sso-dashboard/internal/model"
)

// adminAlertEmailTypes lists the notification types emailed to the system
// admin address by default: each one needs someone to act. Every other admin
// alert stays in the portal as an in-app notification only. Admins can change
// this per type in Admin -> Notifications -> Rules (see notification_rules.go).
var adminAlertEmailTypes = map[string]bool{
	string(model.AccountRequested):                 true,
	string(model.BackupFailed):                     true,
	string(model.ClientDeleted):                    true,
	string(model.ClientSecretRotated):              true,
	string(model.AccountLocked):                    true,
	string(model.SuspiciousLogin):                  true,
	string(model.LoginFailedRepeated):              true,
	string(model.IdentitySyncRevocationIncomplete): true,
	string(model.ImportFailed):                     true,
	string(model.PolicyViolation):                  true,
	"SURVEILLANCE_ALERT_IMPORT_FAILED":             true,
}

// IsAdminAlertEmailType reports whether a notification of this type is
// emailed to the system admin address by default.
func IsAdminAlertEmailType(notificationType string) bool {
	return adminAlertEmailTypes[strings.ToUpper(strings.TrimSpace(notificationType))]
}

// applyEmailPolicy drops email deliveries that should not be sent:
//   - admin alerts (addressed to the system admin address) that the type's
//     rule does not email: built in, or set by an admin;
//   - any email whose address belongs to a user who switched email off in
//     their notification preferences.
//
// Other channels pass through unchanged.
func (s *notificationsService) applyEmailPolicy(
	ctx context.Context,
	notificationType string,
	deliveries []model.NotificationDeliveryRequest,
) []model.NotificationDeliveryRequest {
	if len(deliveries) == 0 {
		return deliveries
	}

	adminEmail := strings.ToLower(strings.TrimSpace(s.systemAdminEmail()))
	kept := make([]model.NotificationDeliveryRequest, 0, len(deliveries))

	for _, delivery := range deliveries {
		if delivery.Channel != model.NotificationChannelEmail {
			kept = append(kept, delivery)
			continue
		}

		address := strings.ToLower(strings.TrimSpace(recipientEmail(delivery.Recipient)))

		if address != "" && address == adminEmail && !s.adminEmailAllowed(ctx, notificationType) {
			continue
		}

		if address != "" && s.emailOptedOut(ctx, address) {
			log.Printf("notification email skipped: recipient switched email off (type=%s)", notificationType)
			continue
		}

		kept = append(kept, delivery)
	}

	return kept
}

func (s *notificationsService) emailOptedOut(ctx context.Context, address string) bool {
	if s.notificationPreferencesRepo == nil {
		return false
	}

	optedOut, err := s.notificationPreferencesRepo.EmailDisabledFor(ctx, address)
	if err != nil {
		// Never lose an alert because the preference lookup failed.
		log.Printf("notification email preference lookup failed: %v", err)
		return false
	}

	return optedOut
}

func recipientEmail(recipient map[string]any) string {
	if recipient == nil {
		return ""
	}

	value, _ := recipient["email"].(string)
	return value
}

const (
	repeatedLoginFailureThreshold = 5
	repeatedLoginFailureWindow    = 15 * time.Minute
)

// loginFailureTracker counts failed sign-ins per source address in a sliding
// window. It reports true once, when a source reaches the threshold, so a
// burst of failures produces one notification. Counts live in this process.
type loginFailureTracker struct {
	mu        sync.Mutex
	threshold int
	window    time.Duration
	now       func() time.Time
	failures  map[string][]time.Time
}

func newLoginFailureTracker(threshold int, window time.Duration) *loginFailureTracker {
	return &loginFailureTracker{
		threshold: threshold,
		window:    window,
		now:       time.Now,
		failures:  map[string][]time.Time{},
	}
}

// Record adds one failure for key and returns the number of failures in the
// window and whether this failure is the one that reached the threshold.
func (t *loginFailureTracker) Record(key string) (int, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := t.now()
	cutoff := now.Add(-t.window)

	for k, times := range t.failures {
		t.failures[k] = pruneBefore(times, cutoff)
		if len(t.failures[k]) == 0 {
			delete(t.failures, k)
		}
	}

	t.failures[key] = append(t.failures[key], now)
	count := len(t.failures[key])

	return count, count == t.threshold
}

func pruneBefore(times []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(times) && !times[i].After(cutoff) {
		i++
	}
	return times[i:]
}
