package clients

import (
	"context"
	"errors"
	"fmt"
	"github.com/moh-sso-dashboard/internal/authz"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/cache"
	"github.com/moh-sso-dashboard/internal/http/apierror"
	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
	sharedservice "github.com/moh-sso-dashboard/internal/service"
	"github.com/moh-sso-dashboard/internal/utils"
)

type Handler struct {
	service      *Service
	auditService *sharedservice.AuditService
	cache        *cache.RedisCache
}

func NewHandler(
	s *Service,
	audit *sharedservice.AuditService,
	cache *cache.RedisCache,
) *Handler {
	return &Handler{
		service:      s,
		auditService: audit,
		cache:        cache,
	}
}

/* =========================================================
 * Create Client
 * ========================================================= */
func (h *Handler) CreateClient(c *gin.Context) {
	userID, _ := uuid.Parse(c.GetString("user_id"))

	var req CreateClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.audit(c, "client.create_failed", map[string]any{
			"reason": "invalid_body",
		})

		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Invalid request payload",
		)
		return
	}

	client, err := h.service.CreateClient(
		c.Request.Context(),
		req,
		userID,
	)
	if err != nil {
		h.audit(c, "client.create_failed", map[string]any{
			"client_id": req.ClientID,
			"reason":    "request failed",
		})

		var apiErr *apierror.APIError
		if errors.As(err, &apiErr) {
			response.Fail(c, apiErr.HTTPStatus, apiErr.Code, apiErr.Message)
			return
		}

		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to create client",
		)
		return
	}

	h.audit(c, "client.create_success", map[string]any{
		"client_id": client.ClientID,
	})
	h.invalidateClientsCache(c.Request.Context())

	response.OK(c, http.StatusCreated, toClientResponse(client))
}

/* =========================================================
 * Get Client
 * ========================================================= */
func (h *Handler) GetClient(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		h.audit(
			c,
			"client.get_failed",
			map[string]interface{}{
				"reason": "missing_id",
			},
		)

		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Client ID is required",
		)
		return
	}

	uid, err := parseClientUUIDParam(c)
	if err != nil {
		h.audit(c, "client.get_failed", map[string]any{
			"client_id": id,
			"reason":    "invalid_uuid",
		})
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client ID")
		return
	}

	client, err := h.service.GetClient(uid)
	if err != nil {
		h.audit(
			c,
			"client.get_failed",
			map[string]interface{}{
				"client_id": id,
			},
		)

		response.Fail(
			c,
			http.StatusNotFound,
			"CLIENT_NOT_FOUND",
			"Client not found",
		)
		return
	}

	h.audit(c, "client.get_success", map[string]any{
		"client_id": id,
	})

	response.OK(c, http.StatusOK, toClientResponse(client))
}

/* =========================================================
 * Update Client
 * ========================================================= */
func (h *Handler) UpdateClient(c *gin.Context) {
	clientID := c.Param("id")
	// The id is the client's internal UUID, as on every other client route.
	parsedID, err := parseClientUUIDParam(c)
	if err != nil {
		h.audit(c, "client.update_failed", map[string]any{
			"client_id": clientID,
			"reason":    "invalid_uuid",
		})
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client ID")
		return
	}

	var req UpdateClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.audit(c, "client.update_failed", map[string]any{
			"client_id": clientID,
			"reason":    "invalid_body",
		})
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "Invalid request payload")
		return
	}

	adminID, _ := uuid.Parse(c.GetString("user_id"))

	client, err := h.service.UpdateClient(
		c.Request.Context(),
		parsedID,
		req,
		adminID,
	)

	if err != nil {
		h.audit(c, "client.update_failed", map[string]any{
			"client_id": clientID,
			"reason":    "request failed",
		})
		if failProtected(c, err) {
			return
		}
		if errors.Is(err, ErrOnboardedClient) {
			response.Fail(c, http.StatusConflict, "ONBOARDED_CLIENT",
				"This client was set up through onboarding. Change it through onboarding instead.")
			return
		}
		var apiErr *apierror.APIError
		if errors.As(err, &apiErr) {
			response.Fail(c, apiErr.HTTPStatus, apiErr.Code, apiErr.Message)
			return
		}
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update client")
		return
	}

	h.audit(c, "client.update_success", map[string]any{
		"client_id": clientID,
	})
	h.invalidateClientsCache(c.Request.Context())

	response.OK(c, http.StatusOK, toClientResponse(client))
}

/* =========================================================
 * List Clients
 * ========================================================= */
func (h *Handler) ListClients(c *gin.Context) {

	var (
		clients   []model.Client
		fromCache bool
	)

	cacheKey := listClientsCacheKey()

	if h.cache != nil {
		if ok, _ := h.cache.Get(c.Request.Context(), cacheKey, &clients); ok {
			fromCache = true
		}
	}

	if !fromCache {
		var err error
		clients, err = h.service.ListClients()
		if err != nil {
			response.Fail(
				c,
				http.StatusInternalServerError,
				"INTERNAL_ERROR",
				"Failed to list clients",
			)
			return
		}

		// store in Redis
		if h.cache != nil {
			_ = h.cache.Set(
				c.Request.Context(),
				cacheKey,
				clients,
				60*time.Second,
			)
		}
	}

	// clients:read sees every client, as it can open and edit any of them by
	// ID. A caller here only through systems:read sees the launcher
	// applications it has access to.
	clientRoles, _ := c.Get("client_roles")
	roles, _ := clientRoles.(map[string][]string)
	authContext, _ := authz.FromGin(c)
	seesAll := c.GetBool("is_admin") || authContext.HasPermission(authz.PermissionClientsRead)
	filtered := filterAccessibleClients(clients, roles, seesAll, h.service.adminClientID())

	h.audit(c, "client.list", nil)
	response.OK(c, http.StatusOK, toClientResponses(filtered))
}

