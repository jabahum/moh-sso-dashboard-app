package rbac

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/keycloak"
)

type applicationsRepository struct {
	Repository
	systems []SystemDetail
	groups  []Group
	members map[string][]GroupMember
}

func (r *applicationsRepository) ListSystems(context.Context) ([]System, error) {
	systems := make([]System, 0, len(r.systems))
	for _, detail := range r.systems {
		systems = append(systems, detail.System)
	}
	return systems, nil
}

func (r *applicationsRepository) GetSystem(_ context.Context, clientID string) (SystemDetail, error) {
	for _, detail := range r.systems {
		if detail.ClientID == clientID {
			return detail, nil
		}
	}
	return SystemDetail{}, errors.New("not found")
}

func (r *applicationsRepository) ListWorkingAccessRoles(context.Context) (map[string][]string, error) {
	out := map[string][]string{}
	for _, detail := range r.systems {
		if !detail.Enabled {
			continue
		}
		disabled := map[string]bool{}
		for _, role := range detail.Roles {
			if !role.Enabled {
				disabled[role.Name] = true
			}
		}
		for _, role := range detail.AccessRoles {
			if !disabled[role] {
				out[detail.ClientID] = append(out[detail.ClientID], normalize(role))
			}
		}
	}
	return out, nil
}

func (r *applicationsRepository) ListGroups(context.Context) ([]Group, error) { return r.groups, nil }

func (r *applicationsRepository) ListGroupMembers(_ context.Context, groupID string) ([]GroupMember, error) {
	return r.members[groupID], nil
}

type roleMembers struct {
	fakeKeycloakRoles
	holders map[string][]string // "client/role" → user IDs
	missing map[string]error    // "client/role" → not-found error
	err     error
}

func (r *roleMembers) ClientRoleUserIDs(_ context.Context, clientID, role string) ([]string, error) {
	if r.err != nil {
		return nil, r.err
	}
	if err := r.missing[clientID+"/"+role]; err != nil {
		return nil, err
	}
	return r.holders[clientID+"/"+role], nil
}

func application(clientID, name string, enabled bool, accessRoles ...string) SystemDetail {
	return SystemDetail{System: System{ClientID: clientID, DisplayName: name, Enabled: enabled}, AccessRoles: accessRoles}
}

func TestListUserApplications(t *testing.T) {
	repo := &applicationsRepository{
		systems: []SystemDetail{
			application("clims", "CLIMS", true, "clims_access"),
			application("dhis2", "Data & Statistics", true, "dhis_access", "dhis_viewer"),
			application("retired", "Retired", false, "retired_access"),
			application("noroles", "No access roles", true),
		},
		groups: []Group{
			{ID: "g-lab", Enabled: true, SystemRoles: []GroupSystemRole{{ClientID: "clims", RoleName: "clims_access"}}},
			{ID: "g-off", Enabled: false, SystemRoles: []GroupSystemRole{{ClientID: "dhis2", RoleName: "dhis_access"}}},
			{ID: "g-other", Enabled: true, SystemRoles: []GroupSystemRole{{ClientID: "clims", RoleName: "clims_lab"}}},
		},
		members: map[string][]GroupMember{
			"g-lab":   {{UserID: "grace"}},
			"g-off":   {{UserID: "off"}},
			"g-other": {{UserID: "lab-only"}},
		},
	}
	keycloak := &roleMembers{holders: map[string][]string{
		"clims/clims_access":     {"sarah"},
		"dhis2/dhis_access":      {"sarah", "joseph"},
		"dhis2/dhis_viewer":      {"joseph"},
		"retired/retired_access": {"sarah"},
	}}
	service := NewService(repo)
	service.SetKeycloakClientRoles(keycloak)

	got, err := service.ListUserApplications(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantApps := []UserApplication{{ClientID: "clims", DisplayName: "CLIMS"}, {ClientID: "dhis2", DisplayName: "Data & Statistics"}}
	if !reflect.DeepEqual(got.Applications, wantApps) {
		t.Fatalf("applications = %+v", got.Applications)
	}
	wantUsers := map[string][]string{
		"sarah":  {"clims", "dhis2"},
		"joseph": {"dhis2"},
		"grace":  {"clims"}, // through an enabled group
	}
	if !reflect.DeepEqual(got.Users, wantUsers) {
		t.Fatalf("users = %+v", got.Users)
	}

	keycloak.err = errors.New("keycloak down")
	// Within the cache time the list is reused without asking Keycloak again.
	if again, err := service.ListUserApplications(context.Background()); err != nil || !reflect.DeepEqual(again.Users, wantUsers) {
		t.Fatalf("cached list not reused: %+v %v", again.Users, err)
	}
	// After an access change the list is rebuilt, and a failure is reported.
	authz.InvalidateCachedAccess()
	if _, err := service.ListUserApplications(context.Background()); err == nil {
		t.Fatal("a Keycloak failure must not return a partial list")
	}

	plain := NewService(repo)
	plain.SetKeycloakClientRoles(&fakeKeycloakRoles{clients: map[string][]string{}})
	if _, err := plain.ListUserApplications(context.Background()); !errors.Is(err, ErrApplicationsUnavailable) {
		t.Fatalf("without role members: %v", err)
	}
}

func TestListUserApplicationsSkipsClientsMissingFromKeycloak(t *testing.T) {
	repo := &applicationsRepository{
		systems: []SystemDetail{
			application("clims", "CLIMS", true, "clims_access", "clims_old"),
			application("repro-app", "Repro", true, "repro_access"),
		},
		groups: []Group{
			{ID: "g-repro", Enabled: true, SystemRoles: []GroupSystemRole{{ClientID: "repro-app", RoleName: "repro_access"}}},
		},
		members: map[string][]GroupMember{"g-repro": {{UserID: "grace"}}},
	}
	service := NewService(repo)
	service.SetKeycloakClientRoles(&roleMembers{
		holders: map[string][]string{"clims/clims_access": {"sarah"}},
		missing: map[string]error{
			"repro-app/repro_access": fmt.Errorf("%w: repro-app", keycloak.ErrClientNotFound),
			"clims/clims_old":        fmt.Errorf("%w: clims_old on clims", keycloak.ErrRoleNotFound),
		},
	})

	got, err := service.ListUserApplications(context.Background())
	if err != nil {
		t.Fatalf("a client or role missing from Keycloak must not fail the list: %v", err)
	}
	wantUsers := map[string][]string{"sarah": {"clims"}, "grace": {"repro-app"}}
	if !reflect.DeepEqual(got.Users, wantUsers) {
		t.Fatalf("users = %+v", got.Users)
	}
}
