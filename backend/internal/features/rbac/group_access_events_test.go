package rbac

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/keycloak"
)

type recordingGroupAccess struct{ changes []string }

func (r *recordingGroupAccess) GroupAccessChanged(_ context.Context, c GroupAccessChange) {
	r.changes = append(r.changes, fmt.Sprintf("%s %s %v +%v -%v", c.GroupID, c.ClientID, c.UserIDs, c.Added, c.Removed))
}

func TestGroupChangesReportAccessPerSystem(t *testing.T) {
	ctx := context.Background()
	repo := newTestRBACRepository()
	repo.group.Enabled = true
	repo.group.SystemRoles = []GroupSystemRole{
		{ClientID: "clims", RoleName: "lab_officer"}, {ClientID: "dhis2", RoleName: "viewer"}, {ClientID: "clims", RoleName: "approver"},
	}
	service := NewService(repo, &testUserLookup{})
	source := &testKeycloakGroupSource{members: []keycloak.KeycloakUser{{ID: "u1", Username: "a"}}}
	service.SetKeycloakGroupMembershipManager(source)
	hook := &recordingGroupAccess{}
	service.SetGroupAccessHook(hook)

	if _, err := service.AddGroupMember(ctx, "group-data", "u1", uuid.Nil); err != nil {
		t.Fatal(err)
	}
	source.members = []keycloak.KeycloakUser{}
	if _, err := service.RemoveGroupMember(ctx, "group-data", "u1", uuid.Nil); err != nil {
		t.Fatal(err)
	}
	id := repo.group.ID
	want := []string{
		id + " clims [u1] +[approver lab_officer] -[]",
		id + " dhis2 [u1] +[viewer] -[]",
		id + " clims [u1] +[] -[approver lab_officer]",
		id + " dhis2 [u1] +[] -[viewer]",
	}
	if !reflect.DeepEqual(hook.changes, want) {
		t.Fatalf("membership: %q", hook.changes)
	}

	hook.changes = nil
	repo.groupMembers = []GroupMember{{UserID: "u1"}, {UserID: " "}, {UserID: "u2"}}
	if err := service.AssignGroupSystemRole(ctx, "group-data", GroupSystemRoleInput{ClientID: "clims", RoleName: "Reporter"}); err != nil {
		t.Fatal(err)
	}
	if err := service.RemoveGroupSystemRole(ctx, "group-data", "clims", "reporter"); err != nil {
		t.Fatal(err)
	}
	want = []string{id + " clims [u1 u2] +[reporter] -[]", id + " clims [u1 u2] +[] -[reporter]"}
	if !reflect.DeepEqual(hook.changes, want) {
		t.Fatalf("roles: %q", hook.changes)
	}

	// A disabled group gives nothing, so changing it reports nothing.
	hook.changes = nil
	repo.group.Enabled = false
	if err := service.AssignGroupSystemRole(ctx, "group-data", GroupSystemRoleInput{ClientID: "clims", RoleName: "reporter"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddGroupMember(ctx, "group-data", "u1", uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if len(hook.changes) != 0 {
		t.Fatalf("disabled group: %q", hook.changes)
	}
}