/* =========================================================
 * Delete Client
 * ========================================================= */
func (h *Handler) DeleteClient(c *gin.Context) {
	clientID, err := parseClientUUIDParam(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client ID")
		return
	}

	adminID, _ := uuid.Parse(c.GetString("user_id"))

	if err := h.service.DeleteClient(
		c.Request.Context(),
		clientID,
		adminID,
	); err != nil {
		if failProtected(c, err) {
			return
		}
		if errors.Is(err, ErrClientRegisteredAsSystem) {
			response.Fail(c, http.StatusConflict, "CLIENT_REGISTERED_AS_SYSTEM",
				"This client is registered as a portal system. Retire and delete the system first.")
			return
		}
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to delete client",
		)
		return
	}

	h.audit(c, "client.delete_success", map[string]any{
		"client_id": clientID.String(),
	})
	h.invalidateClientsCache(c.Request.Context())

	c.Status(http.StatusNoContent)
}

/* =========================================================
 * Toggle Client Enabled
 * ========================================================= */
func (h *Handler) ToggleClientEnabled(c *gin.Context) {
	clientID, err := parseClientUUIDParam(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client ID")
		return
	}

	var body toggleClientEnabledRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Enabled flag is required",
		)
		return
	}

	adminID, _ := uuid.Parse(c.GetString("user_id"))

	if err := h.service.ToggleClientEnabled(
		c.Request.Context(),
		clientID,
		body.Enabled,
		adminID,
	); err != nil {
		if failProtected(c, err) {
			return
		}
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to update client status",
		)
		return
	}

	h.audit(c, "client.toggled", map[string]any{
		"client_id": clientID.String(),
		"enabled":   body.Enabled,
	})
	h.invalidateClientsCache(c.Request.Context())

	c.Status(http.StatusNoContent)
}

/* =========================================================
 * Client Roles
 * ========================================================= */

// POST /admin/clients/:id/roles
func (h *Handler) CreateClientRole(c *gin.Context) {
	clientID, err := parseClientUUIDParam(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client ID")
		return
	}

	var body *model.CreateClientRoleRequest
	if err := c.ShouldBindJSON(&body); err != nil || body.Role == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Role is required",
		)
		return
	}

	adminID, _ := uuid.Parse(c.GetString("user_id"))

	if err := h.service.CreateClientRole(
		c.Request.Context(),
		clientID,
		body,
		adminID,
	); err != nil {
		if failProtected(c, err) {
			return
		}
		if errors.Is(err, keycloak.ErrClientRoleExists) {
			response.Fail(c, http.StatusConflict, "ROLE_EXISTS",
				fmt.Sprintf("The client already has a role named %q.", strings.TrimSpace(body.Role)))
			return
		}
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to create client role",
		)
		return
	}

	h.audit(c, "client.role_created", map[string]any{
		"client_id": clientID.String(),
		"role":      body.Role,
	})
	h.invalidateClientsCache(c.Request.Context())

	c.Status(http.StatusCreated)
}

// GET /clients/:id/roles
func (h *Handler) ListClientRoles(c *gin.Context) {
	clientID, err := parseClientUUIDParam(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client ID")
		return
	}

	roles, err := h.service.ListClientRoles(
		c.Request.Context(),
		clientID,
	)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to list client roles",
		)
		return
	}

	h.audit(c, "client.roles_listed", map[string]any{
		"client_id": clientID.String(),
	})

	response.OK(c, http.StatusOK, toClientRoleResponses(roles))
}

// DELETE /admin/clients/:id/roles/:role
func (h *Handler) DeleteClientRole(c *gin.Context) {
	clientID, err := parseClientUUIDParam(c)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client ID")
		return
	}

	role := c.Param("role")
	if role == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Role is required",
		)
		return
	}

	adminID, _ := uuid.Parse(c.GetString("user_id"))

	if err := h.service.DeleteClientRole(
		c.Request.Context(),
		clientID,
		role,
		adminID,
	); err != nil {
		if failProtected(c, err) {
			return
		}
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to delete client role",
		)
		return
	}

	h.audit(c, "client.role_deleted", map[string]any{
		"client_id": clientID.String(),
		"role":      role,
	})
	h.invalidateClientsCache(c.Request.Context())

	c.Status(http.StatusNoContent)
}

/* =========================================================
 * Audit helper
 * ========================================================= */
func (h *Handler) audit(
	c *gin.Context,
	action string,
	meta map[string]any,
) {
	if h == nil || h.auditService == nil {
		return
	}

	if meta == nil {
		meta = map[string]any{}
	}

	meta["ip"] = c.ClientIP()
	meta["user_agent"] = c.Request.UserAgent()

	_ = h.auditService.Log(
		c.Request.Context(),
		utils.ToNullUUID(c.GetString("user_id")),
		action,
		meta,
	)
}

func listClientsCacheKey() string {
	return "clients:all"
}

func parseClientUUIDParam(c *gin.Context) (uuid.UUID, error) {
	id := c.Param("id")
	if id == "" {
		return uuid.Nil, errors.New("client id is required")
	}

	parsed, err := uuid.Parse(id)
	if err != nil || parsed == uuid.Nil {
		return uuid.Nil, errors.New("invalid client id")
	}

	return parsed, nil
}

func (h *Handler) invalidateClientsCache(ctx context.Context) {
	if h == nil || h.cache == nil {
		return
	}
	_ = h.cache.Del(ctx, listClientsCacheKey())
}
