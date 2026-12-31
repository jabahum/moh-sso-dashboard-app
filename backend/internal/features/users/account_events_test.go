package users

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/keycloak"
	models "github.com/moh-sso-dashboard/internal/model"
)

type recordingAccountEvents struct {
	applications []string
	// deletedFirst is set when applications were read after the delete.
	repo   *deletingRepository
	events []string
}

func (h *recordingAccountEvents) ApplicationsForUser(_ context.Context, userID string) []string {
	if h.repo != nil && len(h.repo.deleted) > 0 {
		h.events = append(h.events, "read-after-delete")
	}
	return h.applications
}

func (h *recordingAccountEvents) AccountChanged(_ context.Context, event, userID string, applications []string) {
	h.events = append(h.events, event+" "+userID+" "+strings.Join(applications, ","))
}

func (h *recordingAccountEvents) ClientAccessChanged(_ context.Context, userID, clientID string, added, removed []string) {
	h.events = append(h.events, AccountEventAccessChanged+" "+userID+" "+clientID+" +"+strings.Join(added, ",")+" -"+strings.Join(removed, ","))
}

func TestAccountChangesBecomePortalEvents(t *testing.T) {
	ctx := context.Background()
	user, admin := uuid.New(), uuid.New()
	repo := &deletingRepository{statusRepository: statusRepository{user: models.User{ID: user.String(), Enabled: true}}}
	hook := &recordingAccountEvents{applications: []string{"clims", "dhis2"}, repo: repo}
	service := NewService(repo, nil)
	service.SetAccountEventHook(hook)

	if _, err := service.SetUserEnabledAndInvite(ctx, user, false, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetUserEnabledAndInvite(ctx, user, false, admin); err != nil { // no change, no event
		t.Fatal(err)
	}
	if _, err := service.SetUserEnabledAndInvite(ctx, user, true, admin); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteUser(ctx, user, admin); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"user.disabled " + user.String() + " clims,dhis2",
		"user.enabled " + user.String() + " clims,dhis2",
		"user.deleted " + user.String() + " clims,dhis2",
	}
	if strings.Join(hook.events, "|") != strings.Join(want, "|") {
		t.Fatalf("events:\n%s", strings.Join(hook.events, "\n"))
	}

	// A person who uses no application produces no account event.
	hook.events, hook.applications, hook.repo = nil, nil, nil
	repo.user.Enabled = true
	if _, err := service.SetUserEnabledAndInvite(ctx, user, false, admin); err != nil || len(hook.events) != 0 {
		t.Fatalf("no applications: %v %v", hook.events, err)
	}
}

func TestRoleChangesBecomeAccessChangedEvents(t *testing.T) {
	ctx := context.Background()
	user, admin := uuid.New(), uuid.New()
	repo := &clientRoleRepository{current: []keycloak.ClientRoleRep{{Name: "clims_access"}, {Name: "clims_viewer"}}}
	hook := &recordingAccountEvents{}
	service := NewService(repo, nil)
	service.SetAccountEventHook(hook)
	if err := service.UpdateUserClientRoles(ctx, user, "clims", "", []string{"clims_viewer", "clims_editor"}, admin); err != nil {
		t.Fatal(err)
	}
	if err := service.RemoveUserClientRoles(ctx, user, "poesgo", "", []string{"poesgo_access"}, admin); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(hook.events, "|")
	for _, want := range []string{
		"user.access_changed " + user.String() + " clims +clims_editor -",
		"user.access_changed " + user.String() + " clims + -clims_access",
		"user.access_changed " + user.String() + " poesgo + -poesgo_access",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}
