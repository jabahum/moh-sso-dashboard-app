package users

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/http/apierror"
	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/internal/keycloak"
)

// maxAccountRequestBody keeps a public submission small.
const maxAccountRequestBody = 16 << 10

func (h *Handler) failAccountRequest(c *gin.Context, err error) {
	var apiErr *apierror.APIError
	switch {
	case errors.Is(err, ErrAccountRequestInvalid):
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", strings.TrimPrefix(err.Error(), ErrAccountRequestInvalid.Error()+": "))
	case errors.Is(err, ErrAccountRequestNotFound):
		response.Fail(c, http.StatusNotFound, "ACCOUNT_REQUEST_NOT_FOUND", err.Error())
	case errors.Is(err, ErrAccountRequestDecided):
		response.Fail(c, http.StatusConflict, "ACCOUNT_REQUEST_DECIDED", err.Error())
	case errors.Is(err, ErrAccountRequestLinkInvalid):
		response.Fail(c, http.StatusGone, "ACCOUNT_REQUEST_LINK_INVALID", err.Error())
	case errors.Is(err, ErrAccountRequestBusy):
		response.Fail(c, http.StatusConflict, "ACCOUNT_REQUEST_BUSY", err.Error())
	case errors.Is(err, keycloak.ErrUserConflict):
		response.Fail(c, http.StatusConflict, "USER_EXISTS",
			"An account with this username or email already exists. Choose another username, or reject the request and give the existing account access from Users.")
	case errors.As(err, &apiErr):
		response.Fail(c, apiErr.HTTPStatus, apiErr.Code, apiErr.Message)
	default:
		response.Fail(c, http.StatusInternalServerError, "INTERNAL_ERROR", "The account request could not be processed")
	}
}

// GetAccountRequestForm: the choices for the public account request form.
func (h *Handler) GetAccountRequestForm(c *gin.Context) {
	form, err := h.service.AccountRequestForm(c.Request.Context())
	if err != nil {
		h.failAccountRequest(c, err)
		return
	}
	response.OK(c, http.StatusOK, form)
}

// SubmitAccountRequest files a request for an account from the public form.
func (h *Handler) SubmitAccountRequest(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxAccountRequestBody)
	var input AccountRequestInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "Invalid request payload")
		return
	}
	if err := h.service.SubmitAccountRequest(c.Request.Context(), input); err != nil {
		h.failAccountRequest(c, err)
		return
	}
	// confirmEmail: the person must open the link emailed to them before
	// anyone reviews the request.
	response.OK(c, http.StatusAccepted, gin.H{"received": true, "confirmEmail": h.service.confirmsAccountRequests()})
}

type confirmAccountRequestInput struct {
	Token string `json:"token"`
}

// ConfirmAccountRequest: the link emailed to the address on a request was
// opened; the request now goes to reviewers.
func (h *Handler) ConfirmAccountRequest(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var input confirmAccountRequestInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "Invalid request payload")
		return
	}
	if err := h.service.ConfirmAccountRequest(c.Request.Context(), input.Token); err != nil {
		h.failAccountRequest(c, err)
		return
	}
	response.OK(c, http.StatusOK, gin.H{"confirmed": true})
}

// ListAccountRequests: account requests for review, filtered by ?status=.
func (h *Handler) ListAccountRequests(c *gin.Context) {
	requests, err := h.service.ListAccountRequests(c.Request.Context(), c.Query("status"))
	if err != nil {
		h.failAccountRequest(c, err)
		return
	}
	response.OK(c, http.StatusOK, requests)
}

// ApproveAccountRequest creates the account and gives what the reviewer chose.
func (h *Handler) ApproveAccountRequest(c *gin.Context) {
	var input ApproveAccountRequestInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "Invalid request payload")
		return
	}
	actorID, _ := uuid.Parse(c.GetString("user_id"))
	result, err := h.service.ApproveAccountRequest(c.Request.Context(), c.Param("id"), input, actorID)
	if err != nil {
		h.audit(c, "user.account_request_approve_failed", map[string]interface{}{"account_request_id": c.Param("id")})
		h.failAccountRequest(c, err)
		return
	}
	h.audit(c, "user.account_request_approved", map[string]interface{}{
		"account_request_id": c.Param("id"),
		"user_id":            result.UserID,
		"username":           result.Username,
		"applications":       input.Applications,
		"unfinished":         result.Unfinished,
	})
	h.invalidateUsersCache(c.Request.Context())
	response.OK(c, http.StatusOK, result)
}

type rejectAccountRequestInput struct {
	Note string `json:"note"`
	// EmailApplicant: left out or true emails the decision to the address on
	// the request; false records it without emailing (a request that looks
	// made up).
	EmailApplicant *bool `json:"email_applicant,omitempty"`
}

// RejectAccountRequest records the decision; no account is created.
func (h *Handler) RejectAccountRequest(c *gin.Context) {
	var input rejectAccountRequestInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, http.StatusBadRequest, "VALIDATION_FAILED", "Invalid request payload")
		return
	}
	actorID, _ := uuid.Parse(c.GetString("user_id"))
	emailApplicant := input.EmailApplicant == nil || *input.EmailApplicant
	request, err := h.service.RejectAccountRequest(c.Request.Context(), c.Param("id"), input.Note, emailApplicant, actorID)
	if err != nil {
		h.failAccountRequest(c, err)
		return
	}
	h.audit(c, "user.account_request_rejected", map[string]interface{}{"account_request_id": request.ID})
	response.OK(c, http.StatusOK, request)
}
