package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/config"
)

func TestCORSUsesFrontendOriginRatherThanPath(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, environment := range []string{"development", "staging", "production"} {
		t.Run(environment, func(t *testing.T) {
			cfg := &config.Config{
				Environment:         environment,
				FrontendBaseURL:     "https://portal.example.test",
				FrontendRedirectURI: "https://portal.example.test/home?tab=mine",
			}
			router := gin.New()
			router.Use(cors.New(corsConfig(cfg)))
			router.POST("/resource", func(c *gin.Context) { c.Status(http.StatusOK) })
			for _, origin := range []string{"https://portal.example.test", "https://untrusted.example.test", "http://localhost:5173"} {
				req := httptest.NewRequest(http.MethodOptions, "/resource", nil)
				req.Header.Set("Origin", origin)
				req.Header.Set("Access-Control-Request-Method", "POST")
				res := httptest.NewRecorder()
				router.ServeHTTP(res, req)
				allowed := origin == "https://portal.example.test" || (environment == "development" && origin == "http://localhost:5173")
				if allowed {
					if res.Code != http.StatusNoContent || res.Header().Get("Access-Control-Allow-Origin") != origin || res.Header().Get("Access-Control-Allow-Credentials") != "true" {
						t.Errorf("expected credentialed preflight for %s, got %d %v", origin, res.Code, res.Header())
					}
				} else if res.Code != http.StatusForbidden {
					t.Errorf("expected forbidden origin %s, got %d", origin, res.Code)
				}
			}
		})
	}
}

func TestAllowedOriginsRejectUnsafeURLsAndDeduplicate(t *testing.T) {
	for _, raw := range []string{"*", "https://*.example.test", "/portal", "javascript:alert(1)", "https://user:pass@example.test"} {
		origins := buildAllowedOrigins(&config.Config{Environment: "production", FrontendBaseURL: raw})
		if len(origins) != 1 || origins[0] != "https://portals.health.go.ug" {
			t.Errorf("unsafe configured origin %q accepted: %v", raw, origins)
		}
	}
	origins := buildAllowedOrigins(&config.Config{
		Environment:         "production",
		FrontendBaseURL:     "https://portal.example.test",
		FrontendRedirectURI: "https://portal.example.test/callback",
	})
	if len(origins) != 2 {
		t.Fatalf("expected one configured origin plus production default, got %v", origins)
	}
}

// The CORS middleware is also the portal's guard against forged writes. The
// session cookie is SameSite=Lax, and every *.health.go.ug host is the same
// "site" (go.ug is a public suffix), so the browser sends the cookie on a POST
// from any of them. Such a request is a simple one (text/plain, no preflight),
// but browsers always add Origin to it, and an origin that is not the portal is
// refused here before any handler runs.
func TestCookieWritesFromOtherOriginsNeverReachAHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{Environment: "production", FrontendBaseURL: "https://portals.health.go.ug/"}
	router := gin.New()
	router.Use(cors.New(corsConfig(cfg)))
	reached := 0
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		router.Handle(method, "/api/v1/admin/rbac/groups/admins/members", func(c *gin.Context) {
			reached++
			c.Status(http.StatusOK)
		})
	}
	send := func(method, origin string) int {
		req := httptest.NewRequest(method, "/api/v1/admin/rbac/groups/admins/members", nil)
		req.Host = "portals.health.go.ug"
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "text/plain")
		req.AddCookie(&http.Cookie{Name: "moh_sso_session", Value: "admin-session"})
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res.Code
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, origin := range []string{"https://weak-app.health.go.ug", "http://portals.health.go.ug.evil.test", "null"} {
			if code := send(method, origin); code != http.StatusForbidden {
				t.Errorf("%s from %s: %d, want 403", method, origin, code)
			}
		}
	}
	if reached != 0 {
		t.Fatalf("a forged write reached the handler %d times", reached)
	}
	if code := send(http.MethodPost, "https://portals.health.go.ug"); code != http.StatusOK || reached != 1 {
		t.Fatalf("portal's own write: %d, reached %d", code, reached)
	}
}
