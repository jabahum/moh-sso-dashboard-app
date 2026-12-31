package rbac

import (
	"context"
	"testing"

	systemrbac "github.com/moh-sso-dashboard/internal/features/system_rbac"
	"github.com/moh-sso-dashboard/internal/keycloak"
)

// keepsRepository holds one system with an administrator-disabled role and a
// switched-off group, and records the sync's writes.
type keepsRepository struct {
	Repository
	roles       []SystemRole
	roleWrites  []string
	accessRoles []string
	groups      []Group
	groupWrites []GroupInput
}

func (r *keepsRepository) GetSystem(context.Context, string) (SystemDetail, error) {
	return SystemDetail{System: System{ClientID: "clims", Enabled: true, LifecycleStatus: "active"}}, nil
}
func (r *keepsRepository) UpsertSystem(_ context.Context, input UpsertSystemInput) (System, error) {
	return System{ClientID: input.ClientID}, nil
}
func (r *keepsRepository) ListSystemRoles(context.Context, string) ([]SystemRole, error) {
	return r.roles, nil
}
func (r *keepsRepository) UpsertSystemRole(_ context.Context, _ string, input RoleInput) (SystemRole, error) {
	r.roleWrites = append(r.roleWrites, input.Name)
	return SystemRole{ID: "id-" + input.Name, Name: input.Name}, nil
}
func (r *keepsRepository) AddSystemAccessRole(_ context.Context, _ string, role string) error {
	r.accessRoles = append(r.accessRoles, role)
	return nil
}
func (r *keepsRepository) RecordAuditEvent(context.Context, AuditEvent) error { return nil }
func (r *keepsRepository) ListGroups(context.Context) ([]Group, error)        { return r.groups, nil }
func (r *keepsRepository) UpsertGroup(_ context.Context, input GroupInput) (Group, error) {
	r.groupWrites = append(r.groupWrites, input)
	return Group{ID: "g1", Path: input.Path}, nil
}
func (r *keepsRepository) ReplaceGroupMembers(context.Context, string, []GroupMember) error {
	return nil
}

type keepsGroupSource struct{}

func (keepsGroupSource) ListGroups(context.Context) ([]keycloak.GroupRep, error) {
	return []keycloak.GroupRep{{ID: "kc-g1", Name: "Lab", Path: "/MOH/Lab"}}, nil
}
func (keepsGroupSource) ListGroupMembers(context.Context, string) ([]keycloak.KeycloakUser, error) {
	return nil, nil
}
func (keepsGroupSource) ListGroupRealmRoles(context.Context, string) ([]keycloak.RoleRep, error) {
	return nil, nil
}
func (keepsGroupSource) ListGroupClientRoles(context.Context, string, string) ([]keycloak.ClientRoleRep, error) {
	return nil, nil
}

func TestStartupSyncAddsNewRolesAndKeepsExistingOnes(t *testing.T) {
	discovered := discoveredRBAC{Systems: []KeycloakDiscoveredSystem{{
		ClientID: "clims", DisplayName: "CLIMS", Enabled: true,
		Roles:       []KeycloakDiscoveredRole{{Name: "clims_access"}, {Name: "clims_admin"}, {Name: "clims_new"}},
		AccessRoles: []string{"clims_access", "clims_new"},
	}}}
	startup := systemrbac.WithStartupDiscovery(context.Background())

	repo := &keepsRepository{roles: []SystemRole{{Name: "clims_access", Enabled: false}, {Name: "CLIMS_Admin"}}}
	if _, err := NewService(repo).applyDiscoveredSync(startup, SyncPreviewResponse{}, discovered, "live-keycloak"); err != nil {
		t.Fatal(err)
	}
	if len(repo.roleWrites) != 1 || repo.roleWrites[0] != "clims_new" || len(repo.accessRoles) != 1 || repo.accessRoles[0] != "clims_new" {
		t.Fatalf("startup wrote roles %v and access roles %v; want only clims_new", repo.roleWrites, repo.accessRoles)
	}

	// An explicit sync still updates every role.
	repo = &keepsRepository{roles: repo.roles}
	if _, err := NewService(repo).applyDiscoveredSync(context.Background(), SyncPreviewResponse{}, discovered, "live-keycloak"); err != nil {
		t.Fatal(err)
	}
	if len(repo.roleWrites) != 3 {
		t.Fatalf("explicit sync wrote %v", repo.roleWrites)
	}
}

func TestStartupSyncKeepsASwitchedOffGroup(t *testing.T) {
	repo := &keepsRepository{groups: []Group{{Path: "/MOH/Lab", Name: "Lab", DisplayName: "Laboratory", Enabled: false}}}
	synced, warnings := NewService(repo).syncLiveKeycloakGroups(systemrbac.WithStartupDiscovery(context.Background()), keepsGroupSource{}, nil)
	if synced != 1 || len(repo.groupWrites) != 1 {
		t.Fatalf("%d synced, %v", synced, warnings)
	}
	write := repo.groupWrites[0]
	if write.Enabled == nil || *write.Enabled || write.DisplayName != "Laboratory" || write.KeycloakGroupID != "kc-g1" {
		t.Fatalf("startup changed the group: %+v", write)
	}
}
