package users

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/accesswarnings"
	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/cache"
	"github.com/moh-sso-dashboard/internal/http/apierror"
	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/internal/keycloak"
	models "github.com/moh-sso-dashboard/internal/model"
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
	h := &Handler{service: s, auditService: audit, cache: cache}
	if s != nil {
		s.importObserver = func(ctx context.Context, job *UserImportJob, row *ImportUserRow) {
			h.invalidateUsersCache(ctx)
			if audit == nil {
				return
			}
			metadata := map[string]interface{}{"job_id": job.ID, "created": job.Created, "skipped": job.Skipped, "failed": job.Failed}
			action := "user.import_" + job.Status
			if row != nil {
				action = "user.import_row_" + row.Status
				metadata["csv_line"] = row.Row
				metadata["user_id"] = row.UserID
			}
			_ = audit.Log(ctx, utils.ToNullUUID(job.ActorID), action, metadata)
		}
	}
	return h
}

/* =========================================================
 * Create User
 * ========================================================= */

func (h *Handler) CreateUser(c *gin.Context) {
	var req CreateUserRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		h.audit(c, "user.create_failed", map[string]interface{}{
			"reason": "invalid_body",
		})

		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "Invalid request payload")
		return
	}

	actorID, _ := uuid.Parse(c.GetString("user_id"))

	user, invite, err := h.service.CreateUserAndInvite(
		c.Request.Context(),
		req,
		actorID,
	)
	if err != nil {
		h.audit(c, "user.create_failed", map[string]interface{}{
			"username": req.Username,
			"email":    req.Email,
			"reason":   "request failed",
		})

		failUserRequest(c, err, "Failed to create user")
		return
	}

	h.audit(c, "user.create_success", map[string]interface{}{
		"user_id":  user.ID,
		"username": user.Username,
		"email":    user.Email,
	})

	h.invalidateUsersCache(c.Request.Context())

	created := toUserResponse(user)
	created.OnboardingEmail = invite
	response.OK(c, http.StatusCreated, created)
}

/* =========================================================
 * Get User
 * ========================================================= */

func (h *Handler) GetUser(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		h.audit(c, "user.get_failed", map[string]interface{}{
			"reason": "missing_id",
		})

		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "User ID is required")
		return
	}

	userID, err := uuid.Parse(id)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid user ID format")
		return
	}

	user, err := h.service.GetUser(userID)
	if err != nil {
		h.audit(c, "user.get_failed", map[string]interface{}{
			"user_id": id,
		})

		failUserRequest(c, err, "Could not load the user. Try again.")
		return
	}

	h.audit(c, "user.get_success", map[string]interface{}{
		"user_id": id,
	})

	response.OK(c, http.StatusOK, toUserResponse(user))
}

/* =========================================================
 * List Users
 * ========================================================= */

func (h *Handler) ListUsers(c *gin.Context) {
	h.audit(c, "user.list", nil)

	var (
		users     []models.User
		fromCache bool
	)

	cacheKey := listUsersCacheKey()

	if h.cache != nil {
		if ok, _ := h.cache.Get(c.Request.Context(), cacheKey, &users); ok {
			fromCache = true
		}
	}

	if !fromCache {
		var err error
		users, err = h.service.ListUsers()
		if err != nil {
			response.Fail(
				c,
				http.StatusInternalServerError,
				"INTERNAL_ERROR",
				"Failed to list users",
			)
			return
		}

		if h.cache != nil {
			_ = h.cache.Set(
				c.Request.Context(),
				cacheKey,
				users,
				45*time.Second,
			)
		}
	}
	out := make([]UserResponse, len(users))
	for i := range users {
		out[i] = toUserResponse(&users[i])
	}

	response.OK(c, http.StatusOK, out)
}

/* =========================================================
 * Delete User
 * ========================================================= */

func (h *Handler) DeleteUser(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		h.audit(c, "user.delete_failed", map[string]interface{}{
			"reason": "missing_id",
		})

		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "User ID is required")
		return
	}

	userID, err := uuid.Parse(id)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid user ID format")
		return
	}

	actorID, _ := uuid.Parse(c.GetString("user_id"))
	if h.refuseAccountChange(c, userID, "") {
		return
	}

	if err := h.service.DeleteUser(
		c.Request.Context(),
		userID,
		actorID,
	); err != nil {

		h.audit(c, "user.delete_failed", map[string]interface{}{
			"user_id": id,
			"reason":  "request failed",
		})

		failUserRequest(c, err, "Failed to delete user")
		return
	}

	h.audit(c, "user.delete_success", map[string]interface{}{
		"user_id": id,
	})

	h.invalidateUsersCache(c.Request.Context())

	c.Status(http.StatusNoContent)
}

