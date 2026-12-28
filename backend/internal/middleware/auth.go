package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/mohuganda/moh-sso-dashboard/backend/core"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/config"
	"github.com/moh-sso-dashboard/internal/features/authsession"
	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/observability"
	"github.com/moh-sso-dashboard/internal/utils"
)

func ExtractAuthContext(
	kc *keycloak.Client,
	sessions *authsession.Store,
	resolver authz.PermissionResolver,
	cfg *config.Config,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		// LOCAL DEV ONLY: DEV_AUTH_BYPASS=true skips Keycloak entirely.
		if DevAuthBypassEnabled(cfg) {
			applyDevBypass(c, resolver)
			return
		}

		accessToken := extractAccessToken(c, sessions)
		if accessToken == "" {
			abortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing token")
			return
		}
		if !tokenIssuedToPortal(accessToken, cfg) {
			abortWithError(c, http.StatusUnauthorized, "TOKEN_NOT_FOR_PORTAL", "the token was issued to another application")
			return
		}

		user, err := kc.Me(accessToken)
		if err != nil {
			abortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "invalid user session")
			return
		}

		authContext := authz.NewContextForIdentity(c.Request.Context(), resolver,
			core.Identity{Subject: user.ID, RealmRoles: user.RealmRoles, ClientRoles: user.ClientRoles})

		// Keycloak accepted the token above, so its azp claim can name the
		// calling application in audit events.
		if clientID := utils.TokenClientID(accessToken); clientID != "" {
			c.Set("client_id", clientID)
			c.Request = c.Request.WithContext(observability.WithClientID(c.Request.Context(), clientID))
		}

		c.Set("access_token", accessToken)
		c.Set(authz.ContextKey, authContext)
		c.Set("user", user)
		c.Set("user_id", user.ID)
		c.Set("health_context", map[string]string{"district": user.District, "facility": user.Facility})
		c.Set("client_roles", authContext.ClientRoles)
		c.Set("realm_roles", authContext.RealmRoles)
		c.Set("permissions", authContext.Permissions)
		c.Set("systems", authContext.AccessibleSystems)
		c.Set("accessible_systems", authContext.AccessibleSystemDetails)
		c.Set("is_admin", authContext.IsAdmin)
		c.Set("is_user", authContext.IsUser)

		c.Next()
	}
}

func RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists || userID == "" {
			abortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
			return
		}

		c.Next()
	}
}

func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if authContext, ok := authz.FromGin(c); ok && authContext.IsAdmin {
			c.Next()
			return
		}

		isAdmin, exists := c.Get("is_admin")
		if !exists {
			abortWithError(c, http.StatusForbidden, "FORBIDDEN", "admin access required")
			return
		}

		admin, ok := isAdmin.(bool)
		if !ok || !admin {
			abortWithError(c, http.StatusForbidden, "FORBIDDEN", "admin access required")
			return
		}

		c.Next()
	}
}

func RequirePermission(permission authz.Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		authContext, ok := authz.FromGin(c)
		if !ok {
			abortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
			return
		}

		if !authContext.HasPermission(permission) {
			abortWithError(c, http.StatusForbidden, "FORBIDDEN", fmt.Sprintf("permission required: %s", permission))
			return
		}

		c.Next()
	}
}

func RequireAnyPermission(permissions ...authz.Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		authContext, ok := authz.FromGin(c)
		if !ok {
			abortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
			return
		}

		if !authContext.HasAnyPermission(permissions...) {

			abortWithError(c, http.StatusForbidden, "FORBIDDEN", fmt.Sprintf("one of these permissions is required: %s", strings.Join(permissionNames(permissions), ", ")))
			return
		}

		c.Next()
	}
}

func RequireAllPermissions(permissions ...authz.Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		authContext, ok := authz.FromGin(c)
		if !ok {
			abortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
			return
		}

		missing := core.MissingPermissions(authContext.Permissions, permissions...)
		if len(missing) > 0 {
			abortWithError(c, http.StatusForbidden, "FORBIDDEN", fmt.Sprintf("missing required permissions: %s", strings.Join(permissionNames(missing), ", ")))
			return
		}

		c.Next()
	}
}

