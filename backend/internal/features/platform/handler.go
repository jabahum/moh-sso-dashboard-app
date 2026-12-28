package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/moh-sso-dashboard/internal/observability"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/internal/identityreconcile"
	"github.com/mohuganda/moh-sso-dashboard/backend/core"
)

type Handler struct {
	CoreReady func(context.Context) error
	// Nil retains the historical two-worker contract; an empty list means no
	// delivery workers are enabled for this profile.
	RequiredWorkers []string
	DeliveryEnabled *bool

	WorkerStatuses   map[string]*core.WorkerStatus
	WorkerStaleAfter time.Duration
	Repository       Repository
	Verifier         TokenVerifier
	// IdentitySync serves the identity-sync registry admin API; nil answers 503.
	IdentitySync IdentitySyncRegistry
	// IdentitySyncOps serves identity-sync runs and revocations; nil answers 503.
	IdentitySyncOps IdentitySyncOperations
	// ServiceAccounts resolves a client's service-account user; nil answers 503.
	ServiceAccounts ServiceAccountResolver
	// RecipientUsers finds the portal account of an application
	// notification's recipient so it also shows in their bell; nil means
	// email only.
	RecipientUsers RecipientUserResolver
	// AccessRequests files applications' access requests for people; nil
	// answers 503.
	AccessRequests AccessRequestService
	// People finds who has access to an application, for user lookup and
	// notifications to an audience; nil answers 503.
	People ApplicationPeople
	// SMSEnabled allows the sms channel in notifications to an audience.
	SMSEnabled bool
	// CallbackHostCheck refuses event callbacks on a non-public host; nil
	// skips the check (tests).
	CallbackHostCheck func(ctx context.Context, host string) error
	// EventSecrets derives event signing secrets; nil refuses subscriptions.
	EventSecrets *EventSecrets
	// HealthContexts adds people's work areas to access decisions; nil leaves
	// them empty and the context check answers 503.
	HealthContexts HealthContextResolver
	// ReservedClients cannot be bound as an application's service identity:
	// the portal's own and Keycloak's built-in clients.
	ReservedClients map[string]bool
}

func (h *Handler) AuthenticateToken() gin.HandlerFunc {
	return func(c *gin.Context) {
		fields := strings.Fields(c.GetHeader("Authorization"))
		if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
			fail(c, ErrUnauthorized)
			return
		}
		if h == nil || h.Verifier == nil {
			fail(c, ErrUnavailable)
			return
		}
		token, err := h.Verifier.Verify(c.Request.Context(), fields[1])
		if err != nil {
			fail(c, err)
			return
		}
		c.Set("platform_token", token)
		c.Set("oauth_client_id", token.ClientID)
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}
func (h *Handler) AuthenticateMachine() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := c.MustGet("platform_token").(Token)
		if !ok || h.Repository == nil {
			fail(c, ErrUnavailable)
			return
		}
		p, err := h.Repository.ResolveIdentity(c.Request.Context(), token)
		if err != nil {
			fail(c, err)
			return
		}
		c.Set("platform_principal", p)
		c.Set("application_id", p.ApplicationID)
		c.Request = c.Request.WithContext(observability.WithApplicationID(c.Request.Context(), p.ApplicationID))
		c.Set("machine_subject", p.Subject)
		c.Next()
	}
}
func requireScope(scope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := c.Get("platform_principal")
		principal, valid := p.(Principal)
		if !ok || !valid || !principal.HasScope(scope) {
			fail(c, ErrForbidden)
			return
		}
		c.Next()
	}
}
func (h *Handler) GetIdentity(c *gin.Context) {
	p := c.MustGet("platform_principal").(Principal)
	response.OK(c, http.StatusOK, p)
}
func (h *Handler) GetUserAccess(c *gin.Context) {
	token := c.MustGet("platform_token").(Token)
	if strings.HasPrefix(token.Username, "service-account-") || !contains(strings.Fields(token.Scope), IdentityRead) {
		fail(c, ErrForbidden)
		return
	}
	result, err := h.Repository.UserAccess(c.Request.Context(), c.Param("clientId"), token)
	if err != nil {
		fail(c, err)
		return
	}
	c.Set("application_id", result.ApplicationID)
	c.Set("user_id", result.Subject)
	if err := h.withHealthContexts(c.Request.Context(), &result); err != nil {
		fail(c, err)
		return
	}
	response.OK(c, http.StatusOK, result)
}
func (h *Handler) SaveIdentity(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var input IdentityInput
	if err := c.ShouldBindJSON(&input); err != nil {
		fail(c, ErrInvalid)
		return
	}
	if h.ReservedClients[c.Param("oauthClientId")] {
		failIdentitySync(c, identityreconcile.ErrReservedClient)
		return
	}
	input.Subject, input.Reason = strings.TrimSpace(input.Subject), strings.TrimSpace(input.Reason)
	if id, err := uuid.Parse(input.Subject); err != nil || id == uuid.Nil || input.Reason == "" || len(input.Reason) > 2000 || len(input.Scopes) > len(scopeCatalogue.Scopes) {
		fail(c, ErrInvalid)
		return
	}
	if input.Scopes == nil {
		input.Scopes = []string{}
	}
	seen := map[string]bool{}
	for _, scope := range input.Scopes {
		if seen[scope] {
			fail(c, ErrInvalid)
			return
		}
		if !MachineScope(scope) {
			response.Fail(c, http.StatusBadRequest, "UNKNOWN_SCOPE", fmt.Sprintf("%q is not a platform scope a machine client can be granted; known scopes: %s", scope, strings.Join(machineScopeNames(), ", ")))
			c.Abort()
			return
		}
		seen[scope] = true
	}
	result, err := h.Repository.SaveIdentity(c.Request.Context(), c.Param("clientId"), c.Param("oauthClientId"), c.GetString("user_id"), input)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, http.StatusOK, result)
}

