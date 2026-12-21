package users

import (
	"bytes"
	"encoding/csv"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/apierror"
	"github.com/moh-sso-dashboard/internal/http/response"
)

func (h *Handler) importError(c *gin.Context, err error) {
	var apiErr *apierror.APIError
	switch {
	case errors.Is(err, ErrImportJobNotFound):
		response.Fail(c, 404, "NOT_FOUND", "User import job not found")
	case errors.As(err, &apiErr):
		response.Fail(c, apiErr.HTTPStatus, apiErr.Code, apiErr.Message)
	default:
		response.Fail(c, 503, "IMPORT_UNAVAILABLE", "Unable to access the user import job. Check recent imports before submitting again")
	}
}
func (h *Handler) importActor(c *gin.Context) (string, bool) {
	c.Header("Cache-Control", "no-store")
	id, err := uuid.Parse(c.GetString("user_id"))
	if err != nil || id == uuid.Nil {
		response.Fail(c, 401, "UNAUTHORIZED", "Sign in again to access user imports")
		return "", false
	}
	if h.service.importJobs == nil {
		response.Fail(c, 503, "IMPORT_UNAVAILABLE", "Background user imports are not configured")
		return "", false
	}
	return id.String(), true
}
func (h *Handler) ListUserImportJobs(c *gin.Context) {
	actor, ok := h.importActor(c)
	if !ok {
		return
	}
	jobs, err := h.service.importJobs.List(c.Request.Context(), actor)
	if err != nil {
		h.importError(c, err)
		return
	}
	response.OK(c, 200, jobs)
}
func (h *Handler) userImportJob(c *gin.Context, limit int) (*UserImportJob, bool) {
	actor, ok := h.importActor(c)
	if !ok {
		return nil, false
	}
	id, err := uuid.Parse(c.Param("jobId"))
	if err != nil {
		h.importError(c, ErrImportJobNotFound)
		return nil, false
	}
	offset := 0
	if limit != maxImportRows {
		offset, err = strconv.Atoi(c.DefaultQuery("offset", "0"))
		if err != nil || offset < 0 || offset > maxImportRows {
			response.Fail(c, 400, "VALIDATION_FAILED", "Invalid results offset")
			return nil, false
		}
		limit, err = strconv.Atoi(c.DefaultQuery("limit", "50"))
		if err != nil || limit < 1 || limit > 100 {
			response.Fail(c, 400, "VALIDATION_FAILED", "Results page size must be between 1 and 100")
			return nil, false
		}
	}
	job, err := h.service.importJobs.Get(c.Request.Context(), actor, id.String(), offset, limit)
	if err != nil {
		h.importError(c, err)
		return nil, false
	}
	return job, true
}
func (h *Handler) GetUserImportJob(c *gin.Context) {
	job, ok := h.userImportJob(c, 50)
	if !ok {
		return
	}
	response.OK(c, 200, job)
}
func importCSVCell(value string) string {
	if len(value) > 0 && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}
func (h *Handler) DownloadUserImportResults(c *gin.Context) {
	job, ok := h.userImportJob(c, maxImportRows)
	if !ok {
		return
	}
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	_ = writer.Write([]string{"row", "username", "email", "first_name", "last_name", "status", "message", "user_id"})
	for _, row := range job.Rows {
		values := []string{strconv.Itoa(row.Row), row.Username, row.Email, row.FirstName, row.LastName, row.Status, row.Message, row.UserID}
		for i := range values {
			values[i] = importCSVCell(values[i])
		}
		_ = writer.Write(values)
	}
	writer.Flush()
	c.Header("Content-Disposition", `attachment; filename="user-import-results-`+job.ID+`.csv"`)
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buffer.Bytes())
}
func (h *Handler) RetryUserImportJob(c *gin.Context) {
	job, ok := h.userImportJob(c, maxImportRows)
	if !ok {
		return
	}
	if job.Status != "completed" && job.Status != "failed" {
		response.Fail(c, 409, "IMPORT_RUNNING", "Wait until this import stops before retrying failed rows")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var input struct {
		RequestID string `json:"request_id"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, 400, "VALIDATION_FAILED", "A retry request ID is required")
		return
	}
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	_ = writer.Write([]string{"username", "email", "first_name", "last_name"})
	count := 0
	for _, row := range job.Rows {
		if row.Status == "failed" || row.Status == "not_processed" {
			_ = writer.Write([]string{row.Username, row.Email, row.FirstName, row.LastName})
			count++
		}
	}
	writer.Flush()
	if count == 0 {
		response.Fail(c, 400, "VALIDATION_FAILED", "This import has no failed rows to retry")
		return
	}
	req := ImportUsersRequest{CSV: buffer.String(), Filename: "retry-" + job.ID + ".csv", RequestID: input.RequestID, Enabled: &job.Enabled, EmailVerified: &job.EmailVerified}
	preview, err := h.service.PreviewUserImport(c.Request.Context(), req)
	if err != nil {
		h.importError(c, err)
		return
	}
	req.ReviewToken = preview.ReviewToken
	actor, _ := uuid.Parse(job.ActorID)
	next, err := h.service.QueueUserImport(c.Request.Context(), req, actor)
	if err != nil {
		h.importError(c, err)
		return
	}
	h.audit(c, "user.import_retry_queued", map[string]interface{}{"job_id": next.ID, "previous_job_id": job.ID})
	response.OK(c, 202, next)
}
