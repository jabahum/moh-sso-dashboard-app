package service

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/moh-sso-dashboard/internal/model"
	notificationPreferencesRepository "github.com/moh-sso-dashboard/internal/repository/notification_preferences"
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

// emailPreferences are the saved email settings of the people a notification
// emails, keyed by lower-case address (see emailPreferencesFor).
type emailPreferences map[string]notificationPreferencesRepository.EmailSettings

// emailPreferencesFor reads, in one query, the email settings of every address
// the deliveries email. A failed lookup returns none, so no email is lost or
// held because of it.
func (s *notificationsService) emailPreferencesFor(
	ctx context.Context,
	deliveries []model.NotificationDeliveryRequest,
) emailPreferences {
	if s.notificationPreferencesRepo == nil {
		return nil
	}
	addresses := make([]string, 0, len(deliveries))
	for _, delivery := range deliveries {
		if delivery.Channel != model.NotificationChannelEmail {
			continue
		}
		if address := strings.TrimSpace(recipientEmail(delivery.Recipient)); address != "" {
			addresses = append(addresses, address)
		}
	}
	if len(addresses) == 0 {
		return nil
	}
	settings, err := s.notificationPreferencesRepo.EmailSettingsFor(ctx, addresses)
	if err != nil {
		log.Printf("notification email preference lookup failed: %v", err)
		return nil
	}
	return settings
}

// lookup returns the settings saved for an address, if any.
func (p emailPreferences) lookup(address string) (notificationPreferencesRepository.EmailSettings, bool) {
	setting, ok := p[strings.ToLower(strings.TrimSpace(address))]
	return setting, ok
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
	prefs emailPreferences,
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

		if setting, ok := prefs.lookup(address); ok && !setting.EmailEnabled {
			log.Printf("notification email skipped: recipient switched email off (type=%s)", notificationType)
			continue
		}

		kept = append(kept, delivery)
	}

	return kept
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

	loginFailureKeyPrefix = "notifications:login-failures:"
	// loginFailureSweepEvery is how often the in-process tracker drops
	// sources whose failures have all left the window.
	loginFailureSweepEvery = time.Minute
)

// recordLoginFailure counts one failed sign-in from key and reports the
// count and whether this failure is the one that reached the threshold.
//
// With a shared counter (Redis) every backend process adds to the same
// count, and the atomic increment means exactly one of them sees the count
// reach the threshold, so admins are alerted once however many processes
// run. The count starts with a source's first failure and lasts one window.
// When the shared counter cannot be reached, this process counts on its own.
func (s *notificationsService) recordLoginFailure(ctx context.Context, key string) (int, bool) {
	if s.counter != nil {
		count, err := s.counter.Incr(ctx, loginFailureKeyPrefix+key, repeatedLoginFailureWindow)
		if err == nil {
			return int(count), count == repeatedLoginFailureThreshold
		}
		log.Printf("sign-in failure counter unavailable; counting in this process: %v", err)
	}
	return s.loginFailures.Record(key)
}

// loginFailureTracker counts failed sign-ins per source address in a sliding
// window, in this process only: it is used when there is no shared counter.
// It reports true once, when a source reaches the threshold, so a burst of
// failures produces one notification.
type loginFailureTracker struct {
	mu        sync.Mutex
	threshold int
	window    time.Duration
	now       func() time.Time
	failures  map[string][]time.Time
	lastSwept time.Time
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

	// Only this key is pruned on every failure; other sources are swept now
	// and then, so the map does not grow without end.
	if now.Sub(t.lastSwept) >= loginFailureSweepEvery {
		for k, times := range t.failures {
			if len(times) == 0 || !times[len(times)-1].After(cutoff) {
				delete(t.failures, k)
			}
		}
		t.lastSwept = now
	}

	times := append(pruneBefore(t.failures[key], cutoff), now)
	t.failures[key] = times
	count := len(times)

	return count, count == t.threshold
}

func pruneBefore(times []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(times) && !times[i].After(cutoff) {
		i++
	}
	return times[i:]
}
