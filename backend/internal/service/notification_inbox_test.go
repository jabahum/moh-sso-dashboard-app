package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/config"
	"github.com/moh-sso-dashboard/internal/model"
)

func newInboxTestService() (*notificationsService, *fakeNotificationsRepo) {
	repo := &fakeNotificationsRepo{visible: map[uuid.UUID]bool{}}
	svc := NewNotificationsService(&config.Config{}, repo, &fakeNotificationDeliveryRepo{}, nil, nil)
	return svc.(*notificationsService), repo
}

func TestNotifySetsAudience(t *testing.T) {
	cases := []struct {
		name string
		in   model.Notification
		want string
	}{
		{"role", model.Notification{TargetRole: "admin"}, "role:admin"},
		{"no role goes to admins", model.Notification{}, "role:admin"},
		{"about a person, still for admins", model.Notification{TargetRole: "admin", UserID: "u-1"}, "role:admin"},
		{"one person", model.Notification{TargetRole: "admin", UserID: "u-1", Audience: "user:u-1"}, "user:u-1"},
		{"explicit audience wins", model.Notification{TargetRole: "admin", UserID: "u-1", Audience: " permission:documents:write "}, "permission:documents:write"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := newInboxTestService()
			tc.in.Type, tc.in.Title, tc.in.Message = "TEST", "t", "m"
			if _, err := svc.Notify(context.Background(), tc.in); err != nil {
				t.Fatalf("notify: %v", err)
			}
			if got := repo.saved[len(repo.saved)-1].Audience; got != tc.want {
				t.Fatalf("audience = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNotifyRejectsUnknownAudience(t *testing.T) {
	svc, repo := newInboxTestService()
	for _, audience := range []string{"everyone", "user:", "group:x", "role:two words"} {
		_, err := svc.Notify(context.Background(), model.Notification{Type: "TEST", Title: "t", Message: "m", Audience: audience})
		if !errors.Is(err, ErrInvalidNotificationAudience) {
			t.Fatalf("audience %q: err = %v, want ErrInvalidNotificationAudience", audience, err)
		}
	}
	if len(repo.saved) != 0 {
		t.Fatalf("saved %d notifications with a bad audience", len(repo.saved))
	}
}

func TestInboxNeedsAViewer(t *testing.T) {
	svc, _ := newInboxTestService()
	if _, err := svc.ListInbox(context.Background(), model.NotificationViewer{}, false, 10, 0); err == nil {
		t.Fatal("listing without a user should fail")
	}
	if _, err := svc.CountInbox(context.Background(), model.NotificationViewer{UserID: "u"}, true); err == nil {
		t.Fatal("counting without audiences should fail")
	}
}

func TestListInboxClampsPaging(t *testing.T) {
	svc, repo := newInboxTestService()
	viewer := model.NotificationViewer{UserID: "u-1", Audiences: []string{"user:u-1"}}
	if _, err := svc.ListInbox(context.Background(), viewer, true, 5000, -3); err != nil {
		t.Fatal(err)
	}
	if repo.lastLimit != inboxMaxLimit || repo.lastOffset != 0 || !repo.lastUnread {
		t.Fatalf("limit=%d offset=%d unread=%v", repo.lastLimit, repo.lastOffset, repo.lastUnread)
	}
	if _, err := svc.ListInbox(context.Background(), viewer, false, 0, 0); err != nil {
		t.Fatal(err)
	}
	if repo.lastLimit != inboxDefaultLimit {
		t.Fatalf("default limit = %d", repo.lastLimit)
	}
}

func TestInboxItemsOutsideTheFeedAreNotFound(t *testing.T) {
	svc, repo := newInboxTestService()
	viewer := model.NotificationViewer{UserID: "u-1", Audiences: []string{"user:u-1"}}
	mine, theirs := uuid.New(), uuid.New()
	repo.visible[mine] = true

	if _, err := svc.GetInboxNotification(context.Background(), viewer, mine.String()); err != nil {
		t.Fatalf("own notification: %v", err)
	}
	for name, call := range map[string]func(string) error{
		"get": func(id string) error {
			_, err := svc.GetInboxNotification(context.Background(), viewer, id)
			return err
		},
		"read":    func(id string) error { return svc.MarkInboxRead(context.Background(), viewer, id) },
		"dismiss": func(id string) error { return svc.DismissInboxNotification(context.Background(), viewer, id) },
	} {
		if err := call(theirs.String()); !errors.Is(err, ErrNotificationNotFound) {
			t.Fatalf("%s someone else's: err = %v", name, err)
		}
		if err := call("not-a-uuid"); !errors.Is(err, ErrNotificationNotFound) {
			t.Fatalf("%s bad id: err = %v", name, err)
		}
	}
	if err := svc.MarkInboxRead(context.Background(), viewer, mine.String()); err != nil {
		t.Fatalf("read own: %v", err)
	}
	if err := svc.DismissInboxNotification(context.Background(), viewer, mine.String()); err != nil {
		t.Fatalf("dismiss own: %v", err)
	}
}
