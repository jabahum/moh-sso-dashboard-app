package users

import (
	"context"
	"log"
	"strings"

	sharedservice "github.com/moh-sso-dashboard/internal/service"
)

// syncSMSPhone copies an account's phone number into the person's SMS
// notification settings, which is where SMS delivery reads it from.
//
// The person owns those settings, so a number they chose is never
// overwritten: the SMS number is only changed while it is empty or still the
// account's previous number. SMS stays on or off as it was, and changing the
// number resets its verification (the preferences store does that).
//
// This is best effort: the account change has already been saved, so a
// failure here is logged rather than returned.
func (s *Service) syncSMSPhone(ctx context.Context, userID, previous, next string) {
	if s == nil || s.notifications == nil || strings.TrimSpace(userID) == "" {
		return
	}
	previous, next = strings.TrimSpace(previous), strings.TrimSpace(next)
	if previous == next && next == "" {
		return
	}

	prefs, err := s.notifications.GetNotificationPreferences(ctx, userID)
	if err != nil {
		log.Printf("WARN: could not read SMS settings of user %s to copy their phone number: %v", userID, err)
		return
	}
	current := strings.TrimSpace(prefs.PhoneNumber)
	if current == next {
		return
	}
	if current != "" && current != previous {
		// The person set their own SMS number; leave it.
		return
	}
	if next == "" && prefs.SMSEnabled {
		// SMS needs a number while it is on; keep the one it has.
		return
	}

	if _, err := s.notifications.UpdateNotificationPreferences(ctx, userID, sharedservice.UpdateNotificationPreferencesInput{
		PhoneNumber: &next,
	}); err != nil {
		log.Printf("WARN: could not copy the phone number of user %s into their SMS settings: %v", userID, err)
	}
}
