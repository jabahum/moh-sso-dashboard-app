package rbac

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
)

type fakeKeycloakRoles struct {
	clients   map[string][]string
	listErr   error
	createErr error
}

func (f *fakeKeycloakRoles) ClientRoleNames(_ context.Context, clientID string) ([]string, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	roles, ok := f.clients[clientID]
	if !ok {
		return nil, keycloak.ErrClientNotFound
	}
	return roles, nil
}

func (f *fakeKeycloakRoles) CreateClientRole(_ context.Context, clientID string, req *model.CreateClientRoleRequest) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.clients[clientID] = append(f.clients[clientID], req.Role)
	return nil
}

type keycloakRolesTestRepository struct {
	lifecycleTestRepository
	accessRoleNames []string
}

func (r *keycloakRolesTestRepository) GetSystem(context.Context, string) (SystemDetail, error) {
	return SystemDetail{System: r.system, AccessRoles: r.accessRoleNames}, nil
}

func newKeycloakRolesTest(status string, keycloakClients map[string][]string) (*Service, *keycloakRolesTestRepository, *fakeKeycloakRoles) {
	system := validApplication()
	system.LifecycleStatus = status
	repo := &keycloakRolesTestRepository{lifecycleTestRepository: lifecycleTestRepository{system: system, accessRoles: 1}, accessRoleNames: []string{"pilot_access"}}
	roles := &fakeKeycloakRoles{clients: keycloakClients}
	service := NewService(repo)
	service.SetKeycloakClientRoles(roles)
	return service, repo, roles
}

func TestValidationRequiresTheKeycloakClientAndAccessRoles(t *testing.T) {
	for _, tc := range []struct {
		name    string
		clients map[string][]string
		want    string
	}{
		{"client missing", map[string][]string{}, `Keycloak has no client "pilot"`},
		{"access role missing", map[string][]string{"pilot": {"viewer"}}, "lacks the access roles pilot_access"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, repo, _ := newKeycloakRolesTest("configured", tc.clients)
			_, err := service.TransitionSystem(context.Background(), "pilot", LifecycleTransitionInput{Status: "validated", Reason: "Reviewed"}, lifecycleActor())
			if !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
			if repo.system.LifecycleStatus != "configured" {
				t.Fatalf("status changed to %s", repo.system.LifecycleStatus)
			}
			if len(repo.events) != 1 || repo.events[0].Action != "system.lifecycle.denied" {
				t.Fatalf("denial not audited: %+v", repo.events)
			}
		})
	}
}

func TestValidationPassesOnceKeycloakHasTheRoles(t *testing.T) {
	service, repo, _ := newKeycloakRolesTest("configured", map[string][]string{"pilot": {"pilot_access"}})
	if _, err := service.TransitionSystem(context.Background(), "pilot", LifecycleTransitionInput{Status: "validated", Reason: "Reviewed"}, lifecycleActor()); err != nil {
		t.Fatal(err)
	}
	if repo.system.LifecycleStatus != "validated" {
		t.Fatalf("status %s", repo.system.LifecycleStatus)
	}
}

func TestValidationRefusesWhenKeycloakCannotBeReached(t *testing.T) {
	service, _, roles := newKeycloakRolesTest("configured", map[string][]string{"pilot": {"pilot_access"}})
	roles.listErr = errors.New("connection refused")
	_, err := service.TransitionSystem(context.Background(), "pilot", LifecycleTransitionInput{Status: "validated", Reason: "Reviewed"}, lifecycleActor())
	if !errors.Is(err, ErrKeycloakUnavailable) {
		t.Fatalf("want ErrKeycloakUnavailable, got %v", err)
	}
}

func TestConfigureAndSuspendDoNotCheckKeycloak(t *testing.T) {
	service, _, roles := newKeycloakRolesTest("registered", map[string][]string{})
	roles.listErr = errors.New("must not be called")
	if _, err := service.TransitionSystem(context.Background(), "pilot", LifecycleTransitionInput{Status: "configured", Reason: "Reviewed"}, lifecycleActor()); err != nil {
		t.Fatal(err)
	}
}

