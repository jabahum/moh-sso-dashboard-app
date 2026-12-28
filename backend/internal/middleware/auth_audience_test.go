package middleware

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/moh-sso-dashboard/internal/config"
)

func unsignedToken(claims map[string]any) string {
	part := func(v any) string {
		data, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(data)
	}
	return part(map[string]string{"alg": "RS256", "typ": "JWT"}) + "." + part(claims) + ".c2lnbmF0dXJl"
}

func TestOnlyThePortalWebClientsTokensAreAccepted(t *testing.T) {
	cfg := &config.Config{KeycloakWebClientID: "dashboard-web"}
	for azp, want := range map[string]bool{"dashboard-web": true, "clims": false, "poesgo": false, "clims-portal": false, "": false} {
		claims := map[string]any{"sub": "admin-1"}
		if azp != "" {
			claims["azp"] = azp
		}
		if got := tokenIssuedToPortal(unsignedToken(claims), cfg); got != want {
			t.Errorf("azp %q: %v, want %v", azp, got, want)
		}
	}
	if tokenIssuedToPortal(unsignedToken(map[string]any{"azp": "dashboard-web"}), nil) {
		t.Error("accepted without a configured web client")
	}
}

// A token issued to another application is refused before Keycloak is asked
// about it (the nil Keycloak client would panic if it were reached).
func TestAnotherApplicationsTokenIsRefusedOnThePortalAPI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	reached := false
	router.DELETE("/api/v1/admin/users/:id", ExtractAuthContext(nil, nil, nil, &config.Config{KeycloakWebClientID: "dashboard-web"}),
		func(c *gin.Context) { reached = true; c.Status(http.StatusNoContent) })
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/users/42", nil)
	req.Header.Set("Authorization", "Bearer "+unsignedToken(map[string]any{"sub": "admin-1", "azp": "clims", "realm_access": map[string]any{"roles": []string{"admin"}}}))
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized || !strings.Contains(res.Body.String(), "TOKEN_NOT_FOR_PORTAL") || reached {
		t.Fatalf("CLIMS token on the portal API: %d %s, reached %v", res.Code, res.Body.String(), reached)
	}
}