/* =========================================================
 * Update User
 * ========================================================= */

func (h *Handler) UpdateUser(c *gin.Context) {
	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid user ID format")
		return
	}

	var req UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.audit(c, "user.update_failed", map[string]interface{}{
			"user_id": userID.String(),
			"reason":  "invalid_body",
		})

		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "Invalid request payload")
		return
	}

	req.ID = userID.String()
	actorID, _ := uuid.Parse(c.GetString("user_id"))
	if h.refuseAccountChange(c, userID, "") {
		return
	}

	user, invite, err := h.service.UpdateUserAndInvite(c.Request.Context(), req, actorID)
	if err != nil {
		h.audit(c, "user.update_failed", map[string]interface{}{
			"user_id": userID.String(),
			"reason":  "request failed",
		})

		failUserRequest(c, err, "Failed to update user")
		return
	}

	h.audit(c, "user.update_success", map[string]interface{}{
		"user_id": userID.String(),
	})

	h.invalidateUsersCache(c.Request.Context())

	updated := toUserResponse(user)
	updated.OnboardingEmail = invite
	response.OK(c, http.StatusOK, updated)
}

/* =========================================================
 * Get User Client Roles (ADMIN)
 * ========================================================= */

func (h *Handler) GetUserClientRoles(c *gin.Context) {
	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid user ID")
		return
	}

	roles, err := h.service.GetUserClientRoles(
		c.Request.Context(),
		userID,
	)
	if err != nil {
		h.audit(c, "user.client_roles_failed", map[string]interface{}{
			"user_id": userID.String(),
			"reason":  "request failed",
		})

		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch user client roles")
		return
	}

	h.audit(c, "user.client_roles_listed", map[string]interface{}{
		"user_id": userID.String(),
	})

	response.OK(c, http.StatusOK, toUserClientRoleAssignmentResponses(roles))
}

/* =========================================================
 * Get user client roles for a specific client (ADMIN)
 * ========================================================= */
func (h *Handler) GetUserClientRolesForClient(c *gin.Context) {

	// -----------------------------
	// User ID (path param)
	// -----------------------------
	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"INVALID_UUID",
			"Invalid user ID",
		)
		return
	}

	clientID := strings.TrimSpace(c.Param("clientID"))
	clientUUID := strings.TrimSpace(c.Query("clientUuid"))

	if clientID == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"clientID is required",
		)
		return
	}

	if clientUUID != "" {
		if _, err := uuid.Parse(clientUUID); err != nil {
			response.Fail(
				c,
				http.StatusBadRequest,
				"INVALID_UUID",
				"Invalid client UUID",
			)
			return
		}
	}

	body := userClientRolesForClientRequest{
		ClientID:   clientID,
		ClientUUID: clientUUID,
	}

	if strings.TrimSpace(body.ClientID) == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"clientID is required",
		)
		return
	}

	// -----------------------------
	// Service call (INTERNAL UUID ONLY)
	// -----------------------------
	roles, err := h.service.GetUserClientRolesForClient(
		c.Request.Context(),
		userID,
		body.ClientID,
		body.ClientUUID,
	)
	if err != nil {
		h.audit(
			c,
			"user.client_roles_get_failed",
			map[string]interface{}{
				"user_id":     userID.String(),
				"client_id":   body.ClientID,
				"client_uuid": body.ClientUUID,
				"reason":      "request failed",
			},
		)

		if errors.Is(err, ErrClientMismatch) {
			response.Fail(c, http.StatusBadRequest, "CLIENT_MISMATCH", ErrClientMismatch.Error())
			return
		}

		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to fetch user client roles",
		)
		return
	}

	// -----------------------------
	// Audit success
	// -----------------------------
	h.audit(
		c,
		"user.client_roles_get_success",
		map[string]interface{}{
			"user_id":     userID.String(),
			"client_id":   body.ClientID,
			"client_uuid": body.ClientUUID,
			"count":       len(roles),
		},
	)

	response.OK(c, http.StatusOK, toClientRoleResponses(roles))
}

