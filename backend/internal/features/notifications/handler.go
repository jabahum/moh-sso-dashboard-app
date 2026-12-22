package notifications

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
	"github.com/moh-sso-dashboard/internal/service"
)

type Handler struct {
	NotificationsSvc service.NotificationsService
	auditService     *service.AuditService
}

func NewHandler(
	svc service.NotificationsService,
	auditService ...*service.AuditService,
) *Handler {
	var audit *service.AuditService
	if len(auditService) > 0 {
		audit = auditService[0]
	}

	return &Handler{
		NotificationsSvc: svc,
		auditService:     audit,
	}
}

/* =========================================================
 * Create notification
 * ========================================================= */

func (h *Handler) Notify(c *gin.Context) {
	var input model.Notification

	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Invalid notification payload",
		)
		return
	}

	n, err := h.NotificationsSvc.Notify(c.Request.Context(), input)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to create notification",
		)
		return
	}

	response.OK(c, http.StatusCreated, toNotificationResponse(*n))
}

/* =========================================================
 * List notifications
 * ========================================================= */

func (h *Handler) ListNotifications(c *gin.Context) {
	role := getTargetRole(c)

	// unread (optional)
	var unread *bool
	if v := c.Query("unread"); v != "" {
		b := v == "true"
		unread = &b
	}

	// limit
	limit := int32(20)
	if v := c.Query("limit"); v != "" {
		if l, err := strconv.Atoi(v); err == nil && l > 0 {
			limit = int32(l)
		}
	}

	// offset
	offset := int32(0)
	if v := c.Query("offset"); v != "" {
		if o, err := strconv.Atoi(v); err == nil && o >= 0 {
			offset = int32(o)
		}
	}

	notifications, err := h.NotificationsSvc.ListNotifications(
		c.Request.Context(),
		role,
		unread,
		limit,
		offset,
	)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to list notifications",
		)
		return
	}

	response.OK(c, http.StatusOK, toNotificationResponses(notifications))
}

/* =========================================================
 * Get notification by ID
 * ========================================================= */

func (h *Handler) GetNotificationByID(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Notification ID is required",
		)
		return
	}

	n, err := h.NotificationsSvc.GetNotificationByID(
		c.Request.Context(),
		id,
	)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to fetch notification",
		)
		return
	}

	if n == nil {
		response.Fail(
			c,
			http.StatusNotFound,
			"NOTIFICATION_NOT_FOUND",
			"Notification not found",
		)
		return
	}

	response.OK(c, http.StatusOK, toNotificationResponse(*n))
}

/* =========================================================
 * Mark notification as read
 * ========================================================= */

func (h *Handler) MarkNotificationAsRead(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Notification ID is required",
		)
		return
	}

	if err := h.NotificationsSvc.MarkNotificationAsRead(
		c.Request.Context(),
		id,
	); err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to mark notification as read",
		)
		return
	}

	c.Status(http.StatusNoContent)
}

/* =========================================================
 * Delete notification
 * ========================================================= */

func (h *Handler) DeleteNotification(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Notification ID is required",
		)
		return
	}

	if err := h.NotificationsSvc.DeleteNotification(
		c.Request.Context(),
		id,
	); err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to delete notification",
		)
		return
	}

	c.Status(http.StatusNoContent)
}

/* =========================================================
 * Delete old notifications
 * ========================================================= */

func (h *Handler) DeleteOldNotifications(c *gin.Context) {
	if err := h.NotificationsSvc.DeleteOldNotifications(
		c.Request.Context(),
	); err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to cleanup notifications",
		)
		return
	}

	c.Status(http.StatusNoContent)
}

/* =========================================================
 * Counts
 * ========================================================= */

func (h *Handler) CountNotifications(c *gin.Context) {
	role := getTargetRole(c)

	count, err := h.NotificationsSvc.CountNotifications(
		c.Request.Context(),
		role,
	)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to count notifications",
		)
		return
	}

	response.OK(c, http.StatusOK, CountResponse{Count: count})
}

func (h *Handler) CountUnreadNotificationsCount(c *gin.Context) {
	role := getTargetRole(c)

	count, err := h.NotificationsSvc.CountUnreadNotificationsCount(
		c.Request.Context(),
		role,
	)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to count unread notifications",
		)
		return
	}

	response.OK(c, http.StatusOK, CountResponse{Count: count})
}

/* =========================================================
 * Delivery history
 * ========================================================= */

func (h *Handler) ListNotificationDeliveries(c *gin.Context) {
	notificationID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Valid notification ID is required",
		)
		return
	}

	deliveries, err := h.NotificationsSvc.ListNotificationDeliveries(
		c.Request.Context(),
		notificationID,
	)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to list notification deliveries",
		)
		return
	}

	response.OK(c, http.StatusOK, toNotificationDeliveryResponses(deliveries))
}