// ListScopes returns the platform scope catalogue: each scope's name, what it
// allows, which tokens carry it and the endpoints that require it.
func (h *Handler) ListScopes(c *gin.Context) {
	response.OK(c, http.StatusOK, Scopes())
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
func fail(c *gin.Context, err error) {
	status, code, message := http.StatusInternalServerError, "PLATFORM_ERROR", "platform request failed"
	switch {
	case errors.Is(err, ErrIdempotencyConflict):
		status, code, message = http.StatusConflict, "IDEMPOTENCY_CONFLICT", "idempotency key already used with a different request"
	case errors.Is(err, ErrContextNotFound):
		status, code, message = http.StatusNotFound, "CONTEXT_NOT_FOUND", "no health context with this ID"
	case errors.Is(err, ErrRoleNotRequestable):
		status, code, message = http.StatusBadRequest, "ROLE_NOT_REQUESTABLE", "the role is not one of the application's roles that can be requested"
	case errors.Is(err, ErrRequestUserNotFound):
		status, code, message = http.StatusNotFound, "USER_NOT_FOUND", "no account with this user ID"
	case errors.Is(err, ErrRoleAlreadyHeld):
		status, code, message = http.StatusConflict, "ROLE_ALREADY_HELD", "the person already has this role"
	case errors.Is(err, ErrAccessRequestPending):
		status, code, message = http.StatusConflict, "ACCESS_REQUEST_PENDING", "the person already has a request for this role waiting for review"
	case errors.Is(err, ErrAccessRequestQuota):
		status, code, message = http.StatusTooManyRequests, "APPLICATION_QUOTA_EXCEEDED", "application access request quota exceeded"
		c.Header("Retry-After", "60")
	case errors.Is(err, ErrUnknownRole):
		status, code, message = http.StatusBadRequest, "UNKNOWN_ROLE", "an audience role is not one of the application's roles"
	case errors.Is(err, ErrAudienceTooLarge):
		status, code, message = http.StatusBadRequest, "AUDIENCE_TOO_LARGE", "the audience is larger than one notification may reach"
	case errors.Is(err, ErrChannelUnavailable):
		status, code, message = http.StatusBadRequest, "CHANNEL_UNAVAILABLE", "a requested channel is not available in this portal"
	case errors.Is(err, ErrBroadcastQuota):
		status, code, message = http.StatusTooManyRequests, "APPLICATION_QUOTA_EXCEEDED", "application broadcast quota exceeded"
		c.Header("Retry-After", "300")
	case errors.Is(err, ErrCallbackURL):
		status, code, message = http.StatusBadRequest, "CALLBACK_URL_NOT_ALLOWED", "the callback must be an HTTPS link on the application's registered public address"
	case errors.Is(err, ErrEventsUnavailable):
		status, code, message = http.StatusServiceUnavailable, "EVENTS_UNAVAILABLE", "portal events are not configured in this portal"
	case errors.Is(err, ErrNoSubscription):
		status, code, message = http.StatusNotFound, "SUBSCRIPTION_NOT_FOUND", "the application has no event subscription"
	case errors.Is(err, ErrTaskURL):
		status, code, message = http.StatusBadRequest, "TASK_URL_NOT_ALLOWED", "the task link must point to the application's registered address"
	case errors.Is(err, ErrTaskQuota):
		status, code, message = http.StatusTooManyRequests, "APPLICATION_QUOTA_EXCEEDED", "application task quota exceeded"
		c.Header("Retry-After", "60")
	case errors.Is(err, ErrAuditQuota):
		status, code, message = http.StatusTooManyRequests, "APPLICATION_QUOTA_EXCEEDED", "application audit event quota exceeded"
		c.Header("Retry-After", "60")
	case errors.Is(err, ErrQuota):
		status, code, message = http.StatusTooManyRequests, "APPLICATION_QUOTA_EXCEEDED", "application notification quota exceeded"
		c.Header("Retry-After", "60")
	case errors.Is(err, ErrUnauthorized):
		status, code, message = http.StatusUnauthorized, "INVALID_IDENTITY", "valid bearer token required"
		c.Header("WWW-Authenticate", `Bearer realm="moh-platform"`)
	case errors.Is(err, ErrForbidden):
		status, code, message = http.StatusForbidden, "APPLICATION_ACCESS_DENIED", "application access denied"
	case errors.Is(err, ErrUnavailable):
		status, code, message = http.StatusServiceUnavailable, "PLATFORM_UNAVAILABLE", "platform dependency unavailable"
	case errors.Is(err, ErrInvalid):
		status, code, message = http.StatusBadRequest, "INVALID_REQUEST", "invalid platform request"
	case errors.Is(err, sql.ErrNoRows):
		status, code, message = http.StatusNotFound, "NOT_FOUND", "resource not found"
	}
	response.Fail(c, status, code, message)
	c.Abort()
}
