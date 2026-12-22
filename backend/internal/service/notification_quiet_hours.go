package service

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/moh-sso-dashboard/internal/model"
)

// quietHoursNow is the clock quiet hours are checked against; tests replace it.
var quietHoursNow = time.Now

// eastAfricaTime is used when the configured zone is not in the system's
// timezone database (Uganda has no daylight saving).
var eastAfricaTime = time.FixedZone("EAT", 3*60*60)

// notificationLocation is the zone people's quiet hours are read in.
func (s *notificationsService) notificationLocation() *time.Location {
	name := "Africa/Kampala"
	if s != nil && s.cfg != nil && strings.TrimSpace(s.cfg.Notification.Timezone) != "" {
		name = strings.TrimSpace(s.cfg.Notification.Timezone)
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return eastAfricaTime
	}
	return location
}

// applyQuietHours holds emails to people inside their quiet hours until the
// quiet hours end, by scheduling the delivery for then. Critical alerts are
// sent straight away, as are deliveries the sender already scheduled.
func (s *notificationsService) applyQuietHours(
	ctx context.Context,
	severity string,
	deliveries []model.NotificationDeliveryRequest,
) []model.NotificationDeliveryRequest {
	if s.notificationPreferencesRepo == nil || strings.EqualFold(strings.TrimSpace(severity), "critical") {
		return deliveries
	}

	now := quietHoursNow().In(s.notificationLocation())
	for i := range deliveries {
		delivery := &deliveries[i]
		if delivery.Channel != model.NotificationChannelEmail || delivery.ScheduledAt != nil {
			continue
		}
		address := strings.TrimSpace(recipientEmail(delivery.Recipient))
		if address == "" {
			continue
		}
		start, end, err := s.notificationPreferencesRepo.QuietHoursFor(ctx, address)
		if err != nil {
			// Never lose an email because the preference lookup failed.
			log.Printf("notification quiet hours lookup failed: %v", err)
			continue
		}
		if until, quiet := quietHoursEnd(now, start, end); quiet {
			delivery.ScheduledAt = &until
		}
	}
	return deliveries
}

// quietHoursEnd reports whether now falls in the daily quiet hours from start
// to end ("HH:MM", in now's zone) and, if so, when they end. A window whose
// end is before its start runs overnight; equal or invalid times mean none.
func quietHoursEnd(now time.Time, start, end string) (time.Time, bool) {
	startMinute, okStart := minuteOfDay(start)
	endMinute, okEnd := minuteOfDay(end)
	if !okStart || !okEnd || startMinute == endMinute {
		return time.Time{}, false
	}

	minute := now.Hour()*60 + now.Minute()
	var quiet bool
	if startMinute < endMinute {
		quiet = minute >= startMinute && minute < endMinute
	} else {
		quiet = minute >= startMinute || minute < endMinute
	}
	if !quiet {
		return time.Time{}, false
	}

	until := time.Date(now.Year(), now.Month(), now.Day(), endMinute/60, endMinute%60, 0, 0, now.Location())
	if !until.After(now) {
		until = until.AddDate(0, 0, 1)
	}
	return until, true
}

func minuteOfDay(value string) (int, bool) {
	hours, minutes, ok := strings.Cut(strings.TrimSpace(value), ":")
	if !ok {
		return 0, false
	}
	h, errH := strconv.Atoi(hours)
	m, errM := strconv.Atoi(minutes)
	if errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}