func (h *Handler) ListAllNotificationDeliveries(c *gin.Context) {
	limit := int32(20)
	if v := c.Query("limit"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			limit = int32(parsed)
		}
	}

	offset := int32(0)
	if v := c.Query("offset"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed >= 0 {
			offset = int32(parsed)
		}
	}

	deliveries, total, err := h.NotificationsSvc.ListAllNotificationDeliveries(
		c.Request.Context(),
		service.NotificationDeliveryListFilter{
			Channel: c.Query("channel"),
			Status:  c.Query("status"),
			Search:  c.Query("search"),
			Limit:   limit,
			Offset:  offset,
		},
	)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to list notification deliveries",
		)
		return
	}

	response.OK(c, http.StatusOK, NotificationDeliveryListResponse{
		Items:  toNotificationDeliveryResponses(deliveries),
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}

func (h *Handler) ListNotificationDeliveryMetrics(c *gin.Context) {
	metrics, err := h.NotificationsSvc.ListNotificationDeliveryMetrics(c.Request.Context())
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to list notification delivery metrics",
		)
		return
	}

	response.OK(c, http.StatusOK, NotificationDeliveryMetricsResponse{
		Items: toNotificationDeliveryMetricResponses(metrics),
	})
}

func (h *Handler) GetNotificationDelivery(c *gin.Context) {
	deliveryID, err := uuid.Parse(c.Param("deliveryID"))
	if err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Valid notification delivery ID is required",
		)
		return
	}

	delivery, err := h.NotificationsSvc.GetNotificationDelivery(c.Request.Context(), deliveryID)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to fetch notification delivery",
		)
		return
	}

	response.OK(c, http.StatusOK, toNotificationDeliveryResponse(delivery))
}

func (h *Handler) RetryNotificationDelivery(c *gin.Context) {
	deliveryID, err := uuid.Parse(c.Param("deliveryID"))
	if err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Valid notification delivery ID is required",
		)
		return
	}

	delivery, _ := h.NotificationsSvc.GetNotificationDelivery(c.Request.Context(), deliveryID)

	if err := h.NotificationsSvc.RetryNotificationDelivery(
		c.Request.Context(),
		deliveryID,
	); err != nil {
		status := http.StatusInternalServerError
		code := "INTERNAL_ERROR"
		message := "Failed to retry notification delivery"

		if err.Error() == "sent notification deliveries cannot be retried" {
			status = http.StatusConflict
			code = "INVALID_DELIVERY_STATE"
			message = "Sent notification deliveries cannot be retried"
		}

		response.Fail(c, status, code, message)
		return
	}

	h.auditDeliveryAction(c, "notification_delivery.retry", deliveryID, delivery, map[string]any{
		"status": "RETRY",
	})

	response.OK(
		c,
		http.StatusOK,
		DeliveryRetryResponse{
			ID:     deliveryID.String(),
			Status: "RETRY",
		},
	)
}

func (h *Handler) CancelNotificationDelivery(c *gin.Context) {
	deliveryID, err := uuid.Parse(c.Param("deliveryID"))
	if err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Valid notification delivery ID is required",
		)
		return
	}

	delivery, _ := h.NotificationsSvc.GetNotificationDelivery(c.Request.Context(), deliveryID)

	if err := h.NotificationsSvc.CancelNotificationDelivery(c.Request.Context(), deliveryID); err != nil {
		status := http.StatusInternalServerError
		code := "INTERNAL_ERROR"
		message := "Failed to cancel notification delivery"

		if err.Error() == "sent notification deliveries cannot be cancelled" {
			status = http.StatusConflict
			code = "INVALID_DELIVERY_STATE"
			message = "Sent notification deliveries cannot be cancelled"
		}

		response.Fail(c, status, code, message)
		return
	}

	h.auditDeliveryAction(c, "notification_delivery.cancel", deliveryID, delivery, map[string]any{
		"status": "CANCELLED",
	})

	response.OK(c, http.StatusOK, DeliveryActionResponse{
		ID:     deliveryID.String(),
		Status: "CANCELLED",
	})
}

