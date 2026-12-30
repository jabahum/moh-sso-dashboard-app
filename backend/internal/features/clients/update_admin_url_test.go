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

// adminURLRepo keeps the client the update wrote.
type adminURLRepo struct {
	guardRepo
	saved *model.Client
}

func (r *adminURLRepo) UpdateClient(c *model.Client) error {
	copied := *c
	r.saved = &copied
	return r.guardRepo.UpdateClient(c)
}

// An edit that leaves out adminUrl keeps the client's admin URL, where
// Keycloak sends back-channel logout; sending one changes it, "" clears it.
func TestEditingAClientKeepsItsAdminURLUnlessSent(t *testing.T) {
	const current = "https://clims.health.go.ug/backchannel"
	for body, want := range map[string]string{
		`{"name":"CLIMS","description":"Fixed a typo"}`:                    current,
		`{"name":"CLIMS","adminUrl":null}`:                                 current,
		`{"name":"CLIMS","adminUrl":" https://clims.health.go.ug/admin "}`: "https://clims.health.go.ug/admin",
		`{"name":"CLIMS","adminUrl":""}`:                                   "",
	} {
		repo := &adminURLRepo{guardRepo: guardRepo{client: model.Client{ClientID: "clims", AdminURL: current}}}
		gin.SetMode(gin.TestMode)
		router := gin.New()
		protected := router.Group("/api/v1")
		protected.Use(func(c *gin.Context) {
			c.Set(authz.ContextKey, authz.Context{UserID: "admin", Permissions: []authz.Permission{authz.PermissionClientsWrite}})
		})
		RegisterProtectedRoutes(protected, &Handler{service: &Service{repo: repo, cfg: guardConfig}})

		request := httptest.NewRequest(http.MethodPut, "/api/v1/clients/"+uuid.NewString(), strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request)

		if w.Code != http.StatusOK || repo.saved == nil {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body.String())
		}
		if repo.saved.AdminURL != want {
			t.Errorf("%s: admin URL %q, want %q", body, repo.saved.AdminURL, want)
		}
	}
}
