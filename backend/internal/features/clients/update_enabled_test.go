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

// savedClientRepo keeps the client the update wrote.
type savedClientRepo struct {
	guardRepo
	saved *model.Client
}

func (r *savedClientRepo) UpdateClient(c *model.Client) error {
	copied := *c
	r.saved = &copied
	return r.guardRepo.UpdateClient(c)
}

// An edit never switches a client on or off, whatever "enabled" it carries:
// that goes only through PATCH /clients/:id/toggle.
func TestEditingAClientLeavesItEnabledOrDisabled(t *testing.T) {
	for _, current := range []bool{false, true} {
		repo := &savedClientRepo{guardRepo: guardRepo{client: model.Client{ClientID: "clims", Enabled: current}}}
		gin.SetMode(gin.TestMode)
		router := gin.New()
		protected := router.Group("/api/v1")
		protected.Use(func(c *gin.Context) {
			c.Set(authz.ContextKey, authz.Context{UserID: "admin", Permissions: []authz.Permission{authz.PermissionClientsWrite}})
		})
		RegisterProtectedRoutes(protected, &Handler{service: &Service{repo: repo, cfg: guardConfig}})

		body := `{"name":"CLIMS","description":"New description","enabled":` + map[bool]string{true: "false", false: "true"}[current] + `}`
		request := httptest.NewRequest(http.MethodPut, "/api/v1/clients/"+uuid.NewString(), strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request)

		if w.Code != http.StatusOK || repo.saved == nil {
			t.Fatalf("enabled=%v: %d %s", current, w.Code, w.Body.String())
		}
		if repo.saved.Enabled != current {
			t.Errorf("edit changed enabled from %v to %v", current, repo.saved.Enabled)
		}
		if repo.saved.Description != "New description" {
			t.Errorf("description not saved: %q", repo.saved.Description)
		}
	}
}