/* =========================================================
 * Update User Client Roles (ADMIN, PUT)
 * ========================================================= */

func (h *Handler) UpdateUserClientRoles(c *gin.Context) {

	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"INVALID_UUID",
			"Invalid user ID",
		)
		return
	}

	var body userClientRolesRequest

	if err := c.ShouldBindJSON(&body); err != nil || body.ClientUUID == "" || body.ClientID == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"clientId , clientUuid and roles are required",
		)
		return
	}

	body.ClientID = strings.TrimSpace(body.ClientID)

	clientUUID, err := uuid.Parse(body.ClientUUID)
	if err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"INVALID_UUID",
			"Invalid client UUID",
		)
		return
	}

	adminID, _ := uuid.Parse(c.GetString("user_id"))
	if h.refuseAccountChange(c, userID, body.ClientID) {
		return
	}

	warnCtx, warnings := accesswarnings.WithCollector(c.Request.Context())
	if err := h.service.UpdateUserClientRoles(
		warnCtx,
		userID,
		body.ClientID,
		clientUUID.String(),
		body.Roles,
		adminID,
	); err != nil {

		h.audit(c, "user.client_roles_update_failed", map[string]interface{}{
			"user_id":     userID.String(),
			"client_id":   body.ClientID,
			"client_uuid": clientUUID.String(),
			"roles":       body.Roles,
			"reason":      "request failed",
		})

		if errors.Is(err, ErrServiceOnlyRole) {
			response.Fail(c, http.StatusBadRequest, "SERVICE_ONLY_ROLE", ErrServiceOnlyRole.Error())
			return
		}
		if errors.Is(err, ErrClientMismatch) {
			response.Fail(c, http.StatusBadRequest, "CLIENT_MISMATCH", ErrClientMismatch.Error())
			return
		}

		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to update user client roles",
		)
		return
	}

	h.audit(c, "user.client_roles_updated", map[string]interface{}{
		"user_id":     userID.String(),
		"client_id":   body.ClientID,
		"client_uuid": clientUUID.String(),
		"roles":       body.Roles,
	})

	h.invalidateUsersCache(c.Request.Context())

	respondAccessChange(c, warnings)
}

/* =========================================================
 * Add User Client Roles (ADMIN)
 * ========================================================= */

func (h *Handler) AddUserClientRoles(c *gin.Context) {
	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid user ID")
		return
	}

	var body userClientRolesRequest

	if err := c.ShouldBindJSON(&body); err != nil || body.ClientID == "" || body.ClientUUID == "" {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "clientId, clientUuid and roles are required")
		return
	}

	body.ClientID = strings.TrimSpace(body.ClientID)

	clientUUID, err := uuid.Parse(body.ClientUUID)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client UUID")
		return
	}

	adminID, _ := uuid.Parse(c.GetString("user_id"))
	if h.refuseAccountChange(c, userID, body.ClientID) {
		return
	}

	warnCtx, warnings := accesswarnings.WithCollector(c.Request.Context())
	if err := h.service.AddUserClientRoles(
		warnCtx,
		userID,
		body.ClientID,
		clientUUID.String(),
		body.Roles,
		adminID,
	); err != nil {
		h.audit(c, "user.client_roles_add_failed", map[string]interface{}{
			"user_id":     userID.String(),
			"client_id":   body.ClientID,
			"client_uuid": clientUUID.String(),
			"roles":       body.Roles,
			"reason":      "request failed",
		})

		if errors.Is(err, ErrServiceOnlyRole) {
			response.Fail(c, http.StatusBadRequest, "SERVICE_ONLY_ROLE", ErrServiceOnlyRole.Error())
			return
		}
		if errors.Is(err, ErrClientMismatch) {
			response.Fail(c, http.StatusBadRequest, "CLIENT_MISMATCH", ErrClientMismatch.Error())
			return
		}
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to add user client roles")
		return
	}

	h.invalidateUsersCache(c.Request.Context())

	respondAccessChange(c, warnings)
}

/* =========================================================
 * Remove User Client Roles (ADMIN)
 * ========================================================= */

