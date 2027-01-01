package service

import (
	"strings"
	"time"

	"github.com/moh-sso-dashboard/internal/model"
	"github.com/moh-sso-dashboard/internal/quiethours"
)

// quietHoursNow is the clock quiet hours are checked against; tests replace it.
var quietHoursNow = time.Now

// eastAfricaTime is used when the configured zone is unknown.
var eastAfricaTime = quiethours.EastAfrica

// notificationLocation is the zone people's quiet hours are read in.
func (s *notificationsService) notificationLocation() *time.Location {
	if s != nil && s.cfg != nil {
		return quiethours.Location(s.cfg.Notification.Timezone)
	}
	return quiethours.Location("")
}

// applyQuietHours holds emails to people inside their quiet hours until the
// quiet hours end, by scheduling the delivery for then. Critical alerts are
// sent straight away, as are deliveries the sender already scheduled.
func (s *notificationsService) applyQuietHours(
	severity string,
	deliveries []model.NotificationDeliveryRequest,
	prefs emailPreferences,
) []model.NotificationDeliveryRequest {
	if len(prefs) == 0 || strings.EqualFold(strings.TrimSpace(severity), "critical") {
		return deliveries
	}

	now := quietHoursNow().In(s.notificationLocation())
	for i := range deliveries {
		delivery := &deliveries[i]
		if delivery.Channel != model.NotificationChannelEmail || delivery.ScheduledAt != nil {
			continue
		}
		setting, ok := prefs.lookup(recipientEmail(delivery.Recipient))
		if !ok {
			continue
		}
		if until, quiet := quietHoursEnd(now, setting.QuietHoursStart, setting.QuietHoursEnd); quiet {
			delivery.ScheduledAt = &until
		}
	}
	return deliveries
}

// quietHoursEnd reports whether now is inside the quiet hours and when they
// end (see quiethours.End).
func quietHoursEnd(now time.Time, start, end string) (time.Time, bool) {
	return quiethours.End(now, start, end)
}
