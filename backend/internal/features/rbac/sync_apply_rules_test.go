package rbac

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/moh-sso-dashboard/internal/authz"
	systemrbac "github.com/moh-sso-dashboard/internal/features/system_rbac"
)

// syncRulesRepository records which systems a sync writes and whether it
// replaced group members.
type syncRulesRepository struct {
	*testRBACRepository
	manifestManaged map[string]bool
	upserted        []string
	memberWrites    int
}

func (r *syncRulesRepository) UpsertSystem(_ context.Context, input UpsertSystemInput) (System, error) {
	r.upserted = append(r.upserted, input.ClientID)
	return System{ClientID: input.ClientID}, nil
}
func (r *syncRulesRepository) ReplaceGroupMembers(ctx context.Context, groupID string, members []GroupMember) error {
	r.memberWrites++
	return r.testRBACRepository.ReplaceGroupMembers(ctx, groupID, members)
}
func (r *syncRulesRepository) HasApplicationManifest(_ context.Context, clientID string) (bool, error) {
	return r.manifestManaged[clientID], nil
}
func (r *syncRulesRepository) ReviewManifest(context.Context, ApplicationManifest, UpsertSystemInput, string, bool, string) (ManifestPreview, error) {
	return ManifestPreview{}, nil
}
func (r *syncRulesRepository) LoadApplicationManifest(context.Context, string) (ApplicationManifest, error) {
	return ApplicationManifest{}, nil
}

const exportGroups = `"groups":[{"name":"MOH","subGroups":[{"name":"Lab"}]}]`

func exportWith(users string) []byte {
	return []byte(`{
		"roles":{"client":{"dashboard-web":[{"name":"portal_user"}],"clims":[{"name":"clims_access"}],"pilot":[{"name":"pilot_access"}]}},
		"clients":[
			{"clientId":"dashboard-web","enabled":false,"attributes":{"portal.system":"true","ui.systemType":"external","ui.launchUrl":"https://elsewhere.example"}},
			{"clientId":"clims","enabled":true,"attributes":{"portal.system":"true"}},
			{"clientId":"pilot","enabled":true,"attributes":{"portal.system":"true"}}
		],
		` + exportGroups + users + `}`)
}

// A Keycloak partial export lists no users: its groups keep their members.
func TestAnExportWithoutUsersKeepsGroupMembers(t *testing.T) {
	for _, tc := range []struct {
		name  string
		users string
		want  int
	}{
		{"partial export", "", 0},
		{"full export", `,"users":[]`, 2},
	} {
		repo := &syncRulesRepository{testRBACRepository: newTestRBACRepository()}
		if _, err := NewService(repo).ApplyRealmExportSync(context.Background(), exportWith(tc.users)); err != nil {
			t.Fatal(err)
		}
		if repo.memberWrites != tc.want {
			t.Fatalf("%s: %d member writes, want %d", tc.name, repo.memberWrites, tc.want)
		}
	}
}

// A sync never rewrites a manifest-imported application or the portal's own.
func TestASyncLeavesManifestAndPortalApplicationsAlone(t *testing.T) {
	repo := &syncRulesRepository{testRBACRepository: newTestRBACRepository(), manifestManaged: map[string]bool{"clims": true}}
	service := NewService(repo)
	service.SetProtectedClients(func(id string) bool { return id == "dashboard-web" })
	if _, err := service.ApplyRealmExportSync(context.Background(), exportWith("")); err != nil {
		t.Fatal(err)
	}
	if len(repo.upserted) != 1 || repo.upserted[0] != "pilot" {
		t.Fatalf("sync wrote %v; want only pilot", repo.upserted)
	}
}

func TestApplyingASyncNeedsRolesWrite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(authz.ContextKey, authz.Context{UserID: "u", Permissions: []authz.Permission{authz.PermissionRBACRead, authz.PermissionRBACWrite}})
	})
	RegisterAdminRoutes(router.Group("/api/v1/admin"), NewHandler(NewService(newTestRBACRepository())), nil)
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/rbac/sync/apply", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("%d %s", res.Code, res.Body.String())
	}
}

// rolesSeenRepository already holds pilot_access and records role writes.
type rolesSeenRepository struct {
	*syncRulesRepository
	roleWrites []string
}

func (r *rolesSeenRepository) ListSystemRoles(_ context.Context, clientID string) ([]SystemRole, error) {
	if clientID == "pilot" {
		return []SystemRole{{ClientID: "pilot", Name: "pilot_access", Enabled: false}}, nil
	}
	return nil, nil
}
func (r *rolesSeenRepository) UpsertSystemRole(_ context.Context, clientID string, input RoleInput) (SystemRole, error) {
	r.roleWrites = append(r.roleWrites, clientID+"/"+input.Name)
	return SystemRole{ID: input.Name, ClientID: clientID, Name: input.Name}, nil
}

// At startup a realm export adds only roles new to the portal, like the live
// sync: a role an administrator switched off stays off. From the console it
// applies every role.
func TestAStartupRealmExportLeavesExistingRolesAlone(t *testing.T) {
	for _, tc := range []struct {
		name string
		ctx  context.Context
		want int
	}{
		{"startup", systemrbac.WithStartupDiscovery(context.Background()), 2},
		{"console", context.Background(), 3},
	} {
		repo := &rolesSeenRepository{syncRulesRepository: &syncRulesRepository{testRBACRepository: newTestRBACRepository()}}
		if _, err := NewService(repo).ApplyRealmExportSync(tc.ctx, exportWith("")); err != nil {
			t.Fatal(err)
		}
		if len(repo.roleWrites) != tc.want {
			t.Fatalf("%s: role writes %v, want %d", tc.name, repo.roleWrites, tc.want)
		}
		if tc.name == "startup" && strings.Contains(strings.Join(repo.roleWrites, ","), "pilot/pilot_access") {
			t.Fatalf("startup rewrote an existing role: %v", repo.roleWrites)
		}
	}
}
