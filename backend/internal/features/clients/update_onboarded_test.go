package clients

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/model"
)

// A client set up through onboarding is changed through onboarding. A plain
// edit is refused before anything reaches Keycloak, whether the client is
// enabled or not; other clients are edited as before.
func TestPlainEditsOfOnboardedClientsAreRefusedUpFront(t *testing.T) {
	onboarded := map[string]string{"portal.onboarding.profile": "public-web"}
	for _, tc := range []struct {
		name   string
		client model.Client
		code   int
		writes int
	}{
		{"enabled onboarded client", model.Client{ClientID: "workforce", Enabled: true, Attributes: onboarded}, http.StatusConflict, 0},
		{"disabled onboarded client", model.Client{ClientID: "workforce", Attributes: onboarded}, http.StatusConflict, 0},
		{"client set up by hand", model.Client{ClientID: "legacy", Enabled: true}, http.StatusOK, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &guardRepo{client: tc.client}
			gin.SetMode(gin.TestMode)
			router := gin.New()
			protected := router.Group("/api/v1")
			protected.Use(func(c *gin.Context) {
				c.Set(authz.ContextKey, authz.Context{UserID: "admin", Permissions: []authz.Permission{authz.PermissionClientsWrite}})
			})
			RegisterProtectedRoutes(protected, &Handler{service: &Service{repo: repo, cfg: guardConfig}})
			request := httptest.NewRequest(http.MethodPut, "/api/v1/clients/"+uuid.NewString(),
				strings.NewReader(`{"name":"Workforce","description":"Fixed a typo"}`))
			request.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, request)
			if w.Code != tc.code || len(repo.writes) != tc.writes {
				t.Fatalf("%d %s, writes %v", w.Code, w.Body.String(), repo.writes)
			}
			if tc.code == http.StatusConflict && !strings.Contains(w.Body.String(), "ONBOARDED_CLIENT") {
				t.Fatalf("body %s", w.Body.String())
			}
		})
	}
}
