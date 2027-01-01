package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/moh-sso-dashboard/internal/model"
)

func TestQuietHoursEnd(t *testing.T) {
	at := func(hour, minute int) time.Time {
		return time.Date(2026, 12, 22, hour, minute, 0, 0, eastAfricaTime)
	}
	for _, tc := range []struct {
		name       string
		now        time.Time
		start, end string
		quiet      bool
		until      time.Time
	}{
		{"inside a daytime window", at(13, 0), "12:00", "14:00", true, at(14, 0)},
		{"at the start", at(12, 0), "12:00", "14:00", true, at(14, 0)},
		{"at the end", at(14, 0), "12:00", "14:00", false, time.Time{}},
		{"before a daytime window", at(9, 0), "12:00", "14:00", false, time.Time{}},
		{"overnight, before midnight", at(23, 30), "22:00", "07:00", true, at(7, 0).AddDate(0, 0, 1)},
		{"overnight, after midnight", at(5, 15), "22:00", "07:00", true, at(7, 0)},
		{"outside an overnight window", at(12, 0), "22:00", "07:00", false, time.Time{}},
		{"same start and end", at(12, 0), "12:00", "12:00", false, time.Time{}},
		{"not set", at(12, 0), "", "", false, time.Time{}},
		{"invalid", at(12, 0), "25:00", "07:00", false, time.Time{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			until, quiet := quietHoursEnd(tc.now, tc.start, tc.end)
			if quiet != tc.quiet || !until.Equal(tc.until) {
				t.Fatalf("got %v %v, want %v %v", quiet, until, tc.quiet, tc.until)
			}
		})
	}
}

func TestEmailsInQuietHoursWaitUntilTheyEnd(t *testing.T) {
	previous := quietHoursNow
	quietHoursNow = func() time.Time { return time.Date(2026, 12, 22, 20, 30, 0, 0, time.UTC) } // 23:30 in Kampala
	defer func() { quietHoursNow = previous }()

	prefs := &fakeNotificationPreferencesRepo{quiet: map[string][2]string{"nurse@health.example": {"22:00", "07:00"}}}
	svc, deliveries := newPolicyTestService(prefs)

	_, err := svc.Notify(context.Background(), model.Notification{
		Type: "ANNOUNCEMENT_PUBLISHED", Title: "News", Message: "m", Severity: "info",
		Deliveries: []model.NotificationDeliveryRequest{inApp(), emailTo("NURSE@health.example"), emailTo("doctor@health.example")},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 23, 4, 0, 0, 0, time.UTC) // 07:00 in Kampala
	held := 0
	for _, delivery := range deliveries.created {
		if !delivery.ScheduledAt.Valid {
			continue
		}
		held++
		if delivery.Channel != string(model.NotificationChannelEmail) || !delivery.ScheduledAt.Time.Equal(want) {
			t.Fatalf("held %s until %v, want email until %v", delivery.Channel, delivery.ScheduledAt.Time, want)
		}
	}
	if held != 1 || len(deliveries.created) != 3 {
		t.Fatalf("want only the nurse's email held, got %d held of %d", held, len(deliveries.created))
	}
}

func TestCriticalAlertsIgnoreQuietHours(t *testing.T) {
	previous := quietHoursNow
	quietHoursNow = func() time.Time { return time.Date(2026, 12, 22, 20, 30, 0, 0, time.UTC) }
	defer func() { quietHoursNow = previous }()

	prefs := &fakeNotificationPreferencesRepo{quiet: map[string][2]string{"nurse@health.example": {"22:00", "07:00"}}}
	svc, _ := newPolicyTestService(prefs)
	deliveries := []model.NotificationDeliveryRequest{emailTo("nurse@health.example")}
	kept := svc.applyQuietHours("CRITICAL", deliveries, svc.emailPreferencesFor(context.Background(), deliveries))
	if kept[0].ScheduledAt != nil {
		t.Fatalf("a critical alert was held until %v", kept[0].ScheduledAt)
	}

	// A failed lookup sends the email rather than losing it.
	svc, _ = newPolicyTestService(&fakeNotificationPreferencesRepo{err: errors.New("db down")})
	deliveries = []model.NotificationDeliveryRequest{emailTo("nurse@health.example")}
	kept = svc.applyQuietHours("info", deliveries, svc.emailPreferencesFor(context.Background(), deliveries))
	if kept[0].ScheduledAt != nil {
		t.Fatal("held an email because the lookup failed")
	}
}

func TestPruneNotificationsDeletesInBatchesUntilDone(t *testing.T) {
	repo := &fakeNotificationsRepo{pruneBatches: []int64{notificationPruneBatch, notificationPruneBatch, 3}}
	svc := NewNotificationsService(nil, repo, &fakeNotificationDeliveryRepo{}, nil, nil).(*notificationsService)
	cutoff := time.Date(2026, 9, 23, 0, 0, 0, 0, time.UTC)

	deleted, err := svc.PruneNotifications(context.Background(), cutoff)
	if err != nil || deleted != 2*notificationPruneBatch+3 {
		t.Fatalf("deleted %d, err %v", deleted, err)
	}
	if len(repo.pruneCalls) != 3 || !repo.pruneCalls[0].Equal(cutoff) {
		t.Fatalf("calls: %v", repo.pruneCalls)
	}
}

func TestNotificationRetentionIsOffWithoutAPeriod(t *testing.T) {
	repo := &fakeNotificationsRepo{}
	svc := NewNotificationsService(nil, repo, &fakeNotificationDeliveryRepo{}, nil, nil).(*notificationsService)
	svc.RunNotificationRetention(context.Background(), 0, time.Hour, nil)
	if len(repo.pruneCalls) != 0 {
		t.Fatal("deleted notifications with retention off")
	}
}
