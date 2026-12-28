package platform

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/identityreconcile"
)

// Through the admin API a credential reference may only name the sync
// client's own secret, never another variable or a file of the backend.
func TestIdentitySyncAdminCredentialReferences(t *testing.T) {
	for ref, want := range map[string]int{
		"keycloak:alerts-identity-sync":     200,
		"env:ALERTS_SYNC_CLIENT_SECRET":     200,
		"env:KEYCLOAK_ADMIN_CLIENT_SECRET":  400,
		"env:CLIMS_SYNC_CLIENT_SECRET":      400,
		"file:/run/secrets/keycloak_admin":  400,
		"file:/etc/moh-sso/alerts-sync.txt": 400,
	} {
		registry := &fakeIdentitySync{}
		router := identitySyncRouter(registry, authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite)
		code, body := identitySyncRequest(router, "PUT", validIdentitySyncBody(func(b map[string]any) { b["credentialRef"] = ref }))
		if code != want {
			t.Errorf("%s: %d %s, want %d", ref, code, body, want)
		}
		if want == 400 && (!strings.Contains(body, "IDENTITY_SYNC_CREDENTIAL_REF") || len(registry.saved) != 0) {
			t.Errorf("%s: %s, saved %v", ref, body, registry.saved)
		}
	}

	// A reference an operator set with the CLI is kept when the integration is
	// saved again from the admin UI.
	stored := identityreconcile.Integration{ApplicationClientID: "alerts", SyncClientID: "alerts-identity-sync", CredentialRef: "file:/etc/moh-sso/alerts-sync.txt"}
	registry := &fakeIdentitySync{stored: &stored}
	router := identitySyncRouter(registry, authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite)
	if code, body := identitySyncRequest(router, "PUT", validIdentitySyncBody(func(b map[string]any) { b["credentialRef"] = stored.CredentialRef })); code != 200 {
		t.Fatalf("stored CLI reference: %d %s", code, body)
	}
	if code, _ := identitySyncRequest(router, "PUT", validIdentitySyncBody(func(b map[string]any) { b["credentialRef"] = "file:/run/secrets/keycloak_admin" })); code != 400 {
		t.Fatalf("changed file reference accepted: %d", code)
	}
}

func TestIdentitySyncAdminRefusesThePortalsOwnClients(t *testing.T) {
	registry := &fakeIdentitySync{saveErr: identityreconcile.ErrReservedClient}
	router := identitySyncRouter(registry, authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite)
	code, body := identitySyncRequest(router, "PUT", validIdentitySyncBody(func(b map[string]any) {
		b["syncClientId"], b["credentialRef"] = "dashboard-admin", "keycloak:dashboard-admin"
	}))
	if code != 400 || !strings.Contains(body, "IDENTITY_SYNC_RESERVED_CLIENT") {
		t.Fatalf("dashboard-admin as sync client: %d %s", code, body)
	}
}

func TestBindingRefusesThePortalsOwnClients(t *testing.T) {
	repo := &savingRepository{}
	router := gin.New()
	protected := router.Group("/api/v1")
	protected.Use(func(c *gin.Context) {
		c.Set(authz.ContextKey, authz.Context{UserID: "operator-1", Permissions: opsPermissions})
		c.Set("user_id", "operator-1")
	})
	h := &Handler{Repository: repo, Verifier: testVerifier{token: validToken()}, ReservedClients: map[string]bool{"dashboard-admin": true, "realm-management": true}}
	RegisterRoutes(router.Group("/api/v1"), protected, h, nil)
	bind := func(client string) (int, string) {
		body, _ := json.Marshal(map[string]any{"subject": "00000000-0000-4000-8000-000000000001", "scopes": []string{}, "enabled": true, "reason": "CHG-1"})
		req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/platform/applications/alerts/identities/"+client, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	for _, client := range []string{"dashboard-admin", "realm-management"} {
		if code, body := bind(client); code != 400 || !strings.Contains(body, "IDENTITY_SYNC_RESERVED_CLIENT") {
			t.Errorf("%s: %d %s", client, code, body)
		}
	}
	if code, body := bind("alerts-identity-sync"); code != 200 || len(repo.saved) != 1 {
		t.Fatalf("application client: %d %s, saved %d", code, body, len(repo.saved))
	}
}
