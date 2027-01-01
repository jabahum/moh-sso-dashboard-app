package email

import (
	"context"
	"database/sql"
	"time"

	"github.com/moh-sso-dashboard/internal/model"
)

type EmailRepository interface {
	Enqueue(ctx context.Context, msg model.Message) (*OutboxMessage, error)
	GetByID(ctx context.Context, id string) (*OutboxMessage, error)
	List(ctx context.Context, limit, offset int32) ([]OutboxMessage, error)
	ListByStatus(ctx context.Context, status string, limit, offset int32) ([]OutboxMessage, error)
	ClaimNextBatch(ctx context.Context, limit int32) ([]OutboxMessage, error)
	MarkProcessing(ctx context.Context, id string) error
	MarkSent(ctx context.Context, id string) error
	MarkRetry(ctx context.Context, id string, attempts int32, lastErr string, retryAfter time.Duration) error
	MarkFailed(ctx context.Context, id string, attempts int32, lastErr string) error
	ResetStuckJobs(ctx context.Context) (int64, error)
	// ReleaseClaims hands claimed emails the worker did not try back to the
	// queue, without using an attempt.
	ReleaseClaims(ctx context.Context, ids []string) error
	// RequeueFailed puts a FAILED email back in the queue; it reports false when
	// the email is not FAILED.
	RequeueFailed(ctx context.Context, id string) (bool, error)
	DeleteByID(ctx context.Context, id string) error
	DeleteSentOlderThan(context.Context, sql.NullTime) (int64, error)
	CountByStatus(ctx context.Context, status string) (int64, error)
}