func (h *Handler) TestSMS(c *gin.Context) {
	var input TestSMSRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"SMS recipient and message are required",
		)
		return
	}

	notificationID, err := h.NotificationsSvc.QueueTestSMS(
		c.Request.Context(),
		input.To,
		input.Message,
	)
	if err != nil {
		status := http.StatusInternalServerError
		code := "INTERNAL_ERROR"
		message := "Failed to queue test SMS"
		if err.Error() == "sms delivery is disabled" {
			status = http.StatusServiceUnavailable
			code = "SMS_DISABLED"
			message = "SMS delivery is disabled"
		}

		response.Fail(c, status, code, message)
		return
	}

	h.auditAction(c, "notification_delivery.test_sms_queued", map[string]any{
		"notification_id": notificationID.String(),
		"channel":         "sms",
	})

	response.OK(c, http.StatusAccepted, TestSMSResponse{
		NotificationID: notificationID.String(),
		Status:         "PENDING",
	})
}

/* =========================================================
 * User notification preferences
 * ========================================================= */

func (h *Handler) GetNotificationPreferences(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		response.Fail(
			c,
			http.StatusUnauthorized,
			"UNAUTHENTICATED",
			"Authenticated user is required",
		)
		return
	}

	preferences, err := h.NotificationsSvc.GetNotificationPreferences(
		c.Request.Context(),
		userID,
	)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to fetch notification preferences",
		)
		return
	}

	response.OK(c, http.StatusOK, toNotificationPreferencesResponse(preferences))
}

func (h *Handler) auditDeliveryAction(
	c *gin.Context,
	action string,
	deliveryID uuid.UUID,
	delivery db.NotificationDelivery,
	extra map[string]any,
) {
	metadata := map[string]any{
		"delivery_id": deliveryID.String(),
	}

	if delivery.ID != uuid.Nil {
		metadata["notification_id"] = delivery.NotificationID.String()
		metadata["channel"] = delivery.Channel
		metadata["previous_status"] = delivery.Status
		if delivery.Provider.Valid {
			metadata["provider"] = delivery.Provider.String
		}
	}

	for key, value := range extra {
		metadata[key] = value
	}

	h.auditAction(c, action, metadata)
}

func (h *Handler) auditAction(c *gin.Context, action string, metadata map[string]any) {
	if h == nil || h.auditService == nil {
		return
	}

	userID := uuid.NullUUID{}
	if rawUserID := c.GetString("user_id"); rawUserID != "" {
		if parsed, err := uuid.Parse(rawUserID); err == nil {
			userID = uuid.NullUUID{UUID: parsed, Valid: true}
		}
	}

	_ = h.auditService.Log(c.Request.Context(), userID, action, metadata)
}

func (h *Handler) UpdateNotificationPreferences(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		response.Fail(
			c,
			http.StatusUnauthorized,
			"UNAUTHENTICATED",
			"Authenticated user is required",
		)
		return
	}

	var input UpdateNotificationPreferencesRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Invalid notification preferences payload",
		)
		return
	}

	preferences, err := h.NotificationsSvc.UpdateNotificationPreferences(
		c.Request.Context(),
		userID,
		service.UpdateNotificationPreferencesInput{
			Email:           signedInEmail(c),
			EmailEnabled:    input.EmailEnabled,
			SMSEnabled:      input.SMSEnabled,
			PhoneNumber:     input.PhoneNumber,
			QuietHoursStart: input.QuietHoursStart,
			QuietHoursEnd:   input.QuietHoursEnd,
		},
	)
	if err != nil {
		status := http.StatusInternalServerError
		code := "INTERNAL_ERROR"
		message := "Failed to update notification preferences"
		if isNotificationPreferencesValidationError(err) {
			status = http.StatusBadRequest
			code = "VALIDATION_FAILED"
			message = err.Error()
		}

		response.Fail(
			c,
			status,
			code,
			message,
		)
		return
	}

	response.OK(c, http.StatusOK, toNotificationPreferencesResponse(preferences))
}

/* =========================================================
 * Helpers
 * ========================================================= */

func getTargetRole(c *gin.Context) string {
	if isAdmin, ok := c.Get("is_admin"); ok && isAdmin == true {
		return "admin"
	}

	if roles, ok := c.Get("client_roles"); ok {
		if cr, ok := roles.(map[string][]string); ok && len(cr) > 0 {
			return "user"
		}
	}

	return "user"
}

func isNotificationPreferencesValidationError(err error) bool {
	if err == nil {
		return false
	}

	switch err.Error() {
	case "phone number is required",
		"phone number must include country code",
		"phone number must be 8 to 15 digits",
		"phone number is required when SMS notifications are enabled",
		"quiet_hours_start must use HH:MM format",
		"quiet_hours_end must use HH:MM format":
		return true
	default:
		return false
	}
}

// signedInEmail returns the signed-in user's email address, or "".
func signedInEmail(c *gin.Context) string {
	if user, ok := c.Get("user"); ok {
		if authUser, ok := user.(*keycloak.AuthUser); ok && authUser != nil {
			return authUser.Email
		}
	}
	return ""
}
