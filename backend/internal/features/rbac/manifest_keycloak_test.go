package rbac

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/authz"
)

type manifestKeycloakTestRepository struct {
	keycloakRolesTestRepository
}

func (r *manifestKeycloakTestRepository) HasApplicationManifest(context.Context, string) (bool, error) {
	return false, nil
}

func (r *manifestKeycloakTestRepository) ReviewManifest(_ context.Context, manifest ApplicationManifest, input UpsertSystemInput, _ string, _ bool, _ string) (ManifestPreview, error) {
	return ManifestPreview{Manifest: manifest, Operation: "create", After: input, AccessRoles: manifest.Spec.Access.Roles, Warnings: []string{}, ReviewToken: "token"}, nil
}

func (r *manifestKeycloakTestRepository) LoadApplicationManifest(context.Context, string) (ApplicationManifest, error) {
	return ApplicationManifest{}, nil
}

func manifestKeycloakRequest(t *testing.T, keycloakClients map[string][]string, path string, permissions []authz.Permission) (map[string]any, *fakeKeycloakRoles) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "infra", "applications", "partners-portal", "development.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	repo := &manifestKeycloakTestRepository{}
	roles := &fakeKeycloakRoles{clients: keycloakClients}
	service := NewService(repo)
	service.ConfigureManifests("development", nil)
	service.SetKeycloakClientRoles(roles)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(authz.ContextKey, authz.Context{UserID: "admin", IsAdmin: true, Permissions: permissions})
	})
	RegisterAdminRoutes(router.Group("/api/v1/admin"), NewHandler(service), nil)
	body, _ := json.Marshal(map[string]string{"document": string(raw), "reviewToken": "token"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/rbac/application-manifests/"+path, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", path, res.Code, res.Body.String())
	}
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope.Data, roles
}

func manifestAdmin() []authz.Permission {
	return []authz.Permission{authz.PermissionRBACRead, authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite, authz.PermissionClientsWrite}
}

func TestManifestPreviewReportsMissingKeycloakRolesAndImportCreatesThem(t *testing.T) {
	preview, roles := manifestKeycloakRequest(t, map[string][]string{"partners": {}}, "preview", manifestAdmin())
	keycloakStatus := preview["keycloak"].(map[string]any)
	if keycloakStatus["clientExists"] != true || len(keycloakStatus["missingRoles"].([]any)) != 1 {
		t.Fatalf("preview status %+v", keycloakStatus)
	}
	if !strings.Contains(strings.Join(anyStrings(preview["warnings"]), "\n"), "Importing creates the missing Keycloak client roles: partners_portal_access") {
		t.Fatalf("warnings %v", preview["warnings"])
	}
	if len(roles.clients["partners"]) != 0 {
		t.Fatal("preview created roles")
	}

	imported, roles := manifestKeycloakRequest(t, map[string][]string{"partners": {}}, "import", manifestAdmin())
	if got := anyStrings(imported["keycloak"].(map[string]any)["createdRoles"]); !slices.Equal(got, []string{"partners_portal_access"}) {
		t.Fatalf("created %v", got)
	}
	if !slices.Equal(roles.clients["partners"], []string{"partners_portal_access"}) {
		t.Fatalf("Keycloak roles %v", roles.clients["partners"])
	}
}

func TestManifestImportWithoutTheKeycloakClientCreatesNothing(t *testing.T) {
	imported, roles := manifestKeycloakRequest(t, map[string][]string{}, "import", manifestAdmin())
	if imported["keycloak"].(map[string]any)["clientExists"] != false {
		t.Fatalf("status %+v", imported["keycloak"])
	}
	if !strings.Contains(strings.Join(anyStrings(imported["warnings"]), "\n"), `Keycloak has no client "partners" yet`) {
		t.Fatalf("warnings %v", imported["warnings"])
	}
	if len(roles.clients) != 0 {
		t.Fatal("import created a client")
	}
}

func TestManifestImportWithoutClientsWriteOnlyReportsMissingRoles(t *testing.T) {
	permissions := []authz.Permission{authz.PermissionRBACRead, authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite}
	imported, roles := manifestKeycloakRequest(t, map[string][]string{"partners": {}}, "import", permissions)
	if len(roles.clients["partners"]) != 0 {
		t.Fatal("roles created without clients:write")
	}
	if !strings.Contains(strings.Join(anyStrings(imported["warnings"]), "\n"), "lacks the access roles partners_portal_access") {
		t.Fatalf("warnings %v", imported["warnings"])
	}
}

func anyStrings(value any) []string {
	items, _ := value.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.(string))
	}
	return out
}
