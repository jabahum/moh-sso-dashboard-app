package clients

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
)

type existingRoleRepo struct{ guardRepo }

func (r *existingRoleRepo) CreateClientRole(context.Context, uuid.UUID, *model.CreateClientRoleRequest) error {
	return fmt.Errorf("%w: %q", keycloak.ErrClientRoleExists, "clims_access")
}

// Creating a role the client already has is a 409, not "created": the
// notification and admin email for a new role are not sent.
func TestCreatingAClientRoleThatExistsAnswersConflict(t *testing.T) {
	repo := &existingRoleRepo{guardRepo{client: model.Client{ClientID: "clims"}}}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	admin := router.Group("/api/v1/admin")
	admin.Use(func(c *gin.Context) {
		c.Set(authz.ContextKey, authz.Context{UserID: "admin", Permissions: []authz.Permission{authz.PermissionClientsRolesWrite}})
	})
	// No notification service: reaching the "created" notification would panic.
	RegisterAdminRoutes(admin, &Handler{service: &Service{repo: repo, cfg: guardConfig}})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/clients/"+uuid.NewString()+"/roles",
		strings.NewReader(`{"role":"clims_access"}`))
	request.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, request)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "ROLE_EXISTS") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
