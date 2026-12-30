package clients

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/config"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
)

// guardRepo records every write; a refused write must leave it empty.
type guardRepo struct {
	Repository
	client model.Client
	writes []string
}

func (r *guardRepo) GetClientByID(uuid.UUID) (*model.Client, error) { c := r.client; return &c, nil }
func (r *guardRepo) UpdateClient(*model.Client) error {
	r.writes = append(r.writes, "update")
	return nil
}
func (r *guardRepo) DeleteClient(uuid.UUID) error { r.writes = append(r.writes, "delete"); return nil }
func (r *guardRepo) ToggleClientEnabled(context.Context, uuid.UUID, bool) error {
	r.writes = append(r.writes, "toggle")
	return nil
}
func (r *guardRepo) RegenerateClientSecret(context.Context, uuid.UUID) (string, error) {
	r.writes = append(r.writes, "secret")
	return "new", nil
}
func (r *guardRepo) ClientSessions(context.Context, uuid.UUID, int, int) ([]keycloak.Session, error) {
	r.writes = append(r.writes, "sessions")
	return nil, nil
}
func (r *guardRepo) CreateClientRole(context.Context, uuid.UUID, *model.CreateClientRoleRequest) error {
	r.writes = append(r.writes, "create-role")
	return nil
}
func (r *guardRepo) DeleteClientRole(context.Context, uuid.UUID, string) error {
	r.writes = append(r.writes, "delete-role")
	return nil
}

var guardConfig = &config.Config{
	KeycloakWebClientID:      "dashboard-web",
	KeycloakAdminClientID:    "dashboard-admin",
	PlatformAuthClientID:     "portal-platform-introspection",
	HealthBIKeycloakClientID: "report-scheduler-worker",
}

func clientWrites(s *Service, id uuid.UUID) map[string]error {
	ctx := context.Background()
	_, update := s.UpdateClient(ctx, id, UpdateClientRequest{Name: "Renamed"}, uuid.Nil)
	_, secret := s.RotateClientSecret(ctx, id)
	_, logout := s.EndClientSessions(ctx, id)
	return map[string]error{
		"update":      update,
		"toggle":      s.ToggleClientEnabled(ctx, id, false, uuid.Nil),
		"delete":      s.DeleteClient(ctx, id, uuid.Nil),
		"secret":      secret,
		"logout":      logout,
		"create-role": s.CreateClientRole(ctx, id, &model.CreateClientRoleRequest{Role: "extra"}, uuid.Nil),
		"delete-role": s.DeleteClientRole(ctx, id, "extra", uuid.Nil),
	}
}

// The clients API must not change, disable, delete, sign out or rotate the
// secret of a client the portal itself depends on, or one Keycloak owns.
func TestPortalAndKeycloakClientsCannotBeChanged(t *testing.T) {
	for _, clientID := range []string{"dashboard-web", "dashboard-admin", "portal-platform-introspection",
		"report-scheduler-worker", "realm-management", "admin-cli"} {
		repo := &guardRepo{client: model.Client{ClientID: clientID}}
		for action, err := range clientWrites(&Service{repo: repo, cfg: guardConfig}, uuid.New()) {
			if !errors.Is(err, ErrProtectedClient) {
				t.Errorf("%s %s: want ErrProtectedClient, got %v", action, clientID, err)
			}
		}
		if len(repo.writes) != 0 {
			t.Errorf("%s: writes reached Keycloak: %v", clientID, repo.writes)
		}
	}

	// Connected applications are still managed as before.
	repo := &guardRepo{client: model.Client{ClientID: "clims"}}
	for action, err := range clientWrites(&Service{repo: repo, cfg: guardConfig}, uuid.New()) {
		if errors.Is(err, ErrProtectedClient) {
			t.Errorf("%s clims: refused", action)
		}
	}
	if len(repo.writes) != 7 {
		t.Errorf("clims writes: %v", repo.writes)
	}
}

func TestRotatingThePortalWebClientSecretAnswersForbidden(t *testing.T) {
	repo := &guardRepo{client: model.Client{ClientID: "dashboard-web"}}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	protected := router.Group("/api/v1")
	protected.Use(func(c *gin.Context) {
		c.Set(authz.ContextKey, authz.Context{UserID: "admin", Permissions: []authz.Permission{authz.PermissionClientsWrite}})
	})
	RegisterProtectedRoutes(protected, &Handler{service: &Service{repo: repo, cfg: guardConfig}})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/clients/"+uuid.NewString()+"/secret", nil))
	if w.Code != http.StatusForbidden || len(repo.writes) != 0 {
		t.Fatalf("rotate dashboard-web: %d %s, writes %v", w.Code, w.Body.String(), repo.writes)
	}
}
