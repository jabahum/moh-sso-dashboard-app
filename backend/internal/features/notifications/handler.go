package notifications

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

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
	// PhoneVerification (optional) confirms people's phone numbers by SMS code.
	PhoneVerification *service.PhoneVerificationService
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

	limit, offset := pageParams(c, service.DefaultNotificationDeliveriesPage, service.MaxNotificationDeliveriesPage)
	deliveries, total, err := h.NotificationsSvc.ListNotificationDeliveries(
		c.Request.Context(),
		notificationID,
		limit,
		offset,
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

	items := toNotificationDeliveryResponses(deliveries)
	h.attachInAppReads(c.Request.Context(), notificationID, items)
	h.attachOutboxEmails(c.Request.Context(), items)
	response.OK(c, http.StatusOK, NotificationDeliveryListResponse{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}

// pageParams reads limit and offset from the query: limit falls back to
// fallback when missing or invalid and is capped at maxLimit.
func pageParams(c *gin.Context, fallback, maxLimit int32) (int32, int32) {
	limit, offset := fallback, int32(0)
	if v, err := strconv.Atoi(c.Query("limit")); err == nil && v > 0 {
		limit = int32(min(v, int(maxLimit)))
	}
	if v, err := strconv.Atoi(c.Query("offset")); err == nil && v >= 0 {
		offset = int32(min(v, math.MaxInt32))
	}
	return limit, offset
}

// attachInAppReads adds who has read the notification to its in-app
// deliveries: an in-app delivery is stored at once, so being read is what
// shows it reached anyone. A failed lookup leaves the list as it is.
func (h *Handler) attachInAppReads(ctx context.Context, notificationID uuid.UUID, items []NotificationDeliveryResponse) {
	hasInApp := false
	for _, item := range items {
		if item.Channel == string(model.NotificationChannelInApp) {
			hasInApp = true
			break
		}
	}
	if !hasInApp {
		return
	}
	count, firstReadAt, err := h.NotificationsSvc.NotificationReads(ctx, notificationID)
	if err != nil {
		return
	}
	for i := range items {
		if items[i].Channel != string(model.NotificationChannelInApp) {
			continue
		}
		readCount := count
		items[i].ReadCount = &readCount
		if firstReadAt != nil {
			items[i].FirstReadAt = firstReadAt.UTC().Format(time.RFC3339)
		}
	}
}

// attachOutboxEmails adds, to each email delivery handed to the email outbox,
// that outbox email and the outcome it reached. A failed lookup leaves the
// deliveries as they are.
func (h *Handler) attachOutboxEmails(ctx context.Context, items []NotificationDeliveryResponse) {
	ids := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		if item.Channel != string(model.NotificationChannelEmail) {
			continue
		}
		if id, err := uuid.Parse(item.ID); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	rows, err := h.NotificationsSvc.EmailOutboxForDeliveries(ctx, ids)
	if err != nil {
		return
	}
	byDelivery := make(map[string]*DeliveryEmailResponse, len(rows))
	for _, row := range rows {
		byDelivery[row.DeliveryID] = &DeliveryEmailResponse{
			OutboxID:    row.ID.String(),
			Status:      row.Status,
			Attempts:    row.Attempts,
			MaxAttempts: row.MaxAttempts,
			LastError:   nullStringValue(row.LastError),
			SentAt:      nullTimeValue(row.SentAt),
		}
	}
	for i := range items {
		email := byDelivery[items[i].ID]
		if email == nil {
			continue
		}
		items[i].Email = email
		items[i].Outcome = deliveryOutcome(items[i].Channel, items[i].Status, email)
	}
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

	items := toNotificationDeliveryResponses(deliveries)
	h.attachOutboxEmails(c.Request.Context(), items)
	response.OK(c, http.StatusOK, NotificationDeliveryListResponse{
		Items:  items,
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

	items := []NotificationDeliveryResponse{toNotificationDeliveryResponse(delivery)}
	h.attachOutboxEmails(c.Request.Context(), items)
	response.OK(c, http.StatusOK, items[0])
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
		failDeliveryAction(c, err, "Failed to retry notification delivery")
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
		failDeliveryAction(c, err, "Failed to cancel notification delivery")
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

	response.OK(c, http.StatusOK, h.preferencesResponse(preferences))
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
		if errors.Is(err, service.ErrInvalidPreferences) {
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

	response.OK(c, http.StatusOK, h.preferencesResponse(preferences))
}

/* =========================================================
 * Helpers
 * ========================================================= */

// signedInEmail returns the signed-in user's email address, or "".
func signedInEmail(c *gin.Context) string {
	if user, ok := c.Get("user"); ok {
		if authUser, ok := user.(*keycloak.AuthUser); ok && authUser != nil {
			return authUser.Email
		}
	}
	return ""
}

// dropStoredFileReferences clears blob_id from request attachments: a stored
// file is referenced only by the portal itself, never named by a caller.
func dropStoredFileReferences(input *model.Notification) {
	for i := range input.Deliveries {
		for j := range input.Deliveries[i].Attachments {
			input.Deliveries[i].Attachments[j].BlobID = ""
		}
	}
}

// failDeliveryAction answers a retry or cancel that changed nothing: 404 for
// an unknown delivery, 409 with the reason when its state does not allow it.
func failDeliveryAction(c *gin.Context, err error, fallback string) {
	var stateErr *service.DeliveryStateError
	switch {
	case errors.Is(err, service.ErrDeliveryNotFound):
		response.Fail(c, http.StatusNotFound, "NOT_FOUND", "Notification delivery not found")
	case errors.As(err, &stateErr):
		message := stateErr.Error()
		response.Fail(c, http.StatusConflict, "INVALID_DELIVERY_STATE", strings.ToUpper(message[:1])+message[1:])
	default:
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
