package notifications

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/service"
)

// Handlers behind Admin -> Notifications: rules, activity, channels and the
// test email.

func (h *Handler) ListNotificationRules(c *gin.Context) {
	rules, err := h.NotificationsSvc.ListNotificationRules(c.Request.Context())
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load notification rules")
		return
	}
	response.OK(c, http.StatusOK, NotificationRuleListResponse{Items: rules})
}

func (h *Handler) UpdateNotificationRule(c *gin.Context) {
	notificationType := strings.TrimSpace(c.Param("type"))
	var input UpdateNotificationRuleRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "admin_email is required")
		return
	}

	err := h.NotificationsSvc.UpdateNotificationRule(c.Request.Context(), notificationType, service.UpdateNotificationRuleInput{
		AdminEmail:          input.AdminEmail,
		RepeatCount:         input.RepeatCount,
		RepeatWindowMinutes: input.RepeatWindowMinutes,
	}, signedInUsername(c))
	if err != nil {
		if errors.Is(err, service.ErrInvalidNotificationRule) {
			response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", err.Error())
			return
		}
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to save the notification rule")
		return
	}

	h.auditAction(c, "notification_rule.update", map[string]any{
		"type":                  strings.ToUpper(notificationType),
		"admin_email":           input.AdminEmail,
		"repeat_count":          input.RepeatCount,
		"repeat_window_minutes": input.RepeatWindowMinutes,
	})
	h.ListNotificationRules(c)
}

func (h *Handler) ResetNotificationRules(c *gin.Context) {
	var input ResetNotificationRulesRequest
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Types) == 0 || len(input.Types) > 200 {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "types must list 1 to 200 notification types")
		return
	}
	if err := h.NotificationsSvc.ResetNotificationRules(c.Request.Context(), input.Types); err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to reset notification rules")
		return
	}
	h.auditAction(c, "notification_rule.reset", map[string]any{"types": input.Types})
	h.ListNotificationRules(c)
}

func (h *Handler) ListNotificationActivity(c *gin.Context) {
	limit, offset := int32(50), int32(0)
	if v, err := strconv.Atoi(c.Query("limit")); err == nil && v > 0 && v <= 200 {
		limit = int32(v)
	}
	if v, err := strconv.Atoi(c.Query("offset")); err == nil && v >= 0 {
		offset = int32(v)
	}
	group := c.DefaultQuery("group", "true") != "false"

	page, err := h.NotificationsSvc.ListNotificationActivity(c.Request.Context(), service.NotificationActivityFilter{
		Search:  c.Query("search"),
		Channel: c.Query("channel"),
		Status:  c.Query("status"),
		Group:   group,
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load notification activity")
		return
	}
	response.OK(c, http.StatusOK, page)
}

func (h *Handler) ListNotificationChannels(c *gin.Context) {
	channels, err := h.NotificationsSvc.ListNotificationChannels(c.Request.Context())
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load notification channels")
		return
	}
	response.OK(c, http.StatusOK, NotificationChannelListResponse{Items: channels})
}

func (h *Handler) TestEmail(c *gin.Context) {
	var input TestEmailRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "An email address is required")
		return
	}
	notificationID, err := h.NotificationsSvc.QueueTestEmail(c.Request.Context(), input.To)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", err.Error())
		return
	}
	h.auditAction(c, "notification_delivery.test_email_queued", map[string]any{
		"notification_id": notificationID.String(),
		"channel":         "email",
	})
	response.OK(c, http.StatusAccepted, TestEmailResponse{NotificationID: notificationID.String(), Status: "QUEUED"})
}

// signedInUsername returns the signed-in user's username, or their ID.
func signedInUsername(c *gin.Context) string {
	if user, ok := c.Get("user"); ok {
		if authUser, ok := user.(*keycloak.AuthUser); ok && authUser != nil && authUser.Username != "" {
			return authUser.Username
		}
	}
	return c.GetString("user_id")
}
