package rbac

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/authz"
)

// putSystem saves application settings the way the admin screens do.
func putSystem(t *testing.T, service *Service, clientID string, body map[string]any) System {
	t.Helper()
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", "admin")
		c.Set(authz.ContextKey, authz.Context{UserID: "admin", Permissions: []authz.Permission{authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite}})
	})
	r.PUT("/systems/:clientId", NewHandler(service).UpdateSystem)
	raw, _ := json.Marshal(body)
	response := httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/systems/"+clientID, bytes.NewReader(raw)))
	var reply struct{ Data System }
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &reply) != nil {
		t.Fatalf("save %s: %d %s", clientID, response.Code, response.Body.String())
	}
	return reply.Data
}

func liveSettings(extra map[string]any) map[string]any {
	body := map[string]any{
		"displayName": "Reports", "launchUrl": "/apps/reports", "systemType": "platform",
		"launchMode": "internal", "displayInLauncher": true, "displayInSideNav": true, "enabled": true,
		"navigation":             `[{"id":"home","label":"Home","path":"/apps/reports"}]`,
		"authenticatedLaunchUrl": "https://reports.example.org/signed-in",
	}
	for key, value := range extra {
		body[key] = value
	}
	return body
}

func TestLiveApplicationSettings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := migratedRegistry(t)
	service := NewService(NewRepository(db))
	putSystem(t, service, "reports", liveSettings(nil))
	if _, err := db.Exec(`UPDATE ihp_systems SET lifecycle_managed = TRUE, lifecycle_status = 'active', enabled = TRUE WHERE client_id = 'reports'`); err != nil {
		t.Fatal(err)
	}

	// Where the portal shows it is not how it launches: it stays live.
	if got := putSystem(t, service, "reports", liveSettings(map[string]any{"railPlacement": "more"})); got.LifecycleStatus != "active" || !got.Enabled || got.RailPlacement != "more" {
		t.Fatalf("rail placement took the application offline: %+v", got)
	}

	// Navigation and the signed-in URL can be cleared (as switching to External needs).
	cleared := putSystem(t, service, "reports", liveSettings(map[string]any{"navigation": "", "authenticatedLaunchUrl": "", "displayInSideNav": false}))
	if cleared.Navigation != "" || cleared.AuthenticatedLaunchURL != "" {
		t.Fatalf("not cleared: %+v", cleared)
	}
	// A real configuration change still sends it back for review.
	if cleared.LifecycleStatus != "configured" || cleared.Enabled {
		t.Fatalf("clearing navigation is a configuration change: %+v", cleared)
	}

	// A caller that leaves the keys out (sync, seed) keeps the stored values.
	putSystem(t, service, "reports", liveSettings(nil))
	if _, err := NewRepository(db).UpsertSystem(context.Background(), UpsertSystemInput{
		ClientID: "reports", DisplayName: "Reports", LaunchURL: "/apps/reports", SystemType: "platform", LaunchMode: "internal",
		DisplayInLauncher: boolPointer(true), DisplayInSideNav: boolPointer(true), IntegrationType: "hosted_module", ContractVersion: "1",
	}); err != nil {
		t.Fatal(err)
	}
	kept, err := NewRepository(db).GetSystem(context.Background(), "reports")
	if err != nil || kept.Navigation == "" || kept.AuthenticatedLaunchURL == "" {
		t.Fatalf("a save without the keys dropped them: %+v %v", kept.System, err)
	}
}

func TestRolePermissionsSaveTogether(t *testing.T) {
	db := migratedRegistry(t)
	ctx := context.Background()
	service := NewService(NewRepository(db))
	if _, err := db.Exec(`INSERT INTO ihp_systems (client_id, display_name) VALUES ('reports', 'Reports')`); err != nil {
		t.Fatal(err)
	}
	role, err := service.CreateSystemRole(ctx, "reports", RoleInput{Name: "reports_viewer"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ihp_permissions (permission_key) SELECT 'reports:p' || n FROM generate_series(1, 40) n`); err != nil {
		t.Fatal(err)
	}
	var keys []string
	rows, err := db.Query(`SELECT permission_key FROM ihp_permissions WHERE permission_key LIKE 'reports:p%' ORDER BY permission_key`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var key string
		_ = rows.Scan(&key)
		keys = append(keys, key)
	}
	rows.Close()
	if len(keys) < 40 {
		t.Fatalf("need 40 permissions, have %d", len(keys))
	}

	// Forty changes in one save, more than the per-request limit allows one by one.
	saved, err := service.ChangeSystemRolePermissions(ctx, role.ID, RolePermissionChanges{Assign: keys})
	if err != nil || len(saved.Permissions) != 40 {
		t.Fatalf("assign 40: %d %v", len(saved.Permissions), err)
	}
	// One unknown key refuses the whole save: nothing half-applied.
	if _, err := service.ChangeSystemRolePermissions(ctx, role.ID, RolePermissionChanges{Remove: keys[:5], Assign: []string{"no:such"}}); err == nil {
		t.Fatal("an unknown permission was accepted")
	}
	if current, _ := NewRepository(db).GetSystemRole(ctx, role.ID); len(current.Permissions) != 40 {
		t.Fatalf("a refused save changed %d permissions", 40-len(current.Permissions))
	}
	saved, err = service.ChangeSystemRolePermissions(ctx, role.ID, RolePermissionChanges{Remove: keys[:10]})
	if err != nil || len(saved.Permissions) != 30 {
		t.Fatalf("remove 10: %d %v", len(saved.Permissions), err)
	}
	var audits int
	if err := db.QueryRow(`SELECT COUNT(*) FROM ihp_rbac_audit_events WHERE action LIKE 'system_role.permission_%'`).Scan(&audits); err != nil || audits != 50 {
		t.Fatalf("each change audited: %d %v", audits, err)
	}
}
