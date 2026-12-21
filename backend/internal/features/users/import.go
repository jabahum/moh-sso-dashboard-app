package users

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/apierror"
	"github.com/moh-sso-dashboard/internal/http/response"
	"github.com/moh-sso-dashboard/internal/keycloak"
)

const maxImportBytes = 2 * 1024 * 1024
const maxImportRows = 2000

type ImportUsersRequest struct {
	RequestID     string `json:"request_id,omitempty"`
	Filename      string `json:"filename,omitempty"`
	Offset        int    `json:"offset,omitempty"`
	CSV           string `json:"csv"`
	Enabled       *bool  `json:"enabled,omitempty"`
	EmailVerified *bool  `json:"email_verified,omitempty"`
	ReviewToken   string `json:"review_token,omitempty"`
}

type ImportUserRow struct {
	Row       int    `json:"row"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	UserID    string `json:"user_id,omitempty"`
}

type ImportUsersResult struct {
	Done        bool            `json:"done"`
	NextOffset  int             `json:"next_offset"`
	Rows        []ImportUserRow `json:"rows"`
	Ready       int             `json:"ready"`
	Created     int             `json:"created"`
	Skipped     int             `json:"skipped"`
	Failed      int             `json:"failed"`
	ReviewToken string          `json:"review_token,omitempty"`
}

func importValidation(message string) error {
	return apierror.New(http.StatusBadRequest, "VALIDATION_FAILED", message)
}

func parseImportCSV(document string) ([]ImportUserRow, error) {
	if len(document) > maxImportBytes {
		return nil, importValidation("CSV must be at most 2 MiB")
	}
	if !utf8.ValidString(document) {
		return nil, importValidation("CSV must use UTF-8 encoding")
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(document, "\uFEFF")))
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, importValidation("Upload a CSV with username,email,first_name,last_name headers")
	}
	columns := map[string]int{}
	for i, value := range header {
		name := strings.ToLower(strings.TrimSpace(value))
		switch name {
		case "username", "email", "first_name", "last_name":
		default:
			return nil, importValidation("Unsupported CSV column: " + name + ". Use username,email,first_name,last_name; manage roles separately")
		}
		if _, found := columns[name]; found {
			return nil, importValidation("Duplicate CSV header: " + name)
		}
		columns[name] = i
	}
	if len(columns) != 4 {
		return nil, importValidation("Required CSV headers: username,email,first_name,last_name")
	}
	rows := []ImportUserRow{}
	for {
		record, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return nil, importValidation("CSV could not be parsed. Check quoting and delimiters")
		}
		if len(rows) >= maxImportRows {
			return nil, importValidation("Import at most 2,000 users at a time")
		}
		line, _ := reader.FieldPos(0)
		row := ImportUserRow{Row: line, Status: "ready", Message: "Ready to create"}
		if len(record) != len(header) {
			row.Status, row.Message = "invalid", "Column count does not match the header"
			rows = append(rows, row)
			continue
		}
		value := func(name string) string { return strings.TrimSpace(record[columns[name]]) }
		row.Username, row.Email, row.FirstName, row.LastName = value("username"), value("email"), value("first_name"), value("last_name")
		invalidUsername := strings.IndexFunc(row.Username, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0
		address, emailErr := mail.ParseAddress(row.Email)
		switch {
		case row.Username == "" || len(row.Username) > 255 || invalidUsername:
			row.Status, row.Message = "invalid", "Username is required, at most 255 bytes, and cannot contain whitespace or control characters"
		case emailErr != nil || address.Address != row.Email || len(row.Email) > 254 || !strings.Contains(row.Email[strings.LastIndex(row.Email, "@")+1:], "."):
			row.Status, row.Message = "invalid", "Enter a valid email address"
		case row.FirstName == "" || row.LastName == "" || len(row.FirstName) > 255 || len(row.LastName) > 255:
			row.Status, row.Message = "invalid", "First and last names are required and must each be at most 255 bytes"
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, importValidation("CSV contains no users")
	}
	return rows, nil
}

func (s *Service) PreviewUserImport(ctx context.Context, req ImportUsersRequest) (*ImportUsersResult, error) {
	rows, err := parseImportCSV(req.CSV)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	existing, err := s.repo.ListUsers()
	if err != nil {
		return nil, apierror.New(502, "USER_LOOKUP_FAILED", "Unable to check existing users. No accounts were created")
	}
	usernames, emails := map[string]bool{}, map[string]bool{}
	for _, user := range existing {
		usernames[strings.ToLower(user.Username)] = true
		if user.Email != "" {
			emails[strings.ToLower(user.Email)] = true
		}
	}
	usernameCounts, emailCounts := map[string]int{}, map[string]int{}
	for _, row := range rows {
		if row.Status == "ready" {
			usernameCounts[strings.ToLower(row.Username)]++
			emailCounts[strings.ToLower(row.Email)]++
		}
	}
	result := &ImportUsersResult{Rows: rows}
	for i := range result.Rows {
		row := &result.Rows[i]
		if row.Status == "ready" {
			switch {
			case usernameCounts[strings.ToLower(row.Username)] > 1 || emailCounts[strings.ToLower(row.Email)] > 1:
				row.Status, row.Message = "duplicate", "Username or email appears more than once in this CSV"
			case usernames[strings.ToLower(row.Username)] || emails[strings.ToLower(row.Email)]:
				row.Status, row.Message = "exists", "An account with this username or email already exists; it will not be changed"
			}
		}
		if row.Status == "ready" {
			result.Ready++
		} else {
			result.Skipped++
		}
	}
	enabled, verified := importOptions(req)
	raw, _ := json.Marshal(struct {
		CSV               string
		Enabled, Verified bool
	}{req.CSV, enabled, verified})
	digest := sha256.Sum256(raw)
	result.ReviewToken = hex.EncodeToString(digest[:])
	return result, nil
}

// createdImportMessage tells the admin whether a created account was emailed.
func createdImportMessage(invite string) string {
	switch invite {
	case InviteSent:
		return "Account created; emailed a link to set a password"
	case InviteDeferred:
		return "Account created disabled; they will be emailed a link to set a password when it is enabled"
	}
	return "Account created, but the email to set a password could not be sent; resend it from the Users page"
}

func importOptions(req ImportUsersRequest) (bool, bool) {
	enabled, verified := true, false
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if req.EmailVerified != nil {
		verified = *req.EmailVerified
	}
	return enabled, verified
}

func (s *Service) ImportUsers(ctx context.Context, req ImportUsersRequest, actor uuid.UUID) (*ImportUsersResult, error) {
	result, err := s.PreviewUserImport(ctx, req)
	if err != nil {
		return nil, err
	}
	if req.ReviewToken == "" || req.ReviewToken != result.ReviewToken {
		return nil, apierror.New(409, "REVIEW_REQUIRED", "The file or options changed. Preview and review the import again")
	}
	if req.Offset < 0 || req.Offset >= len(result.Rows) {
		return nil, importValidation("Invalid import offset")
	}
	// Bound each request to one creation under the HTTP server's write timeout.
	// Leading skipped rows are returned with the same batch at no write cost.
	end := req.Offset
	for end < len(result.Rows) {
		ready := result.Rows[end].Status == "ready"
		end++
		if ready {
			break
		}
	}
	total := len(result.Rows)
	result.Rows = result.Rows[req.Offset:end]
	result.NextOffset, result.Done = end, end == total
	result.Skipped = 0
	enabled, verified := importOptions(req)
	result.ReviewToken, result.Ready = "", 0
	for i := range result.Rows {
		row := &result.Rows[i]
		if row.Status != "ready" {
			result.Skipped++
			continue
		}
		if ctx.Err() != nil {
			row.Status, row.Message = "not_processed", "Import interrupted. Preview the file again to check which accounts exist"
			result.Failed++
			continue
		}
		user, invite, createErr := s.CreateUserAndInvite(ctx, CreateUserRequest{Username: row.Username, Email: row.Email, FirstName: row.FirstName, LastName: row.LastName, Enabled: &enabled, EmailVerified: &verified}, actor)
		if errors.Is(createErr, keycloak.ErrUserConflict) {
			// Created elsewhere since the preview: the identity service refused a duplicate.
			row.Status, row.Message = "exists", "An account with this username or email already exists; it will not be changed"
			result.Skipped++
			continue
		}
		if createErr != nil {
			row.Status, row.Message = "failed", "Creation could not be confirmed. Preview again before retrying; the account may already exist"
			result.Failed++
			continue
		}
		row.Status, row.Message, row.UserID = "created", createdImportMessage(invite), user.ID
		result.Created++
	}
	return result, nil
}

func (h *Handler) PreviewUserImport(c *gin.Context) { h.handleUserImport(c, true) }
func (h *Handler) QueueUserImport(c *gin.Context)   { h.handleUserImport(c, false) }

// ImportUsers preserves the synchronous batch API for older portal clients.
func (h *Handler) ImportUsers(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, int64(maxImportBytes*6+1024))
	var req ImportUsersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, 400, "VALIDATION_FAILED", "Invalid import request")
		return
	}
	actor, _ := uuid.Parse(c.GetString("user_id"))
	result, err := h.service.ImportUsers(c.Request.Context(), req, actor)
	if err != nil {
		h.importError(c, err)
		return
	}
	h.invalidateUsersCache(c.Request.Context())
	h.audit(c, "user.import_batch_completed", map[string]interface{}{"created": result.Created, "skipped": result.Skipped, "failed": result.Failed, "next_offset": result.NextOffset, "done": result.Done})
	for _, row := range result.Rows {
		if row.Status == "created" {
			h.audit(c, "user.create_success", map[string]interface{}{"user_id": row.UserID, "source": "csv_import"})
		}
	}
	response.OK(c, http.StatusOK, result)
}

func (h *Handler) handleUserImport(c *gin.Context, preview bool) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, int64(maxImportBytes*6+1024))
	var req ImportUsersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, 400, "VALIDATION_FAILED", "Invalid import request; upload a CSV of at most 2 MiB")
		return
	}
	if preview {
		result, err := h.service.PreviewUserImport(c.Request.Context(), req)
		if err != nil {
			h.importError(c, err)
			return
		}
		response.OK(c, http.StatusOK, result)
		return
	}
	actor, _ := uuid.Parse(c.GetString("user_id"))
	job, err := h.service.QueueUserImport(c.Request.Context(), req, actor)
	if err != nil {
		h.importError(c, err)
		return
	}
	h.audit(c, "user.import_queued", map[string]interface{}{"job_id": job.ID, "total": job.Total})
	response.OK(c, http.StatusAccepted, job)
}
