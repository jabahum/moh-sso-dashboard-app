package users

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/keycloak"
	models "github.com/moh-sso-dashboard/internal/model"
)

type clientRoleRepository struct {
	Repository
	current []keycloak.ClientRoleRep
	added   []string
	removed []string
	// targets records the client internal ID each Keycloak call went to.
	targets []string
}

// Internal IDs of the clients in these tests.
const (
	climsUUID    = "6f1c2b9e-0c55-4f0a-9d7e-1b8a3c4d5e6f"
	platformUUID = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
)

var testClientUUIDs = map[string]string{
	"clims":        climsUUID,
	"moh-platform": platformUUID,
	"poesgo":       "9b8a7c6d-5e4f-4321-8a9b-0c1d2e3f4a5b",
}

// IsPortalAdmin: none of these test accounts is an administrator.
func (r *clientRoleRepository) IsPortalAdmin(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

func (r *clientRoleRepository) ClientUUID(clientID string) (string, error) {
	id, ok := testClientUUIDs[clientID]
	if !ok {
		return "", errors.New("client not found")
	}
	return id, nil
}

func (r *clientRoleRepository) GetUserClientRolesForClient(_ context.Context, _ string, _ string, clientUUID string) ([]keycloak.ClientRoleRep, error) {
	r.targets = append(r.targets, clientUUID)
	return r.current, nil
}

func (r *clientRoleRepository) AddUserClientRoles(_ context.Context, _ string, _ string, clientUUID string, roles []string) error {
	r.targets = append(r.targets, clientUUID)
	r.added = append(r.added, roles...)
	return nil
}

func (r *clientRoleRepository) RemoveUserClientRoles(_ context.Context, _ string, _ string, clientUUID string, roles []string) error {
	r.targets = append(r.targets, clientUUID)
	r.removed = append(r.removed, roles...)
	return nil
}

func (r *clientRoleRepository) GetUserByID(id uuid.UUID) (*models.User, error) {
	return &models.User{ID: id.String()}, nil
}

type serviceOnlyChecker map[string]bool

func (c serviceOnlyChecker) IsServiceOnlyRole(_ context.Context, clientID, role string) (bool, error) {
	return c[clientID+"/"+role], nil
}

func TestDirectClientRoleGrantsRejectServiceOnlyRoles(t *testing.T) {
	ctx := context.Background()
	user, admin := uuid.New(), uuid.New()
	checker := serviceOnlyChecker{"clims/identity_sync": true}

	repo := &clientRoleRepository{}
	service := NewService(repo, nil)
	service.SetServiceOnlyRoleChecker(checker)

	if err := service.AddUserClientRoles(ctx, user, "clims", "", []string{"clims_access", "identity_sync"}, admin); !errors.Is(err, ErrServiceOnlyRole) {
		t.Fatalf("AddUserClientRoles = %v, want ErrServiceOnlyRole", err)
	}
	if err := service.UpdateUserClientRoles(ctx, user, "clims", "", []string{"identity_sync"}, admin); !errors.Is(err, ErrServiceOnlyRole) {
		t.Fatalf("UpdateUserClientRoles = %v, want ErrServiceOnlyRole", err)
	}
	if len(repo.added) != 0 {
		t.Fatalf("service-only role reached Keycloak: %v", repo.added)
	}

	if err := service.AddUserClientRoles(ctx, user, "clims", "", []string{"clims_access"}, admin); err != nil {
		t.Fatalf("ordinary role rejected: %v", err)
	}
}

func TestServiceOnlyRoleCanStillBeRemovedFromAPerson(t *testing.T) {
	repo := &clientRoleRepository{current: []keycloak.ClientRoleRep{{Name: "identity_sync"}, {Name: "clims_access"}}}
	service := NewService(repo, nil)
	service.SetServiceOnlyRoleChecker(serviceOnlyChecker{"clims/identity_sync": true})

	if err := service.UpdateUserClientRoles(context.Background(), uuid.New(), "clims", "", []string{"clims_access"}, uuid.New()); err != nil {
		t.Fatalf("removing a service-only role failed: %v", err)
	}
	if len(repo.removed) != 1 || repo.removed[0] != "identity_sync" {
		t.Fatalf("removed = %v, want [identity_sync]", repo.removed)
	}
}

// A request names the client twice: clientId (what the service-only check,
// audit and notifications use) and clientUuid (where Keycloak grants). They
// must be the same client, or a service-only role of one client could be
// granted by naming another.
func TestClientRoleChangesGoToTheClientNamedByClientID(t *testing.T) {
	ctx := context.Background()
	user, admin := uuid.New(), uuid.New()
	checker := serviceOnlyChecker{"moh-platform/identity_sync": true}

	repo := &clientRoleRepository{}
	service := NewService(repo, nil)
	service.SetServiceOnlyRoleChecker(checker)

	// clims's name with the platform client's internal ID is refused, for
	// every way of changing or reading a person's client roles.
	if err := service.AddUserClientRoles(ctx, user, "clims", platformUUID, []string{"identity_sync"}, admin); !errors.Is(err, ErrClientMismatch) {
		t.Fatalf("AddUserClientRoles = %v, want ErrClientMismatch", err)
	}
	if err := service.UpdateUserClientRoles(ctx, user, "clims", platformUUID, []string{"identity_sync"}, admin); !errors.Is(err, ErrClientMismatch) {
		t.Fatalf("UpdateUserClientRoles = %v, want ErrClientMismatch", err)
	}
	if err := service.RemoveUserClientRoles(ctx, user, "clims", platformUUID, []string{"clims_access"}, admin); !errors.Is(err, ErrClientMismatch) {
		t.Fatalf("RemoveUserClientRoles = %v, want ErrClientMismatch", err)
	}
	if _, err := service.GetUserClientRolesForClient(ctx, user, "clims", platformUUID); !errors.Is(err, ErrClientMismatch) {
		t.Fatalf("GetUserClientRolesForClient = %v, want ErrClientMismatch", err)
	}
	if len(repo.targets) != 0 {
		t.Fatalf("a mismatched request reached Keycloak: %v", repo.targets)
	}

	// The matching ID (any letter case), or none at all, goes to clims's own ID.
	if err := service.AddUserClientRoles(ctx, user, "clims", strings.ToUpper(climsUUID), []string{"clims_access"}, admin); err != nil {
		t.Fatalf("matching clientUuid refused: %v", err)
	}
	if err := service.AddUserClientRoles(ctx, user, "clims", "", []string{"clims_access"}, admin); err != nil {
		t.Fatalf("missing clientUuid refused: %v", err)
	}
	for _, target := range repo.targets {
		if target != climsUUID {
			t.Fatalf("grant went to %s, want clims (%s)", target, climsUUID)
		}
	}

	// An unknown clientId is an error, not a grant somewhere else.
	if err := service.AddUserClientRoles(ctx, user, "no-such-app", climsUUID, []string{"x"}, admin); err == nil {
		t.Fatal("unknown clientId was accepted")
	}
}