func (h *Handler) RemoveUserClientRoles(c *gin.Context) {
	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid user ID")
		return
	}

	var body userClientRolesRequest

	if err := c.ShouldBindJSON(&body); err != nil || body.ClientID == "" || body.ClientUUID == "" {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "clientId, clientUuid and roles are required")
		return
	}

	body.ClientID = strings.TrimSpace(body.ClientID)

	clientUUID, err := uuid.Parse(body.ClientUUID)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid client UUID")
		return
	}

	adminID, _ := uuid.Parse(c.GetString("user_id"))
	if h.refuseAccountChange(c, userID, body.ClientID) {
		return
	}

	warnCtx, warnings := accesswarnings.WithCollector(c.Request.Context())
	if err := h.service.RemoveUserClientRoles(
		warnCtx,
		userID,
		body.ClientID,
		clientUUID.String(),
		body.Roles,
		adminID,
	); err != nil {
		h.audit(c, "user.client_roles_remove_failed", map[string]interface{}{
			"user_id":     userID.String(),
			"client_id":   body.ClientID,
			"client_uuid": clientUUID.String(),
			"roles":       body.Roles,
			"reason":      "request failed",
		})

		if errors.Is(err, ErrClientMismatch) {
			response.Fail(c, http.StatusBadRequest, "CLIENT_MISMATCH", ErrClientMismatch.Error())
			return
		}
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to remove user client roles")
		return
	}

	h.invalidateUsersCache(c.Request.Context())

	respondAccessChange(c, warnings)
}

/* =========================================================
 * Reset User Password (ADMIN)
 * ========================================================= */

func (h *Handler) ResetUserPassword(c *gin.Context) {
	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid user ID")
		return
	}

	adminID, _ := uuid.Parse(c.GetString("user_id"))
	if h.refuseAccountChange(c, userID, "") {
		return
	}

	if err := h.service.ResetUserPassword(
		c.Request.Context(),
		userID,
		adminID,
	); err != nil {

		h.audit(c, "user.password_reset_failed", map[string]interface{}{
			"user_id": userID.String(),
			"reason":  "request failed",
		})

		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to reset user password")
		return
	}

	h.audit(c, "user.password_reset_success", map[string]interface{}{
		"user_id": userID.String(),
	})

	c.Status(http.StatusNoContent)
}

func (h *Handler) SendUserOnboardingEmail(c *gin.Context) {
	h.sendUserEmailAction(c, "user.onboarding_email", h.service.SendUserOnboardingEmail)
}

func (h *Handler) SendUserVerificationEmail(c *gin.Context) {
	h.sendUserEmailAction(c, "user.verification_email", h.service.SendUserVerificationEmail)
}

func (h *Handler) SendUserPasswordResetEmail(c *gin.Context) {
	h.sendUserEmailAction(c, "user.password_reset_email", h.service.SendUserPasswordResetEmail)
}

func (h *Handler) sendUserEmailAction(
	c *gin.Context,
	auditPrefix string,
	action func(context.Context, uuid.UUID, uuid.UUID) error,
) {
	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_UUID", "Invalid user ID")
		return
	}

	adminID, _ := uuid.Parse(c.GetString("user_id"))
	if h.refuseAccountChange(c, userID, "") {
		return
	}

	if err := action(c.Request.Context(), userID, adminID); err != nil {
		h.audit(c, auditPrefix+"_failed", map[string]interface{}{
			"user_id": userID.String(),
			"reason":  "request failed",
		})

		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to send user email action")
		return
	}

	h.audit(c, auditPrefix+"_success", map[string]interface{}{
		"user_id": userID.String(),
	})

	c.Status(http.StatusNoContent)
}

/* =========================================================
 * Enable / Disable user (ADMIN)
 * ========================================================= */
