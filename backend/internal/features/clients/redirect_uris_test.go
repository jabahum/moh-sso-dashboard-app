package clients

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/http/apierror"
	"github.com/moh-sso-dashboard/internal/model"
)

// Redirect URIs that Keycloak clients may not have: anything goes ("*"),
// plain http to a real host, a missing scheme, an empty entry, another scheme.
var refusedRedirectURIs = [][]string{
	{"*"},
	{"http://evil.example/*"},
	{"https://clims.health.go.ug/*", "http://evil.example/callback"},
	{"clims.health.go.ug/callback"},
	{" "},
	{"javascript://clims.health.go.ug/callback"},
}

// Editing a client applies the same redirect URI rules as creating one, and
// a refused list changes nothing.
func TestClientRedirectURIsAreCheckedOnUpdateAndCreate(t *testing.T) {
	ctx := context.Background()
	for _, uris := range refusedRedirectURIs {
		repo := &guardRepo{client: model.Client{ClientID: "clims"}}
		service := &Service{repo: repo, cfg: guardConfig}

		_, err := service.UpdateClient(ctx, uuid.New(), UpdateClientRequest{Name: "CLIMS", RedirectURIs: uris}, uuid.Nil)
		var apiErr *apierror.APIError
		if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusBadRequest || apiErr.Code != "INVALID_REDIRECT_URI" {
			t.Errorf("update with %q: got %v, want 400 INVALID_REDIRECT_URI", uris, err)
		}
		if len(repo.writes) != 0 {
			t.Errorf("update with %q reached Keycloak: %v", uris, repo.writes)
		}

		_, err = service.CreateClient(ctx, CreateClientRequest{Name: "New app", RedirectURIs: uris}, uuid.Nil)
		if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusBadRequest {
			t.Errorf("create with %q: got %v, want 400", uris, err)
		}
	}

	// Exact https addresses, and http on loopback for local development, are kept.
	repo := &guardRepo{client: model.Client{ClientID: "clims"}}
	service := &Service{repo: repo, cfg: guardConfig}
	ok := []string{"https://clims.health.go.ug/callback", "https://clims.health.go.ug/*", "http://localhost:5173/callback"}
	if _, err := service.UpdateClient(ctx, uuid.New(), UpdateClientRequest{Name: "CLIMS", RedirectURIs: ok}, uuid.Nil); err != nil {
		t.Fatalf("valid redirect URIs refused: %v", err)
	}
	if len(repo.writes) != 1 {
		t.Fatalf("valid update did not reach Keycloak: %v", repo.writes)
	}
}

func TestUpdatingAClientWithAWildcardRedirectAnswersBadRequest(t *testing.T) {
	repo := &guardRepo{client: model.Client{ClientID: "clims"}}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	protected := router.Group("/api/v1")
	protected.Use(func(c *gin.Context) {
		c.Set(authz.ContextKey, authz.Context{UserID: "admin", Permissions: []authz.Permission{authz.PermissionClientsWrite}})
	})
	RegisterProtectedRoutes(protected, &Handler{service: &Service{repo: repo, cfg: guardConfig}})
	w := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/api/v1/clients/"+uuid.NewString(),
		strings.NewReader(`{"name":"CLIMS","redirectUris":["*"]}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, request)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "INVALID_REDIRECT_URI") || len(repo.writes) != 0 {
		t.Fatalf("PUT with redirectUris [*]: %d %s, writes %v", w.Code, w.Body.String(), repo.writes)
	}
}
