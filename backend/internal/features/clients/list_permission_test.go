package clients

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/model"
)

type listRepo struct {
	Repository
	clients []model.Client
}

func (r *listRepo) ListClients() ([]model.Client, error) { return r.clients, nil }

// Who sees which clients on GET /clients: clients:read (or the realm admin
// role) sees them all, as it can open any of them; systems:read alone sees
// the launcher applications it has access to.
func TestTheClientListFollowsClientsReadNotTheAdminRole(t *testing.T) {
	repo := &listRepo{clients: []model.Client{
		{ClientID: "clims", Attributes: map[string]string{"portal.system": "true"}},
		{ClientID: "poesgo", Attributes: map[string]string{"portal.system": "true"}},
		{ClientID: "report-worker"},
		{ClientID: "realm-management"},
	}}
	for _, tc := range []struct {
		name        string
		permissions []authz.Permission
		admin       bool
		want        []string
	}{
		{"portal admin with clients:read", []authz.Permission{authz.PermissionClientsRead}, false, []string{"clims", "poesgo", "report-worker"}},
		{"realm admin with systems:read only", []authz.Permission{authz.PermissionSystemsRead}, true, []string{"clims", "poesgo", "report-worker"}},
		{"systems:read only", []authz.Permission{authz.PermissionSystemsRead}, false, []string{"clims"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			router := gin.New()
			protected := router.Group("/api/v1")
			protected.Use(func(c *gin.Context) {
				c.Set(authz.ContextKey, authz.Context{UserID: "u1", Permissions: tc.permissions, IsAdmin: tc.admin})
				c.Set("client_roles", map[string][]string{"clims": {"clims_access"}})
				c.Set("is_admin", tc.admin)
			})
			RegisterProtectedRoutes(protected, &Handler{service: &Service{repo: repo, cfg: guardConfig}})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/clients", nil))
			if w.Code != http.StatusOK {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			var body struct {
				Data []struct {
					ClientID string `json:"clientId"`
				} `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, client := range body.Data {
				got = append(got, client.ClientID)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("clients %v, want %v", got, tc.want)
			}
		})
	}
}