func (h *Handler) SetUserEnabled(c *gin.Context) {

	userID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"INVALID_UUID",
			"Invalid user ID",
		)
		return
	}

	var body setUserEnabledRequest

	if err := c.ShouldBindJSON(&body); err != nil || body.Enabled == nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"enabled is required",
		)
		return
	}

	adminID, _ := uuid.Parse(c.GetString("user_id"))
	if h.refuseAccountChange(c, userID, "") {
		return
	}

	invite, err := h.service.SetUserEnabledAndInvite(
		c.Request.Context(),
		userID,
		*body.Enabled,
		adminID,
	)
	if err != nil {

		h.audit(c, "user.toggle_failed", map[string]interface{}{
			"user_id": userID.String(),
			"enabled": body.Enabled,
			"reason":  "request failed",
		})
		failUserRequest(c, err, "Failed to update user status")
		return
	}

	h.audit(c, "user.toggle_success", map[string]interface{}{
		"user_id":          userID.String(),
		"enabled":          body.Enabled,
		"onboarding_email": invite,
	})

	h.invalidateUsersCache(c.Request.Context())

	response.OK(c, http.StatusOK, setUserEnabledResponse{Enabled: *body.Enabled, OnboardingEmail: invite})
}

/* =========================================================
 * Audit helper
 * ========================================================= */

func (h *Handler) audit(
	c *gin.Context,
	action string,
	meta map[string]interface{},
) {
	if h == nil || h.auditService == nil {
		return
	}

	if meta == nil {
		meta = map[string]interface{}{}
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

func listUsersCacheKey() string {
	return "users:all"
}

// AccessChangeWarnings is the body of a successful client-role change that has
// something to report (for example an identity-sync revocation that could not
// end every application session).
type AccessChangeWarnings struct {
	Warnings []accesswarnings.Warning `json:"warnings"`
}

// respondAccessChange answers a successful client-role change: 204 when there
// is nothing to report, otherwise 200 with the warnings. The change succeeded
// either way.
func respondAccessChange(c *gin.Context, collector *accesswarnings.Collector) {
	warnings := collector.Warnings()
	if len(warnings) == 0 {
		c.Status(http.StatusNoContent)
		return
	}
	response.OK(c, http.StatusOK, AccessChangeWarnings{Warnings: warnings})
}

func (h *Handler) invalidateUsersCache(ctx context.Context) {
	if h == nil || h.cache == nil {
		return
	}

	_ = h.cache.Del(ctx, listUsersCacheKey())
}

// refuseAccountChange answers and returns true when the caller may not change
// this account (see Service.CheckAccountChange). clientID is set for role
// changes.
// failUserRequest answers a failed user request: the service's own API
// errors as they are, 404 for an account Keycloak does not have, 409 for a
// username or email another account has, and 500 with fallback for anything
// else, an identity-service outage included.
func failUserRequest(c *gin.Context, err error, fallback string) {
	var apiErr *apierror.APIError
	switch {
	case errors.As(err, &apiErr):
		response.Fail(c, apiErr.HTTPStatus, apiErr.Code, apiErr.Message)
	case errors.Is(err, keycloak.ErrUserNotFound):
		response.Fail(c, http.StatusNotFound, "USER_NOT_FOUND", "User not found")
	case errors.Is(err, keycloak.ErrUserConflict):
		response.Fail(c, http.StatusConflict, "USER_EXISTS", "An account with this username or email already exists")
	default:
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}

func (h *Handler) refuseAccountChange(c *gin.Context, targetID uuid.UUID, clientID string) bool {
	actorID, _ := uuid.Parse(c.GetString("user_id"))
	authContext, _ := authz.FromGin(c)
	fullAdmin := c.GetBool("is_admin") || authContext.IsAdmin ||
		authContext.HasClientRole(authz.SystemDashboardWeb, authz.DashboardWebAdmin)
	err := h.service.CheckAccountChange(c.Request.Context(), actorID, fullAdmin, targetID, clientID)
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrAdministratorAccount):
		response.Fail(c, http.StatusForbidden, "ADMINISTRATOR_ACCOUNT", "Only a full administrator can change an administrator's account.")
	case errors.Is(err, ErrPortalClientRoles):
		response.Fail(c, http.StatusForbidden, "PORTAL_CLIENT_ROLES", "Only a full administrator can change roles of the portal's own or Keycloak's built-in clients.")
	case errors.Is(err, ErrOwnRoles):
		response.Fail(c, http.StatusForbidden, "OWN_ROLES", "Only a full administrator can change their own roles.")
	case errors.Is(err, keycloak.ErrUserNotFound):
		response.Fail(c, http.StatusNotFound, "USER_NOT_FOUND", "User not found")
	default:
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not check the account. Try again.")
	}
	h.audit(c, "user.change_refused", map[string]interface{}{
		"user_id":   targetID.String(),
		"client_id": clientID,
	})
	return true
}
