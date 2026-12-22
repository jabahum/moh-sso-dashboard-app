package notifications

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/internal/model"
	"github.com/moh-sso-dashboard/internal/service"
)

// notificationViewer is the signed-in person and every audience that matches
// them: their user ID, each realm role, each permission, and the legacy
// "admin" or "user" role the bell used before notifications were personal.
func notificationViewer(c *gin.Context) (model.NotificationViewer, bool) {
	authContext, ok := authz.FromGin(c)
	userID := strings.TrimSpace(authContext.UserID)
	if !ok || userID == "" {
		return model.NotificationViewer{}, false
	}

	seen := map[string]bool{}
	audiences := make([]string, 0, 4+len(authContext.RealmRoles)+len(authContext.Permissions))
	add := func(audience string) {
		if !seen[audience] {
			seen[audience] = true
			audiences = append(audiences, audience)
		}
	}

	add(model.UserAudience(userID))
	for _, role := range authContext.RealmRoles {
		if role = strings.TrimSpace(role); role != "" {
			add(model.RoleAudience(role))
		}
	}
	if authContext.IsAdmin {
		add(model.RoleAudience("admin"))
	} else {
		add(model.RoleAudience("user"))
	}
	for _, permission := range authContext.Permissions {
		if p := strings.TrimSpace(string(permission)); p != "" {
			add(model.PermissionAudience(p))
		}
	}

	return model.NotificationViewer{UserID: userID, Audiences: audiences}, true
}

func (h *Handler) requireViewer(c *gin.Context) (model.NotificationViewer, bool) {
	viewer, ok := notificationViewer(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "UNAUTHORIZED", "Sign in to see your notifications")
	}
	return viewer, ok
}

func notificationNotFound(c *gin.Context) {
	response.Fail(c, http.StatusNotFound, "NOTIFICATION_NOT_FOUND", "Notification not found")
}

// ListMyNotifications lists the signed-in person's notifications, newest first.
func (h *Handler) ListMyNotifications(c *gin.Context) {
	viewer, ok := h.requireViewer(c)
	if !ok {
		return
	}

	limit := int32(20)
	if v, err := strconv.Atoi(c.Query("limit")); err == nil && v > 0 {
		limit = int32(v)
	}
	offset := int32(0)
	if v, err := strconv.Atoi(c.Query("offset")); err == nil && v >= 0 {
		offset = int32(v)
	}

	items, err := h.NotificationsSvc.ListInbox(c.Request.Context(), viewer, c.Query("unread") == "true", limit, offset)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list notifications")
		return
	}
	response.OK(c, http.StatusOK, toNotificationResponses(items))
}

// CountMyNotifications counts the signed-in person's notifications.
func (h *Handler) CountMyNotifications(c *gin.Context) {
	h.countMyNotifications(c, false)
}

// CountMyUnreadNotifications counts the signed-in person's unread notifications.
func (h *Handler) CountMyUnreadNotifications(c *gin.Context) {
	h.countMyNotifications(c, true)
}

func (h *Handler) countMyNotifications(c *gin.Context, unreadOnly bool) {
	viewer, ok := h.requireViewer(c)
	if !ok {
		return
	}
	count, err := h.NotificationsSvc.CountInbox(c.Request.Context(), viewer, unreadOnly)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to count notifications")
		return
	}
	response.OK(c, http.StatusOK, CountResponse{Count: count})
}

// GetMyNotification returns one of the signed-in person's notifications.
func (h *Handler) GetMyNotification(c *gin.Context) {
	viewer, ok := h.requireViewer(c)
	if !ok {
		return
	}
	n, err := h.NotificationsSvc.GetInboxNotification(c.Request.Context(), viewer, c.Param("id"))
	if errors.Is(err, service.ErrNotificationNotFound) {
		notificationNotFound(c)
		return
	}
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch notification")
		return
	}
	response.OK(c, http.StatusOK, toNotificationResponse(*n))
}

// MarkMyNotificationRead marks one notification read for the signed-in person only.
func (h *Handler) MarkMyNotificationRead(c *gin.Context) {
	viewer, ok := h.requireViewer(c)
	if !ok {
		return
	}
	err := h.NotificationsSvc.MarkInboxRead(c.Request.Context(), viewer, c.Param("id"))
	if errors.Is(err, service.ErrNotificationNotFound) {
		notificationNotFound(c)
		return
	}
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to mark notification as read")
		return
	}
	c.Status(http.StatusNoContent)
}

// MarkAllMyNotificationsRead marks every notification in the signed-in
// person's feed read, for them only.
func (h *Handler) MarkAllMyNotificationsRead(c *gin.Context) {
	viewer, ok := h.requireViewer(c)
	if !ok {
		return
	}
	marked, err := h.NotificationsSvc.MarkAllInboxRead(c.Request.Context(), viewer)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to mark notifications as read")
		return
	}
	response.OK(c, http.StatusOK, MarkAllReadResponse{Marked: marked})
}

// DismissMyNotification hides a notification from the signed-in person's
// feed. Other people still see it.
func (h *Handler) DismissMyNotification(c *gin.Context) {
	viewer, ok := h.requireViewer(c)
	if !ok {
		return
	}
	err := h.NotificationsSvc.DismissInboxNotification(c.Request.Context(), viewer, c.Param("id"))
	if errors.Is(err, service.ErrNotificationNotFound) {
		notificationNotFound(c)
		return
	}
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to dismiss notification")
		return
	}
	c.Status(http.StatusNoContent)
}
