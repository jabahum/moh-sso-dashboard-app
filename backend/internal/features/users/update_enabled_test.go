package users

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/config"
	models "github.com/moh-sso-dashboard/internal/model"
)

// Disabling or enabling an account from the edit form tells the applications
// and administrators exactly as the enable/disable action does.
func TestEditingEnabledAnnouncesLikeTheToggle(t *testing.T) {
	ctx := context.Background()
	user, admin := uuid.New(), uuid.New()
	repo := &statusRepository{user: models.User{ID: user.String(), Username: "worker", Email: "worker@example.invalid", Enabled: true}}
	notes := &countingNotifications{}
	hook := &recordingAccountEvents{applications: []string{"clims"}}
	cfg := &config.Config{}
	cfg.Notification.SystemAdminEmail = "alerts@health.example"
	service := NewService(repo, notes, cfg)
	service.SetAccountEventHook(hook)
	off, on := false, true

	types := func() string {
		var out []string
		for _, n := range notes.sent {
			out = append(out, n.Type)
		}
		return strings.Join(out, ",")
	}
	step := func(name string, req UpdateUserRequest, wantEvents, wantTypes string) {
		t.Helper()
		hook.events, notes.sent = nil, nil
		req.ID = user.String()
		if _, err := service.UpdateUser(ctx, req, admin); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := strings.Join(hook.events, "|"); got != wantEvents {
			t.Fatalf("%s: events %q, want %q", name, got, wantEvents)
		}
		if got := types(); got != wantTypes {
			t.Fatalf("%s: notifications %q, want %q", name, got, wantTypes)
		}
	}

	step("disable only", UpdateUserRequest{Enabled: &off},
		"user.disabled "+user.String()+" clims", string(models.UserDisabled))
	if !emailed(notes.sent[0]) {
		t.Fatal("disabling from the edit form did not email the administrators")
	}
	step("profile edit, still disabled", UpdateUserRequest{Enabled: &off, FirstName: "Grace"},
		"", string(models.UserUpdated))
	step("enable and rename", UpdateUserRequest{Enabled: &on, FirstName: "Akello"},
		"user.enabled "+user.String()+" clims", string(models.UserEnabled)+","+string(models.UserUpdated))
}

func emailed(notification models.Notification) bool {
	for _, delivery := range notification.Deliveries {
		if delivery.Channel == models.NotificationChannelEmail {
			return true
		}
	}
	return false
}
