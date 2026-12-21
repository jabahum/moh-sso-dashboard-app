package users

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/http/apierror"
)

var ErrImportJobNotFound = errors.New("user import job not found")
var ErrImportLeaseLost = errors.New("user import worker lease lost")

type UserImportJob struct {
	ID            string          `json:"id"`
	ActorID       string          `json:"-"`
	RequestID     string          `json:"-"`
	ReviewToken   string          `json:"-"`
	Filename      string          `json:"filename"`
	Status        string          `json:"status"`
	Total         int             `json:"total"`
	Processed     int             `json:"processed"`
	Created       int             `json:"created"`
	Skipped       int             `json:"skipped"`
	Failed        int             `json:"failed"`
	Enabled       bool            `json:"enabled"`
	EmailVerified bool            `json:"email_verified"`
	Error         string          `json:"error,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
	Rows          []ImportUserRow `json:"rows"`
}

type ImportJobStore interface {
	Enqueue(context.Context, *UserImportJob, []ImportUserRow) (*UserImportJob, error)
	Get(context.Context, string, string, int, int) (*UserImportJob, error)
	List(context.Context, string) ([]UserImportJob, error)
	Claim(context.Context, string) (*UserImportJob, error)
	Renew(context.Context, string, string) error
	SaveRow(context.Context, string, string, ImportUserRow) error
	Finish(context.Context, string, string, string, string) error
}

func (s *Service) SetImportJobStore(store ImportJobStore) { s.importJobs = store }
func (s *Service) QueueUserImport(ctx context.Context, req ImportUsersRequest, actor uuid.UUID) (*UserImportJob, error) {
	if s.importJobs == nil {
		return nil, apierror.New(503, "IMPORT_UNAVAILABLE", "Background user imports are not configured")
	}
	if actor == uuid.Nil {
		return nil, apierror.New(401, "UNAUTHORIZED", "Sign in again before importing users")
	}
	requestID, err := uuid.Parse(req.RequestID)
	if err != nil {
		return nil, importValidation("A valid import request_id is required")
	}
	preview, err := s.PreviewUserImport(ctx, req)
	if err != nil {
		return nil, err
	}
	if req.ReviewToken == "" || req.ReviewToken != preview.ReviewToken {
		return nil, apierror.New(409, "REVIEW_REQUIRED", "The file or options changed. Preview and review the import again")
	}
	// Store handles request-ID replays before checking active-job limits, even if
	// some accounts have already been created since the first submission.
	enabled, verified := importOptions(req)
	filename := req.Filename
	if filename == "" {
		filename = "users.csv"
	}
	if len(filename) > 255 {
		return nil, importValidation("Filename must be at most 255 bytes")
	}
	job := &UserImportJob{ID: uuid.NewString(), ActorID: actor.String(), RequestID: requestID.String(), ReviewToken: preview.ReviewToken, Filename: filename, Status: "queued", Total: len(preview.Rows), Skipped: preview.Skipped, Enabled: enabled, EmailVerified: verified}
	return s.importJobs.Enqueue(ctx, job, preview.Rows)
}
