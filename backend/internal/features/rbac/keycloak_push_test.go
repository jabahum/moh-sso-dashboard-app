package rbac

import (
	"context"
	"strings"
	"testing"

	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
)

type pushTestRepository struct {
	Repository
	systems    []System
	details    map[string]SystemDetail
	composites []RealmRoleSystemRole
}

func (r *pushTestRepository) ListSystems(context.Context) ([]System, error) { return r.systems, nil }
func (r *pushTestRepository) GetSystem(_ context.Context, id string) (SystemDetail, error) {
	return r.details[id], nil
}
func (r *pushTestRepository) ListRealmRolePermissions(context.Context) ([]RealmRolePermissionGroup, error) {
	return nil, nil
}
func (r *pushTestRepository) ListRealmRoleSystemRoles(context.Context) ([]RealmRoleSystemRole, error) {
	return r.composites, nil
}
func (r *pushTestRepository) RecordAuditEvent(context.Context, AuditEvent) error { return nil }

// pushTestSource is a Keycloak realm that records what the push creates.
type pushTestSource struct {
	clients    []keycloak.ClientInfo
	created    []keycloak.CreateClientParams
	roles      map[string][]string
	composites []string
}

func (s *pushTestSource) ListClients() ([]keycloak.ClientInfo, error) { return s.clients, nil }
func (s *pushTestSource) ListRealmRoles(context.Context) ([]keycloak.RoleRep, error) {
	return nil, nil
}
func (s *pushTestSource) ListClientRoles(context.Context, string) ([]keycloak.ClientRoleRep, error) {
	return nil, nil
}
func (s *pushTestSource) CreateClient(opts keycloak.CreateClientParams) (string, error) {
	s.created = append(s.created, opts)
	s.clients = append(s.clients, keycloak.ClientInfo{ClientID: opts.ClientID, Attributes: opts.Attributes})
	return "kc-" + opts.ClientID, nil
}
func (s *pushTestSource) CreateRealmRole(context.Context, string, string) error { return nil }
func (s *pushTestSource) CreateClientRole(_ context.Context, clientID string, req *model.CreateClientRoleRequest) error {
	if s.roles == nil {
		s.roles = map[string][]string{}
	}
	s.roles[clientID] = append(s.roles[clientID], req.Role)
	return nil
}
func (s *pushTestSource) EnsureRealmRoleClientRoleComposite(_ context.Context, realmRole, clientID, roleName string) error {
	s.composites = append(s.composites, realmRole+">"+clientID+"/"+roleName)
	return nil
}

func TestPushLeavesManifestSystemClientsToOnboarding(t *testing.T) {
	seeded := System{ClientID: "digital-timesheets", DisplayName: "Timesheets", LaunchURL: "https://timesheet.example.org", Enabled: true}
	imported := System{ClientID: "partners", DisplayName: "Partners Portal", LaunchURL: "/apps/extensions/partners", LifecycleManaged: true}
	onboarded := System{ClientID: "reports", DisplayName: "Reports", LaunchURL: "/apps/extensions/reports", LifecycleManaged: true}
	role := func(name string) []SystemRole { return []SystemRole{{Name: name}} }
	repo := &pushTestRepository{
		systems: []System{seeded, imported, onboarded},
		details: map[string]SystemDetail{
			"digital-timesheets": {System: seeded, Roles: role("timesheets_access")},
			"partners":           {System: imported, Roles: role("partners_portal_access")},
			"reports":            {System: onboarded, Roles: role("reports_access")},
		},
		composites: []RealmRoleSystemRole{
			{RealmRole: "user", ClientID: "partners", RoleName: "partners_portal_access"},
			{RealmRole: "user", ClientID: "reports", RoleName: "reports_access"},
		},
	}
	// "reports" was onboarded: its public client already exists.
	source := &pushTestSource{clients: []keycloak.ClientInfo{{ClientID: "reports", PublicClient: true, StandardFlowEnabled: true}}}

	result, err := NewService(repo).PushMissingRBACRolesToKeycloak(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if len(source.created) != 1 || source.created[0].ClientID != "digital-timesheets" {
		t.Fatalf("created clients %+v, want only the seeded digital-timesheets", source.created)
	}
	if _, ok := source.roles["partners"]; ok {
		t.Fatal("created roles on a client that doesn't exist yet")
	}
	if got := source.roles["reports"]; len(got) != 1 || got[0] != "reports_access" {
		t.Fatalf("onboarded client roles %v, want reports_access", got)
	}
	if strings.Join(source.composites, ",") != "user>reports/reports_access" {
		t.Fatalf("composites %v, want only the onboarded client's", source.composites)
	}
	if !strings.Contains(strings.Join(result.Warnings, "\n"), `keycloak client "partners" does not exist; onboard it`) {
		t.Fatalf("no onboarding warning in %v", result.Warnings)
	}
}

func TestListSystemsReportsLifecycleManaged(t *testing.T) {
	repo, db := manifestTestRepository(t)
	if _, err := db.Exec(`INSERT INTO ihp_systems (client_id, display_name, lifecycle_managed) VALUES
		('seeded', 'Seeded', false), ('imported', 'Imported', true)`); err != nil {
		t.Fatal(err)
	}
	systems, err := repo.ListSystems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	managed := map[string]bool{}
	for _, system := range systems {
		managed[system.ClientID] = system.LifecycleManaged
	}
	if managed["seeded"] || !managed["imported"] {
		t.Fatalf("lifecycle_managed by client: %v", managed)
	}
}
