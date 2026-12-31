package notifications

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/internal/service"
)

// ConfirmPhoneVerificationRequest carries the code the person received.
type ConfirmPhoneVerificationRequest struct {
	Code string `json:"code" binding:"required"`
}

// SendPhoneVerificationCode sends a code to the phone number in the signed-in
// person's notification preferences.
func (h *Handler) SendPhoneVerificationCode(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		response.Fail(c, http.StatusUnauthorized, "UNAUTHENTICATED", "Authenticated user is required")
		return
	}
	if h.PhoneVerification == nil {
		response.Fail(c, http.StatusServiceUnavailable, "PHONE_VERIFICATION_UNAVAILABLE", service.ErrPhoneVerificationNoSMS.Error())
		return
	}
	sent, err := h.PhoneVerification.SendCode(c.Request.Context(), userID)
	if err != nil {
		h.failPhoneVerification(c, err)
		return
	}
	h.auditAction(c, "PHONE_VERIFICATION_SENT", map[string]any{})
	response.OK(c, http.StatusOK, sent)
}

// ConfirmPhoneVerificationCode checks the code and marks the phone number
// verified, returning the updated preferences.
func (h *Handler) ConfirmPhoneVerificationCode(c *gin.Context) {
	userID := c.GetString("user_id")
	if userID == "" {
		response.Fail(c, http.StatusUnauthorized, "UNAUTHENTICATED", "Authenticated user is required")
		return
	}
	if h.PhoneVerification == nil {
		response.Fail(c, http.StatusServiceUnavailable, "PHONE_VERIFICATION_UNAVAILABLE", service.ErrPhoneVerificationNoSMS.Error())
		return
	}
	var input ConfirmPhoneVerificationRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "Enter the code you received")
		return
	}
	if err := h.PhoneVerification.ConfirmCode(c.Request.Context(), userID, input.Code); err != nil {
		h.failPhoneVerification(c, err)
		return
	}
	h.auditAction(c, "PHONE_VERIFIED", map[string]any{})
	preferences, err := h.NotificationsSvc.GetNotificationPreferences(c.Request.Context(), userID)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch notification preferences")
		return
	}
	response.OK(c, http.StatusOK, h.preferencesResponse(preferences))
}

func (h *Handler) failPhoneVerification(c *gin.Context, err error) {
	var limited *service.PhoneVerificationRateLimited
	switch {
	case errors.As(err, &limited):
		c.Header("Retry-After", strconv.Itoa(int(limited.RetryAfter.Seconds())+1))
		response.Fail(c, http.StatusTooManyRequests, "PHONE_VERIFICATION_RATE_LIMITED", limited.Error())
	case errors.Is(err, service.ErrPhoneVerificationNoSMS):
		response.Fail(c, http.StatusServiceUnavailable, "PHONE_VERIFICATION_UNAVAILABLE", err.Error())
	case errors.Is(err, service.ErrPhoneAlreadyVerified):
		response.Fail(c, http.StatusConflict, "PHONE_ALREADY_VERIFIED", err.Error())
	case service.IsPhoneVerificationUserError(err):
		response.Fail(c, http.StatusBadRequest, "PHONE_VERIFICATION_FAILED", err.Error())
	default:
		response.Fail(c, http.StatusBadGateway, "PHONE_VERIFICATION_ERROR", "The verification code could not be sent or checked; try again shortly")
	}
}

// preferencesResponse adds whether verification is required to the person's
// preferences.
func (h *Handler) preferencesResponse(preferences service.NotificationPreferences) NotificationPreferencesResponse {
	res := toNotificationPreferencesResponse(preferences)
	res.PhoneVerificationRequired = h.PhoneVerification.Required()
	return res
}
