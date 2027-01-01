package email

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/moh-sso-dashboard/internal/http/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{
		service: service,
	}
}

func recipientValidationMessage(req SendEmailRequest, directRecipientCount int) string {
	if len(req.ToGroups) == 0 && len(req.ToGroupPaths) == 0 &&
		len(req.ToHealthContexts) == 0 && directRecipientCount == 0 {
		return "Select at least one email address, recipient group, or health context"
	}

	if len(req.ToGroups) > 0 || len(req.ToGroupPaths) > 0 {
		return "The selected groups contain no users with valid email addresses"
	}

	return "At least one valid recipient is required"
}

// Send sends an email to people typed in by address straight away. An email
// to groups or work areas is queued instead, one copy per person (see
// deliver).
func (h *Handler) Send(c *gin.Context) { h.deliver(c, false) }

// Queue queues an email for the background worker.
func (h *Handler) Queue(c *gin.Context) { h.deliver(c, true) }

// deliver sends or queues an email written in the admin console. The sender,
// reply-to address, headers and metadata are the portal's own, never the
// caller's. When groups or work areas are chosen, every person (including
// anyone typed in To, Cc or Bcc) gets their own copy, so nobody sees the
// others' addresses, and the copies are queued: sending hundreds of emails
// within one request would outlast it and tempt a second click.
func (h *Handler) deliver(c *gin.Context, queue bool) {
	var req SendEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "Invalid email payload")
		return
	}
	msg, err := mapSendEmailRequest(req)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_EMAIL_PAYLOAD", "Invalid email payload")
		return
	}
	mode := "send"
	if queue {
		mode = "queue"
	}
	msg.Metadata = map[string]string{"source": "admin-email", "delivery_mode": mode, "sent_by": c.GetString("user_id")}

	groupRecipients, err := h.service.ResolveGroupEmailRecipients(c.Request.Context(), req.ToGroups, req.ToGroupPaths)
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "INVALID_RECIPIENT_GROUPS", "Failed to resolve recipient groups")
		return
	}
	contextRecipients, err := h.service.ResolveHealthContextEmailRecipients(
		c.Request.Context(), c.GetString("user_id"), req.ToHealthContexts, req.IncludeHealthContextDescendants)
	if err != nil {
		response.Fail(c, http.StatusForbidden, "HEALTH_CONTEXT_FORBIDDEN", "One or more selected health contexts are not accessible")
		return
	}

	if len(req.ToGroups)+len(req.ToGroupPaths)+len(req.ToHealthContexts) == 0 {
		if len(msg.To) == 0 {
			response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", recipientValidationMessage(req, 0))
			return
		}
		if queue {
			err = h.service.Queue(c.Request.Context(), msg)
		} else {
			err = h.service.Send(c.Request.Context(), msg)
		}
		if err != nil {
			response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to "+mode+" email")
			return
		}
		if queue {
			response.OK(c, http.StatusAccepted, MessageResponse{Message: "email queued successfully", RecipientCount: len(msg.To)})
			return
		}
		response.OK(c, http.StatusOK, MessageResponse{Message: "email sent successfully", RecipientCount: len(msg.To)})
		return
	}

	people := uniqueAddresses(msg.To, msg.Cc, msg.Bcc, groupRecipients, contextRecipients)
	if len(people) == 0 {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", recipientValidationMessage(req, len(msg.To)))
		return
	}
	queued, err := h.service.QueueToEach(c.Request.Context(), msg, people)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to queue email")
		return
	}
	response.OK(c, http.StatusAccepted, MessageResponse{
		Message:        "email queued for each recipient",
		RecipientCount: queued,
	})
}

func (h *Handler) PreviewRecipients(c *gin.Context) {
	var req EmailRecipientPreviewRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Invalid recipient preview payload",
		)
		return
	}

	recipients, err := h.service.ResolveGroupEmailRecipients(
		c.Request.Context(),
		req.ToGroups,
		req.ToGroupPaths,
	)
	if err != nil {
		response.Fail(
			c,
			http.StatusBadRequest,
			"INVALID_RECIPIENT_GROUPS",
			"Failed to resolve recipient groups",
		)
		return
	}
	contextRecipients, err := h.service.ResolveHealthContextEmailRecipients(
		c.Request.Context(),
		c.GetString("user_id"),
		req.ToHealthContexts,
		req.IncludeHealthContextDescendants,
	)
	if err != nil {
		response.Fail(c, http.StatusForbidden, "HEALTH_CONTEXT_FORBIDDEN", "One or more selected health contexts are not accessible")
		return
	}
	people := uniqueAddresses(recipients, contextRecipients)

	response.OK(c, http.StatusOK, EmailRecipientPreviewResponse{
		RecipientCount: len(people),
		Recipients:     toAddressResponses(people),
	})
}

func (h *Handler) List(c *gin.Context) {
	limit, offset := parsePagination(c)

	items, err := h.service.List(c.Request.Context(), limit, offset)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to list emails",
		)
		return
	}

	response.OK(c, http.StatusOK, toOutboxMessageResponses(items))
}

func (h *Handler) GetByID(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Email id is required",
		)
		return
	}

	item, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		response.Fail(
			c,
			http.StatusNotFound,
			"NOT_FOUND",
			"Email not found",
		)
		return
	}

	response.OK(c, http.StatusOK, toOutboxMessageResponse(*item))
}

func (h *Handler) ListByStatus(c *gin.Context) {
	status := strings.TrimSpace(strings.ToUpper(c.Param("status")))
	if status == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Status is required",
		)
		return
	}

	limit, offset := parsePagination(c)

	items, err := h.service.ListByStatus(c.Request.Context(), status, limit, offset)
	if err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to list emails by status",
		)
		return
	}

	response.OK(c, http.StatusOK, toOutboxMessageResponses(items))
}

func (h *Handler) Retry(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Email id is required",
		)
		return
	}

	// The email is requeued in place, and only when it FAILED, so a retry can
	// never send an email that is queued, sending or already sent a second time.
	if err := h.service.Retry(c.Request.Context(), id); err != nil {
		switch {
		case errors.Is(err, ErrEmailNotFound):
			response.Fail(c, http.StatusNotFound, "NOT_FOUND", "Email not found")
		case errors.Is(err, ErrEmailNotRetryable):
			response.Fail(c, http.StatusConflict, "EMAIL_NOT_RETRYABLE", "Only failed emails can be retried")
		default:
			response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to retry email")
		}
		return
	}

	response.OK(c, http.StatusAccepted, MessageResponse{Message: "email re-queued successfully"})
}

func (h *Handler) Delete(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.Fail(
			c,
			http.StatusBadRequest,
			"VALIDATION_FAILED",
			"Email id is required",
		)
		return
	}

	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		response.Fail(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Failed to delete email",
		)
		return
	}

	response.OK(c, http.StatusOK, MessageResponse{Message: "email deleted successfully"})
}

// maxListLimit caps how many outbox emails one list request returns.
const maxListLimit = 100

func parsePagination(c *gin.Context) (int32, int32) {
	limit := int32(20)
	offset := int32(0)

	if v := strings.TrimSpace(c.Query("limit")); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 32); err == nil && parsed > 0 {
			limit = int32(min(parsed, maxListLimit))
		}
	}

	if v := strings.TrimSpace(c.Query("offset")); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 32); err == nil && parsed >= 0 {
			offset = int32(parsed)
		}
	}

	return limit, offset
}
