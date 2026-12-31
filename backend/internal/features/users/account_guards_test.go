package users

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/config"
	"github.com/moh-sso-dashboard/internal/keycloak"
	logger "github.com/moh-sso-dashboard/internal/log"
	models "github.com/moh-sso-dashboard/internal/model"
)

// adminLookupRepository answers IsPortalAdmin from a set and fails the test
// when a refused change reaches anything else.
type adminLookupRepository struct {
	Repository
	admins  map[uuid.UUID]bool
	err     error
	lookups int
}

func (r *adminLookupRepository) IsPortalAdmin(_ context.Context, id uuid.UUID) (bool, error) {
	r.lookups++
	return r.admins[id], r.err
}

func TestOnlyFullAdministratorsMakeSensitiveAccountChanges(t *testing.T) {
	actor, admin, worker := uuid.New(), uuid.New(), uuid.New()
	cfg := &config.Config{KeycloakWebClientID: "moh-portal", KeycloakAdminClientID: "portal-admin-cli"}
	for _, tc := range []struct {
		name      string
		fullAdmin bool
		target    uuid.UUID
		clientID  string
		lookupErr error
		want      error
	}{
		{"full administrator may change an administrator", true, admin, "", nil, nil},
		{"full administrator may give portal roles", true, worker, "moh-portal", nil, nil},
		{"narrower role may change a health worker", false, worker, "", nil, nil},
		{"narrower role may give an application's roles", false, worker, "clims", nil, nil},
		{"narrower role may not change an administrator", false, admin, "", nil, ErrAdministratorAccount},
		{"narrower role may not change an administrator's roles", false, admin, "clims", nil, ErrAdministratorAccount},
		{"narrower role may not give the portal's roles", false, worker, "moh-portal", nil, ErrPortalClientRoles},
		{"narrower role may not give the portal admin client's roles", false, worker, "dashboard-web", nil, ErrPortalClientRoles},
		{"narrower role may not give realm-management roles", false, worker, "realm-management", nil, ErrPortalClientRoles},
		{"narrower role may not give the portal's admin client roles", false, worker, "portal-admin-cli", nil, ErrPortalClientRoles},
		{"narrower role may not change their own roles", false, actor, "clims", nil, ErrOwnRoles},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &adminLookupRepository{admins: map[uuid.UUID]bool{admin: true}, err: tc.lookupErr}
			service := NewService(repo, nil, cfg)
			err := service.CheckAccountChange(context.Background(), actor, tc.fullAdmin, tc.target, tc.clientID)
			if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.fullAdmin && repo.lookups != 0 {
				t.Fatal("a full administrator's change looked up the target")
			}
		})
	}

	// When Keycloak can't say whether the target is an administrator, refuse.
	repo := &adminLookupRepository{err: errors.New("keycloak unavailable")}
	if err := NewService(repo, nil, cfg).CheckAccountChange(context.Background(), actor, false, worker, ""); err == nil {
		t.Fatal("a failed administrator lookup allowed the change")
	}
}

// Each write route refuses before changing anything, with the reason.
func TestUserWriteRoutesRefuseChangesToAdministrators(t *testing.T) {
	gin.SetMode(gin.TestMode)
	actor, admin, worker := uuid.New(), uuid.New(), uuid.New()
	roles := func(clientID string) string {
		return `{"clientId":"` + clientID + `","clientUuid":"` + uuid.NewString() + `","roles":["admin"]}`
	}
	for _, tc := range []struct {
		name, method, path, body, code string
	}{
		{"edit", http.MethodPut, "/users/" + admin.String(), `{"email":"someone@example.invalid"}`, "ADMINISTRATOR_ACCOUNT"},
		{"disable", http.MethodPatch, "/users/" + admin.String() + "/toggle", `{"enabled":false}`, "ADMINISTRATOR_ACCOUNT"},
		{"delete", http.MethodDelete, "/users/" + admin.String(), "", "ADMINISTRATOR_ACCOUNT"},
		{"password reset email", http.MethodPost, "/users/" + admin.String() + "/password-reset", "", "ADMINISTRATOR_ACCOUNT"},
		{"password reset", http.MethodPost, "/users/" + admin.String() + "/reset-password", "", "ADMINISTRATOR_ACCOUNT"},
		{"remove an administrator's roles", http.MethodDelete, "/users/" + admin.String() + "/clients/clims/roles", roles("clims"), "ADMINISTRATOR_ACCOUNT"},
		{"give the portal admin role", http.MethodPost, "/users/" + worker.String() + "/clients/dashboard-web/roles", roles("dashboard-web"), "PORTAL_CLIENT_ROLES"},
		{"give realm-management roles", http.MethodPut, "/users/" + worker.String() + "/client-roles", roles("realm-management"), "PORTAL_CLIENT_ROLES"},
		{"give yourself roles", http.MethodPost, "/users/" + actor.String() + "/clients/clims/roles", roles("clims"), "OWN_ROLES"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &adminLookupRepository{admins: map[uuid.UUID]bool{admin: true}}
			handler := NewHandler(NewService(repo, nil), nil, nil)
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set("user_id", actor.String())
				c.Set(authz.ContextKey, authz.Context{UserID: actor.String(),
					Permissions: []authz.Permission{authz.PermissionUsersWrite, authz.PermissionUsersRolesWrite}})
			})
			router.PUT("/users/:id", handler.UpdateUser)
			router.DELETE("/users/:id", handler.DeleteUser)
			router.PATCH("/users/:id/toggle", handler.SetUserEnabled)
			router.POST("/users/:id/password-reset", handler.SendUserPasswordResetEmail)
			router.POST("/users/:id/reset-password", handler.ResetUserPassword)
			router.POST("/users/:id/clients/:clientID/roles", handler.AddUserClientRoles)
			router.DELETE("/users/:id/clients/:clientID/roles", handler.RemoveUserClientRoles)
			router.PUT("/users/:id/client-roles", handler.UpdateUserClientRoles)
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), tc.code) {
				t.Fatalf("%d %s, want 403 %s", recorder.Code, recorder.Body.String(), tc.code)
			}
		})
	}
}