func permissionNames(permissions []authz.Permission) []string {
	names := make([]string, len(permissions))
	for i, permission := range permissions {
		names[i] = string(permission)
	}
	return names
}

func RequireSystem(systemClientID string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authContext, ok := authz.FromGin(c)
		if !ok {
			abortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
			return
		}

		if !authContext.HasSystem(systemClientID) {
			abortWithError(c, http.StatusForbidden, "FORBIDDEN", fmt.Sprintf("system access required: %s", systemClientID))
			return
		}

		c.Next()
	}
}

func RequireSystemRole(systemClientID string, role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authContext, ok := authz.FromGin(c)
		if !ok {
			abortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
			return
		}

		if !authContext.HasSystemRole(systemClientID, role) {
			abortWithError(c, http.StatusForbidden, "FORBIDDEN", fmt.Sprintf("system role required: %s:%s", systemClientID, role))
			return
		}

		c.Next()
	}
}

func RequireRealmRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authContext, ok := authz.FromGin(c)
		if !ok || !authContext.HasRealmRole(role) {
			abortWithError(c, http.StatusForbidden, "FORBIDDEN", fmt.Sprintf("realm role required: %s", role))
			return
		}

		c.Next()
	}
}

func RequireClientRole(clientIDParam string, role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authContext, ok := authz.FromGin(c)
		clientID := strings.TrimSpace(c.Param(clientIDParam))
		if !ok || !authContext.HasClientRole(clientID, role) {
			abortWithError(c, http.StatusForbidden, "FORBIDDEN", fmt.Sprintf("client role required: %s", role))
			return
		}

		c.Next()
	}
}

// tokenIssuedToPortal reports whether the access token was issued to the
// portal's own web client (its azp claim). Every token in the realm verifies
// against the same keys, so without this a token a person holds for another
// application (CLIMS, POES, a hosted module) would act on the portal API with
// their portal rights. The portal's browser sessions and refreshes always use
// the web client; applications use their own clients against their own APIs
// and the platform API. Only a refusal relies on the claim here: acceptance
// still needs Keycloak to verify the token.
func tokenIssuedToPortal(accessToken string, cfg *config.Config) bool {
	if cfg == nil || strings.TrimSpace(cfg.KeycloakWebClientID) == "" {
		return false
	}
	return utils.TokenClientID(accessToken) == strings.TrimSpace(cfg.KeycloakWebClientID)
}

func abortWithError(c *gin.Context, status int, code string, message string) {
	response.Fail(c, status, code, message)
	c.Abort()
}

func extractAccessToken(c *gin.Context, sessions *authsession.Store) string {
	// 1. Prefer Authorization header for API/mobile/backward compatibility.
	if token := extractBearerToken(c); token != "" {
		return token
	}

	// 2. Server-side session referenced by the opaque session cookie.
	if token := extractSessionToken(c, sessions); token != "" {
		return token
	}

	// 3. Legacy HttpOnly access_token cookie (pre-session deployments).
	if token := extractAccessTokenCookie(c); token != "" {
		return token
	}

	return ""
}

func extractSessionToken(c *gin.Context, sessions *authsession.Store) string {
	if sessions == nil {
		return ""
	}

	sessionID, err := c.Cookie(authsession.CookieName)
	if err != nil || sessionID == "" {
		return ""
	}

	sess, err := sessions.Get(c.Request.Context(), sessionID)
	if err != nil {
		return ""
	}

	return sess.AccessToken
}

func extractBearerToken(c *gin.Context) string {
	authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
	if authHeader == "" {
		return ""
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 {
		return ""
	}

	if !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}

	return strings.TrimSpace(parts[1])
}

func extractAccessTokenCookie(c *gin.Context) string {
	token, err := c.Cookie("access_token")
	if err != nil {
		return ""
	}

	return strings.TrimSpace(token)
}
