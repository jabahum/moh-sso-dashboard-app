package rbac

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lib/pq"

	"github.com/moh-sso-dashboard/internal/authz"
)

// guardRepository holds registered systems and records every write.
type guardRepository struct {
	Repository
	systems     map[string]System
	upserts     []UpsertSystemInput
	transitions int
	deletes     int
	roles       map[string]SystemRole
	grants      []string
}

func (r *guardRepository) GetSystem(_ context.Context, clientID string) (SystemDetail, error) {
	system, ok := r.systems[clientID]
	if !ok {
		return SystemDetail{}, sql.ErrNoRows
	}
	return SystemDetail{System: system}, nil
}
func (r *guardRepository) UpsertSystem(_ context.Context, input UpsertSystemInput) (System, error) {
	r.upserts = append(r.upserts, input)
	return System{ClientID: input.ClientID}, nil
}
func (r *guardRepository) TransitionSystem(context.Context, string, LifecycleTransitionInput, string, func(System, int) error) (System, error) {
	r.transitions++
	return System{}, nil
}
func (r *guardRepository) DeleteSystem(context.Context, string, string, string, bool) error {
	r.deletes++
	return nil
}
func (r *guardRepository) RecordAuditEvent(context.Context, AuditEvent) error { return nil }
func (r *guardRepository) PermissionExists(_ context.Context, key string) (bool, error) {
	return key != "no:such", nil
}
func (r *guardRepository) CreateSystemRole(_ context.Context, clientID string, input RoleInput) (SystemRole, error) {
	if _, ok := r.roles[input.Name]; ok {
		return SystemRole{}, &pq.Error{Code: "23505", Table: "ihp_system_roles"}
	}
	role := SystemRole{ID: "role-" + input.Name, ClientID: clientID, Name: input.Name, Enabled: true}
	r.roles[input.Name] = role
	return role, nil
}
func (r *guardRepository) GetSystemRole(_ context.Context, id string) (SystemRole, error) {
	for _, role := range r.roles {
		if role.ID == id {
			return role, nil
		}
	}
	return SystemRole{}, sql.ErrNoRows
}
func (r *guardRepository) AssignSystemRolePermission(_ context.Context, roleID, key string) error {
	r.grants = append(r.grants, roleID+":"+key)
	return nil
}

func guardService() (*Service, *guardRepository) {
	repo := &guardRepository{
		systems: map[string]System{
			"dashboard-web": {ClientID: "dashboard-web", SystemType: "platform", LaunchURL: "/", LaunchMode: "internal", Enabled: true, LifecycleStatus: "active"},
			"clims":         {ClientID: "clims", SystemType: "external", LaunchURL: "https://clims.example", LaunchMode: "new_tab", Enabled: true, LifecycleStatus: "active"},
			"pilot":         {ClientID: "pilot", SystemType: "external", LaunchURL: "https://pilot.example", LaunchMode: "new_tab", LifecycleStatus: "configured"},
		},
		roles: map[string]SystemRole{"portal_user": {ID: "role-portal_user", Name: "portal_user"}},
	}
	service := NewService(repo)
	service.SetProtectedClients(func(id string) bool { return id == "dashboard-web" || id == "admin-cli" })
	return service, repo
}

var everyPermission = authz.Context{UserID: "admin", Permissions: []authz.Permission{
	authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite, authz.PermissionClientsWrite,
}}

func TestTheRegistryNeverRetiresOrDeletesTheApplicationsThePortalRunsOn(t *testing.T) {
	ctx := context.Background()
	service, repo := guardService()
	for _, status := range []string{"retired", "suspended", "configured"} {
		_, err := service.TransitionSystem(ctx, "dashboard-web", LifecycleTransitionInput{Status: status, Reason: "test"}, everyPermission)
		if !errors.Is(err, ErrProtectedApplication) {
			t.Fatalf("%s: %v", status, err)
		}
	}
	_, err := service.DeleteSystem(ctx, "dashboard-web", DeleteSystemInput{ConfirmClientID: "dashboard-web", Reason: "test", DeleteKeycloakClient: true}, everyPermission)
	if !errors.Is(err, ErrProtectedApplication) {
		t.Fatalf("delete: %v", err)
	}
	off := false
	if _, err := service.UpdateSystemAs(ctx, UpsertSystemInput{ClientID: "dashboard-web", DisplayName: "Portal", Enabled: &off}, everyPermission); !errors.Is(err, ErrProtectedApplication) {
		t.Fatalf("switch off: %v", err)
	}
	if _, err := service.UpdateSystemAs(ctx, UpsertSystemInput{ClientID: "dashboard-web", DisplayName: "Portal", SystemType: "external", LaunchURL: "https://x.example", LaunchMode: "new_tab"}, everyPermission); !errors.Is(err, ErrProtectedApplication) {
		t.Fatalf("change type: %v", err)
	}
	if _, err := service.UpdateSystemAs(ctx, UpsertSystemInput{ClientID: "admin-cli", DisplayName: "Admin", RegisterOnly: true, SystemType: "external", LaunchURL: "https://x.example"}, everyPermission); !errors.Is(err, ErrProtectedApplication) {
		t.Fatalf("register a protected client: %v", err)
	}
	if repo.transitions+repo.deletes+len(repo.upserts) != 0 {
		t.Fatalf("a write got through: %d transitions, %d deletes, %d upserts", repo.transitions, repo.deletes, len(repo.upserts))
	}
	// Its name and description can still be edited.
	if _, err := service.UpdateSystemAs(ctx, UpsertSystemInput{ClientID: "dashboard-web", DisplayName: "Health Portal", SystemType: "platform", LaunchURL: "/", LaunchMode: "internal"}, everyPermission); err != nil {
		t.Fatalf("rename: %v", err)
	}
}