// Administrators are found whether they hold the role directly, through a
// group or through a composite role: Keycloak's composite endpoints answer
// with all of them.
func TestIsPortalAdminReadsEffectiveRoles(t *testing.T) {
	const portalUUID = "11111111-1111-1111-1111-111111111111"
	for _, tc := range []struct {
		name        string
		realmRoles  []string
		portalRoles []string
		noPortal    bool
		want        bool
	}{
		{"realm admin", []string{"user", "admin"}, nil, false, true},
		{"portal admin client role", []string{"user"}, []string{"dashboard-web_access", "portal_admin"}, false, true},
		{"health worker", []string{"user"}, []string{"dashboard-web_access"}, false, false},
		{"realm without the portal client", []string{"user"}, nil, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := uuid.New()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				names := func(roles []string) []map[string]string {
					out := []map[string]string{}
					for _, role := range roles {
						out = append(out, map[string]string{"id": role, "name": role})
					}
					return out
				}
				switch r.URL.Path {
				case "/realms/test/protocol/openid-connect/token":
					_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fixture", "expires_in": 300})
				case "/admin/realms/test/users/" + user.String() + "/role-mappings/realm/composite":
					_ = json.NewEncoder(w).Encode(names(tc.realmRoles))
				case "/admin/realms/test/clients":
					if tc.noPortal || r.URL.Query().Get("clientId") != "dashboard-web" {
						_ = json.NewEncoder(w).Encode([]any{})
						return
					}
					_ = json.NewEncoder(w).Encode([]map[string]string{{"id": portalUUID, "clientId": "dashboard-web"}})
				case "/admin/realms/test/users/" + user.String() + "/role-mappings/clients/" + portalUUID + "/composite":
					_ = json.NewEncoder(w).Encode(names(tc.portalRoles))
				default:
					t.Errorf("unexpected request %s", r.URL)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			repo := NewUserRepository(keycloak.NewAdminClient(server.URL, "test", "fixture-admin", "fixture-secret"), nil, nil, logger.Logger{})
			got, err := repo.IsPortalAdmin(context.Background(), user)
			if err != nil || got != tc.want {
				t.Fatalf("IsPortalAdmin = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

// A new email address is not verified until its owner verifies it, even when
// the edit form sends the old "verified" value back.
func TestChangingTheEmailClearsVerification(t *testing.T) {
	verified := true
	for _, tc := range []struct {
		name, email string
		want        bool
	}{
		{"new address", "someone-else@example.invalid", false},
		{"same address, different case", "Worker@Example.invalid", true},
		{"address left out", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := uuid.New()
			repo := &statusRepository{user: models.User{ID: id.String(), Username: "worker", Email: "worker@example.invalid", Enabled: true, EmailVerified: true}}
			user, _, err := NewService(repo, nil).UpdateUserAndInvite(context.Background(), UpdateUserRequest{ID: id.String(), Email: tc.email, EmailVerified: &verified}, uuid.New())
			if err != nil || user.EmailVerified != tc.want {
				t.Fatalf("emailVerified = %v (err %v), want %v", user != nil && user.EmailVerified, err, tc.want)
			}
		})
	}
}
