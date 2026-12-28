package rbac

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/moh-sso-dashboard/internal/keycloak"
)

func (r *applicationsRepository) ListGroupsForUser(_ context.Context, userID, _, _ string) ([]Group, error) {
	var out []Group
	for _, group := range r.groups {
		for _, member := range r.members[group.ID] {
			if member.UserID == userID {
				out = append(out, group)
			}
		}
	}
	return out, nil
}

func applicationUsersFixture() (*Service, *roleMembers) {
	clims := application("clims", "CLIMS", true, "clims_access")
	clims.Roles = []SystemRole{
		{Name: "clims_access", Enabled: true},
		{Name: "Clims_Lab", Enabled: true},
		{Name: "clims_retired", Enabled: false},
		{Name: "clims_sync", Enabled: true, ServiceOnly: true},
	}
	repo := &applicationsRepository{
		systems: []SystemDetail{clims, application("dhis2", "DHIS2", true, "dhis_access"), application("retired", "Retired", false, "retired_access")},
		groups: []Group{
			{ID: "g-lab", Enabled: true, SystemRoles: []GroupSystemRole{{ClientID: "clims", RoleName: "clims_lab"}}},
			{ID: "g-access", Enabled: true, SystemRoles: []GroupSystemRole{{ClientID: "clims", RoleName: "clims_access"}}},
			{ID: "g-off", Enabled: false, SystemRoles: []GroupSystemRole{{ClientID: "clims", RoleName: "clims_access"}, {ClientID: "dhis2", RoleName: "dhis_access"}}},
		},
		members: map[string][]GroupMember{"g-lab": {{UserID: "lab-group"}}, "g-access": {{UserID: "grace"}}, "g-off": {{UserID: "off"}}},
	}
	members := &roleMembers{
		holders: map[string][]string{"clims/clims_access": {"sarah", "joseph"}, "clims/Clims_Lab": {"joseph"}, "dhis2/dhis_access": {"sarah"}},
		missing: map[string]error{},
	}
	service := NewService(repo)
	service.SetKeycloakClientRoles(members)
	return service, members
}

func TestListApplicationUserIDs(t *testing.T) {
	service, members := applicationUsersFixture()
	ctx := context.Background()
	got, err := service.ListApplicationUserIDs(ctx, "clims", nil)
	if err != nil || !reflect.DeepEqual(got, []string{"grace", "joseph", "sarah"}) {
		t.Fatalf("everyone: %v %v", got, err)
	}
	// Roles are matched without regard to case and looked up as Keycloak spells them.
	got, err = service.ListApplicationUserIDs(ctx, "clims", []string{"CLIMS_LAB"})
	if err != nil || !reflect.DeepEqual(got, []string{"joseph", "lab-group"}) {
		t.Fatalf("lab: %v %v", got, err)
	}
	for _, role := range []string{"clims_retired", "clims_sync", "dhis_access", "nobody"} {
		if _, err := service.ListApplicationUserIDs(ctx, "clims", []string{role}); !errors.Is(err, ErrUnknownApplicationRole) {
			t.Errorf("%s: %v", role, err)
		}
	}
	members.missing["clims/clims_access"] = keycloak.ErrRoleNotFound
	if got, err := service.ListApplicationUserIDs(ctx, "clims", nil); err != nil || !reflect.DeepEqual(got, []string{"grace"}) {
		t.Fatalf("role missing in Keycloak: %v %v", got, err)
	}
	members.err = errors.New("keycloak down")
	if _, err := service.ListApplicationUserIDs(ctx, "clims", nil); err == nil {
		t.Fatal("a Keycloak failure must not return a partial list")
	}
}

func TestApplicationsForUser(t *testing.T) {
	service, _ := applicationUsersFixture()
	ctx := context.Background()
	got, err := service.ApplicationsForUser(ctx, "sarah", map[string][]string{"clims": {"CLIMS_ACCESS"}, "dhis2": {"dhis_access"}, "retired": {"retired_access"}})
	if err != nil || !reflect.DeepEqual(got, []string{"clims", "dhis2"}) {
		t.Fatalf("direct: %v %v", got, err)
	}
	if got, _ := service.ApplicationsForUser(ctx, "grace", nil); !reflect.DeepEqual(got, []string{"clims"}) {
		t.Fatalf("group: %v", got)
	}
	// A lab role alone does not open CLIMS; a disabled group grants nothing.
	for _, user := range []string{"lab-group", "off"} {
		if got, _ := service.ApplicationsForUser(ctx, user, nil); len(got) != 0 {
			t.Errorf("%s: %v", user, got)
		}
	}
}
