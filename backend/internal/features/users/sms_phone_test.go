package users

import (
	"context"
	"testing"

	"github.com/google/uuid"

	models "github.com/moh-sso-dashboard/internal/model"
	sharedservice "github.com/moh-sso-dashboard/internal/service"
)

// smsSettings stands in for the notifications service: it holds one
// person's SMS settings and records phone updates.
type smsSettings struct {
	sharedservice.NotificationsService
	prefs   sharedservice.NotificationPreferences
	updates []string
}

func (n *smsSettings) Notify(_ context.Context, notification models.Notification) (*models.Notification, error) {
	return &notification, nil
}

func (n *smsSettings) GetNotificationPreferences(context.Context, string) (sharedservice.NotificationPreferences, error) {
	return n.prefs, nil
}

func (n *smsSettings) UpdateNotificationPreferences(_ context.Context, _ string, in sharedservice.UpdateNotificationPreferencesInput) (sharedservice.NotificationPreferences, error) {
	n.updates = append(n.updates, *in.PhoneNumber)
	n.prefs.PhoneNumber = *in.PhoneNumber
	return n.prefs, nil
}

func TestCreateUserCopiesPhoneIntoSMSSettings(t *testing.T) {
	sms := &smsSettings{prefs: sharedservice.NotificationPreferences{EmailEnabled: true}}
	service := NewService(&profileRepository{}, sms)
	if _, _, err := service.CreateUserAndInvite(context.Background(), CreateUserRequest{
		Username: "ada", Email: "ada@example.org", PhoneNumber: "0772 123 456",
	}, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if len(sms.updates) != 1 || sms.updates[0] != "+256772123456" {
		t.Fatalf("SMS updates = %v", sms.updates)
	}

	sms.updates = nil
	if _, _, err := service.CreateUserAndInvite(context.Background(), CreateUserRequest{Username: "bob", Email: "bob@example.org"}, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if len(sms.updates) != 0 {
		t.Fatalf("no phone, yet SMS updates = %v", sms.updates)
	}
}

func TestUpdateUserSyncsSMSPhoneOnlyWhenThePersonHasNotChosenTheirOwn(t *testing.T) {
	update := func(smsPhone string, smsOn bool, accountPhone, newPhone string) []string {
		sms := &smsSettings{prefs: sharedservice.NotificationPreferences{PhoneNumber: smsPhone, SMSEnabled: smsOn}}
		repo := &profileRepository{stored: models.User{Username: "ada", Email: "ada@example.org", PhoneNumber: accountPhone}}
		service := NewService(repo, sms)
		if _, _, err := service.UpdateUserAndInvite(context.Background(), UpdateUserRequest{ID: uuid.NewString(), PhoneNumber: &newPhone}, uuid.New()); err != nil {
			t.Fatal(err)
		}
		return sms.updates
	}
	const old, next, own = "+256772000001", "+256772000002", "+256700999999"

	if got := update(old, true, old, next); len(got) != 1 || got[0] != next {
		t.Fatalf("SMS number followed the account: %v", got)
	}
	if got := update("", false, old, next); len(got) != 1 || got[0] != next {
		t.Fatalf("empty SMS number filled: %v", got)
	}
	if got := update(own, true, old, next); len(got) != 0 {
		t.Fatalf("person's own SMS number overwritten: %v", got)
	}
	if got := update(old, false, old, ""); len(got) != 1 || got[0] != "" {
		t.Fatalf("SMS number cleared with the account's: %v", got)
	}
	if got := update(old, true, old, ""); len(got) != 0 {
		t.Fatalf("SMS left on without a number: %v", got)
	}
	if got := update(next, true, old, next); len(got) != 0 {
		t.Fatalf("unchanged number rewritten: %v", got)
	}
}
