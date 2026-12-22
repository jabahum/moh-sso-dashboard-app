package notifications

import (
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/authz"
)

func viewerFor(t *testing.T, authContext *authz.Context) ([]string, bool) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if authContext != nil {
		c.Set(authz.ContextKey, *authContext)
	}
	viewer, ok := notificationViewer(c)
	return viewer.Audiences, ok
}

func TestNotificationViewerAudiences(t *testing.T) {
	got, ok := viewerFor(t, &authz.Context{
		UserID:      "u-1",
		RealmRoles:  []string{"admin", " ", "user", "admin"},
		Permissions: []authz.Permission{"documents:write", "notifications:read"},
		IsAdmin:     true,
	})
	want := []string{"user:u-1", "role:admin", "role:user", "permission:documents:write", "permission:notifications:read"}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("admin audiences = %v, want %v", got, want)
	}

	got, ok = viewerFor(t, &authz.Context{UserID: "u-2", Permissions: []authz.Permission{"systems:read"}})
	want = []string{"user:u-2", "role:user", "permission:systems:read"}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("user audiences = %v, want %v", got, want)
	}
}

func TestNotificationViewerNeedsSignIn(t *testing.T) {
	if _, ok := viewerFor(t, nil); ok {
		t.Fatal("no auth context should have no viewer")
	}
	if _, ok := viewerFor(t, &authz.Context{UserID: "  "}); ok {
		t.Fatal("a blank user ID should have no viewer")
	}
}