func TestChangingWhereALiveApplicationOpensNeedsReview(t *testing.T) {
	ctx := context.Background()
	writer := authz.Context{UserID: "w", Permissions: []authz.Permission{authz.PermissionRBACWrite}}
	moved := UpsertSystemInput{ClientID: "clims", DisplayName: "CLIMS", SystemType: "external", LaunchURL: "https://elsewhere.example", LaunchMode: "new_tab"}

	service, repo := guardService()
	if _, err := service.UpdateSystemAs(ctx, moved, writer); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("live app moved by a writer: %v", err)
	}
	if _, err := service.UpdateSystemAs(ctx, moved, everyPermission); err != nil {
		t.Fatalf("reviewer: %v", err)
	}
	// Other fields, and apps that are not live, need only rbac:write.
	same := moved
	same.LaunchURL = "https://clims.example"
	same.OwnerTeam = "Lab team"
	if _, err := service.UpdateSystemAs(ctx, same, writer); err != nil {
		t.Fatalf("owner change: %v", err)
	}
	draft := UpsertSystemInput{ClientID: "pilot", DisplayName: "Pilot", SystemType: "external", LaunchURL: "https://new.example", LaunchMode: "new_tab"}
	if _, err := service.UpdateSystemAs(ctx, draft, writer); err != nil {
		t.Fatalf("app not live: %v", err)
	}
	if len(repo.upserts) != 3 {
		t.Fatalf("%d upserts, want 3", len(repo.upserts))
	}
}

func TestANewClientIDMustBeAddressable(t *testing.T) {
	service, repo := guardService()
	for _, id := range []string{"clims/test", "has space", "-lead", strings.Repeat("a", 101)} {
		_, err := service.UpdateSystemAs(context.Background(), UpsertSystemInput{ClientID: id, DisplayName: "X", RegisterOnly: true, SystemType: "external", LaunchURL: "https://x.example"}, everyPermission)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%q: %v", id, err)
		}
	}
	if len(repo.upserts) != 0 {
		t.Fatal("a bad client ID was stored")
	}
}

func TestDeletingTheKeycloakClientNeedsClientsWrite(t *testing.T) {
	service, repo := guardService()
	registry := authz.Context{UserID: "r", Permissions: []authz.Permission{authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite}}
	service.SetKeycloakClientRemover(&fakeClientRemover{clients: map[string]string{}})
	_, err := service.DeleteSystem(context.Background(), "pilot", DeleteSystemInput{ConfirmClientID: "pilot", Reason: "gone", DeleteKeycloakClient: true}, registry)
	if !errors.Is(err, ErrKeycloakClientForbidden) || repo.deletes != 0 {
		t.Fatalf("%v, %d deletes", err, repo.deletes)
	}
}

func TestATemplateOnlyMakesNewRoles(t *testing.T) {
	ctx := context.Background()
	service, repo := guardService()
	if _, err := service.CreateRoleFromTemplate(ctx, "dashboard-web", RoleFromTemplateInput{TemplateName: "data_entry", RoleName: "portal_user"}); err == nil || !isDuplicateRole(err) {
		t.Fatalf("existing role: %v", err)
	}
	if len(repo.grants) != 0 {
		t.Fatalf("permissions added to an existing role: %v", repo.grants)
	}
	role, err := service.CreateRoleFromTemplate(ctx, "clims", RoleFromTemplateInput{TemplateName: "data_entry", RoleName: "clims_entry"})
	if err != nil || role.Name != "clims_entry" || len(repo.grants) != 2 {
		t.Fatalf("%+v %v %v", role, err, repo.grants)
	}
}

func TestTemplateAndLifecycleRoutesNeedTheirPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		path        string
		permissions []authz.Permission
	}{
		{"/api/v1/admin/rbac/systems/clims/roles/from-template", []authz.Permission{authz.PermissionRBACRolesWrite}},
		{"/api/v1/admin/rbac/systems/clims/lifecycle", []authz.Permission{authz.PermissionRBACRead}},
	} {
		service, _ := guardService()
		router := gin.New()
		router.Use(func(c *gin.Context) {
			c.Set(authz.ContextKey, authz.Context{UserID: "u", Permissions: tc.permissions})
		})
		RegisterAdminRoutes(router.Group("/api/v1/admin"), NewHandler(service), nil)
		res := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(`{"templateName":"viewer","status":"retired","reason":"x"}`))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(res, req)
		if res.Code != http.StatusForbidden {
			t.Fatalf("%s: %d %s", tc.path, res.Code, res.Body.String())
		}
	}
}
