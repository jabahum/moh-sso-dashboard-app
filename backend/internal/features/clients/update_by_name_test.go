package clients

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/model"
)

// PUT /clients/:id takes the client's internal UUID, like every other client
// route. A name, known or not, is a 400 and reaches nothing.
func TestUpdatingAClientByNameIsRefused(t *testing.T) {
	for _, id := range []string{"does-not-exist", "clims", "00000000-0000-0000-0000-000000000000"} {
		repo := &guardRepo{client: model.Client{ClientID: "clims"}}
		gin.SetMode(gin.TestMode)
		router := gin.New()
		protected := router.Group("/api/v1")
		protected.Use(func(c *gin.Context) {
			c.Set(authz.ContextKey, authz.Context{UserID: "admin", Permissions: []authz.Permission{authz.PermissionClientsWrite}})
		})
		RegisterProtectedRoutes(protected, &Handler{service: &Service{repo: repo, cfg: guardConfig}})

		request := httptest.NewRequest(http.MethodPut, "/api/v1/clients/"+id, strings.NewReader(`{"name":"CLIMS"}`))
		request.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request)

		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "INVALID_UUID") || len(repo.writes) != 0 {
			t.Errorf("PUT /clients/%s: %d %s, writes %v", id, w.Code, w.Body.String(), repo.writes)
		}
	}
}
