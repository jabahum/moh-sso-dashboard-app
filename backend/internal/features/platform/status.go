package platform

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/http/response"
)

// Application statuses.
const (
	StatusOperational = "operational"
	StatusDegraded    = "degraded"
	StatusDown        = "down"
	// StatusUnknown is shown when the last report is older than
	// StatusFreshFor: the application stopped reporting.
	StatusUnknown = "unknown"
)

// StatusFreshFor is how long a status report is trusted. Report at least
// every five minutes.
const StatusFreshFor = 15 * time.Minute

// StatusInput is an application's report about itself.
type StatusInput struct {
	// Status is operational, degraded or down.
	Status string `json:"status" binding:"required"`
	// Message tells people what is wrong, at most 280 characters.
	Message string `json:"message,omitempty"`
}

// ApplicationStatus is the latest status an application reported.
type ApplicationStatus struct {
	ApplicationID string `json:"applicationId"`
	// Status is operational, degraded, down, or unknown when the report is
	// older than 15 minutes.
	Status     string `json:"status"`
	Message    string `json:"message,omitempty"`
	ReportedAt string `json:"reportedAt"`
}

// ApplicationStatusesResponse lists applications' reported statuses.
type ApplicationStatusesResponse struct {
	Items []ApplicationStatus `json:"items"`
}

// effectiveStatus turns a stored report into what people see.
func effectiveStatus(status ApplicationStatus, reportedAt, now time.Time) ApplicationStatus {
	if now.Sub(reportedAt) > StatusFreshFor {
		status.Status, status.Message = StatusUnknown, ""
	}
	status.ReportedAt = reportedAt.UTC().Format(time.RFC3339Nano)
	return status
}

// ReportStatus records the calling application's status.
func (h *Handler) ReportStatus(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var input StatusInput
	if err := c.ShouldBindJSON(&input); err != nil {
		fail(c, ErrInvalid)
		return
	}
	input.Status, input.Message = strings.TrimSpace(input.Status), strings.TrimSpace(input.Message)
	if (input.Status != StatusOperational && input.Status != StatusDegraded && input.Status != StatusDown) ||
		len([]rune(input.Message)) > 280 || hasControl(input.Message) {
		fail(c, ErrInvalid)
		return
	}
	p := c.MustGet("platform_principal").(Principal)
	result, err := h.Repository.ReportStatus(c.Request.Context(), p, input)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, http.StatusOK, result)
}

// ListApplicationStatuses returns the statuses applications reported, for
// the signed-in person's app tiles. Applications that never reported are left
// out.
func (h *Handler) ListApplicationStatuses(c *gin.Context) {
	if h == nil || h.Repository == nil {
		fail(c, ErrUnavailable)
		return
	}
	items, err := h.Repository.ListApplicationStatuses(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "private, max-age=30")
	response.OK(c, http.StatusOK, ApplicationStatusesResponse{Items: items})
}