func TestCreateKeycloakAccessRolesCreatesOnlyMissingRoles(t *testing.T) {
	service, repo, roles := newKeycloakRolesTest("configured", map[string][]string{"pilot": {"viewer"}})
	repo.accessRoleNames = []string{"viewer", "pilot_access"}
	status, err := service.CreateKeycloakAccessRoles(context.Background(), "pilot", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(status.CreatedRoles, []string{"pilot_access"}) || len(status.MissingRoles) != 0 || !status.Ready() {
		t.Fatalf("unexpected status %+v", status)
	}
	if !slices.Equal(roles.clients["pilot"], []string{"viewer", "pilot_access"}) {
		t.Fatalf("Keycloak roles %v", roles.clients["pilot"])
	}
	if len(repo.events) != 1 || repo.events[0].Action != "system.keycloak_roles.created" {
		t.Fatalf("creation not audited: %+v", repo.events)
	}
}

func TestCreateKeycloakAccessRolesNeverCreatesTheClient(t *testing.T) {
	service, _, roles := newKeycloakRolesTest("configured", map[string][]string{})
	_, err := service.CreateKeycloakAccessRoles(context.Background(), "pilot", "admin")
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("want invalid input, got %v", err)
	}
	if _, ok := roles.clients["pilot"]; ok {
		t.Fatal("client was created")
	}
}

func TestKeycloakRoleRoutesRequirePermissions(t *testing.T) {
	for _, tc := range []struct {
		name        string
		method      string
		permissions []authz.Permission
		want        int
	}{
		{"read status", http.MethodGet, []authz.Permission{authz.PermissionRBACRead}, http.StatusOK},
		{"create without clients:write", http.MethodPost, []authz.Permission{authz.PermissionRBACRolesWrite}, http.StatusForbidden},
		{"create", http.MethodPost, []authz.Permission{authz.PermissionRBACRolesWrite, authz.PermissionClientsWrite}, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, _, _ := newKeycloakRolesTest("configured", map[string][]string{"pilot": {}})
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set(authz.ContextKey, authz.Context{UserID: "actor", Permissions: tc.permissions})
			})
			RegisterAdminRoutes(router.Group("/api/v1/admin"), NewHandler(service), nil)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, httptest.NewRequest(tc.method, "/api/v1/admin/rbac/systems/pilot/keycloak-roles", nil))
			if res.Code != tc.want {
				t.Fatalf("got %d: %s", res.Code, res.Body.String())
			}
		})
	}
}

// A role that appeared in Keycloak after the status check already exists,
// which is all creating the missing access roles needs.
func TestCreateKeycloakAccessRolesAcceptsARoleThatAlreadyExists(t *testing.T) {
	service, repo, roles := newKeycloakRolesTest("configured", map[string][]string{"pilot": {}})
	repo.accessRoleNames = []string{"pilot_access"}
	roles.createErr = fmt.Errorf("%w: %q", keycloak.ErrClientRoleExists, "pilot_access")
	status, err := service.CreateKeycloakAccessRoles(context.Background(), "pilot", "admin")
	if err != nil {
		t.Fatalf("an existing role failed the request: %v", err)
	}
	if len(status.CreatedRoles) != 0 || len(status.MissingRoles) != 0 {
		t.Fatalf("status %+v", status)
	}
}

// Keycloak role names keep their case; portal ones are lowercase. The same
// name in another case is the same role, not a missing one to create again.
func TestKeycloakRolesMatchWithoutRegardToCase(t *testing.T) {
	service, repo, roles := newKeycloakRolesTest("configured", map[string][]string{"pilot": {"Pilot_Access"}})
	repo.accessRoleNames = []string{"pilot_access"}
	status, err := service.CreateKeycloakAccessRoles(context.Background(), "pilot", "admin")
	if err != nil || len(status.CreatedRoles) != 0 || !status.Ready() {
		t.Fatalf("status %+v %v", status, err)
	}
	if !slices.Equal(roles.clients["pilot"], []string{"Pilot_Access"}) {
		t.Fatalf("a second role was created: %v", roles.clients["pilot"])
	}
}
