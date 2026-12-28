package platform

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/response"
)

// Errors an access request service returns; each has its own response.
var (
	ErrRoleNotRequestable   = errors.New("this role cannot be requested")
	ErrRoleAlreadyHeld      = errors.New("the person already has this role")
	ErrAccessRequestPending = errors.New("the person already has a request for this role waiting for review")
	ErrRequestUserNotFound  = errors.New("no account with this user ID")
	ErrAccessRequestQuota   = errors.New("application access request quota exceeded")
)

// AccessRequestInput asks for one of the calling application's roles for a
// person, from inside the application. Portal reviewers decide it as they do
// requests made in the portal; approving gives the person the role.
type AccessRequestInput struct {
	// ID is the application's own ID for the request (from the path).
	ID string `json:"-"`
	// UserID is the person's Keycloak user ID.
	UserID string `json:"userId" binding:"required"`
	// Role is one of the calling application's roles.
	Role string `json:"role" binding:"required"`
	// Reason tells reviewers why, at most 500 characters.
	Reason string `json:"reason,omitempty"`
}

// AccessRequestStatus is an access request the application filed.
type AccessRequestStatus struct {
	ID     string `json:"id"`
	UserID string `json:"userId"`
	Role   string `json:"role"`
	// Status is pending, approved, rejected or cancelled.
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
	// DecidedAt is when it was approved, rejected or cancelled.
	DecidedAt string `json:"decidedAt,omitempty"`
	// PortalURL is where the person follows their requests in the portal.
	PortalURL string `json:"portalUrl,omitempty"`
	// Created is true when this call filed the request.
	Created bool `json:"created"`
}

// AccessRequestService files and reads access requests for an application.
type AccessRequestService interface {
	FileAccessRequest(ctx context.Context, applicationID string, input AccessRequestInput) (AccessRequestStatus, error)
	// GetAccessRequest returns sql.ErrNoRows for a request the application
	// didn't file.
	GetAccessRequest(ctx context.Context, applicationID string, id string) (AccessRequestStatus, error)
}

// PutAccessRequest files an access request for a person, for one of the
// calling application's roles.
func (h *Handler) PutAccessRequest(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var input AccessRequestInput
	if err := c.ShouldBindJSON(&input); err != nil {
		fail(c, ErrInvalid)
		return
	}
	input.ID, input.Role, input.Reason = strings.TrimSpace(c.Param("id")), strings.TrimSpace(input.Role), strings.TrimSpace(input.Reason)
	id, err := uuid.Parse(strings.TrimSpace(input.UserID))
	if !idempotencyPattern.MatchString(input.ID) || err != nil || id == uuid.Nil || input.Role == "" || len([]rune(input.Reason)) > 500 {
		fail(c, ErrInvalid)
		return
	}
	input.UserID = id.String()
	if h.AccessRequests == nil {
		fail(c, ErrUnavailable)
		return
	}
	p := c.MustGet("platform_principal").(Principal)
	result, err := h.AccessRequests.FileAccessRequest(c.Request.Context(), p.ApplicationID, input)
	if err != nil {
		fail(c, err)
		return
	}
	if result.Created {
		response.OK(c, http.StatusCreated, result)
		return
	}
	response.OK(c, http.StatusOK, result)
}

// GetAccessRequest returns an access request the calling application filed.
func (h *Handler) GetAccessRequest(c *gin.Context) {
	if h.AccessRequests == nil {
		fail(c, ErrUnavailable)
		return
	}
	p := c.MustGet("platform_principal").(Principal)
	result, err := h.AccessRequests.GetAccessRequest(c.Request.Context(), p.ApplicationID, c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, http.StatusOK, result)
}
