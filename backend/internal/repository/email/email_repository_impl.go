package email

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/config"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	emailutil "github.com/moh-sso-dashboard/internal/email"
	logger "github.com/moh-sso-dashboard/internal/log"
	"github.com/moh-sso-dashboard/internal/model"
	"github.com/moh-sso-dashboard/internal/utils"
)

type emailRepository struct {
	db     db.Store
	config *config.Config
	logger *logger.Logger
}

func NewEmailRepository(
	cfg *config.Config,
	store db.Store,
	log logger.Logger) EmailRepository {
	return &emailRepository{
		db:     store,
		config: cfg,
		logger: &log,
	}
}

// Enqueue stores an email in the outbox. Attachment bytes are stored once in
// email_attachment_blobs and the row keeps only their blob_id, so a report
// emailed to many people does not copy the file into every row.
func (r *emailRepository) Enqueue(ctx context.Context, msg model.Message) (*OutboxMessage, error) {
	if err := utils.ValidateMessage(msg); err != nil {
		return nil, err
	}

	attachments, err := emailutil.StoreAttachmentBlobs(ctx, r.db, msg.Attachments)
	if err != nil {
		return nil, fmt.Errorf("store email attachments: %w", err)
	}
	msg.Attachments = attachments

	params, err := toCreateEmailOutboxParams(msg)
	if err != nil {
		return nil, fmt.Errorf("build create email outbox params: %w", err)
	}

	row, err := r.db.CreateEmailOutbox(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("create email outbox: %w", err)
	}

	out, err := mapEmailOutboxRow(row)
	if err != nil {
		return nil, fmt.Errorf("map created email outbox: %w", err)
	}

	return &out, nil
}

func (r *emailRepository) GetByID(ctx context.Context, id string) (*OutboxMessage, error) {
	row, err := r.db.GetEmailOutboxByID(ctx, parseUUID(id))
	if err != nil {
		return nil, fmt.Errorf("get email outbox by id: %w", err)
	}

	out, err := mapEmailOutboxRow(row)
	if err != nil {
		return nil, fmt.Errorf("map email outbox by id: %w", err)
	}

	return &out, nil
}

func (r *emailRepository) List(ctx context.Context, limit, offset int32) ([]OutboxMessage, error) {
	rows, err := r.db.ListEmailOutbox(ctx, db.ListEmailOutboxParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, fmt.Errorf("list email outbox: %w", err)
	}

	return mapEmailOutboxRows(rows)
}

func (r *emailRepository) ListByStatus(ctx context.Context, status string, limit, offset int32) ([]OutboxMessage, error) {
	rows, err := r.db.ListEmailOutboxByStatus(ctx, db.ListEmailOutboxByStatusParams{
		Status: status,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, fmt.Errorf("list email outbox by status: %w", err)
	}

	return mapEmailOutboxRows(rows)
}

func (r *emailRepository) ClaimNextBatch(ctx context.Context, limit int32) ([]OutboxMessage, error) {
	rows, err := r.db.ClaimEmailOutboxBatch(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("claim email outbox batch: %w", err)
	}

	return mapEmailOutboxRows(rows)
}

func (r *emailRepository) MarkSent(ctx context.Context, id string) error {
	err := r.db.MarkEmailOutboxSent(ctx, parseUUID(id))
	if err != nil {
		return fmt.Errorf("mark email outbox sent: %w", err)
	}
	return nil
}

func (r *emailRepository) MarkRetry(ctx context.Context, id string, attempts int32, lastErr string, retryAfter time.Duration) error {
	err := r.db.MarkEmailOutboxRetry(ctx, db.MarkEmailOutboxRetryParams{
		ID:                parseUUID(id),
		Attempts:          attempts,
		LastError:         sql.NullString{String: lastErr, Valid: lastErr != ""},
		RetryAfterSeconds: retryAfter.Seconds(),
	})
	if err != nil {
		return fmt.Errorf("mark email outbox retry: %w", err)
	}
	return nil
}

func (r *emailRepository) MarkFailed(ctx context.Context, id string, attempts int32, lastErr string) error {
	err := r.db.MarkEmailOutboxFailed(ctx, db.MarkEmailOutboxFailedParams{
		ID:        parseUUID(id),
		Attempts:  attempts,
		LastError: sql.NullString{String: lastErr, Valid: lastErr != ""},
	})
	if err != nil {
		return fmt.Errorf("mark email outbox failed: %w", err)
	}
	return nil
}

func (r *emailRepository) ResetStuckJobs(ctx context.Context) (int64, error) {
	n, err := r.db.ResetStuckEmailOutboxJobs(ctx)
	if err != nil {
		return 0, fmt.Errorf("reset stuck email outbox jobs: %w", err)
	}
	return n, nil
}

func (r *emailRepository) ReleaseClaims(ctx context.Context, ids []string) error {
	parsed := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		parsed = append(parsed, parseUUID(id))
	}
	if err := r.db.ReleaseEmailOutboxClaims(ctx, parsed); err != nil {
		return fmt.Errorf("release email outbox claims: %w", err)
	}
	return nil
}

func (r *emailRepository) RequeueFailed(ctx context.Context, id string) (bool, error) {
	n, err := r.db.RequeueFailedEmailOutbox(ctx, parseUUID(id))
	if err != nil {
		return false, fmt.Errorf("requeue failed email outbox: %w", err)
	}
	return n > 0, nil
}

func (r *emailRepository) DeleteByID(ctx context.Context, id string) error {
	err := r.db.DeleteEmailOutboxByID(ctx, parseUUID(id))
	if err != nil {
		return fmt.Errorf("delete email outbox by id: %w", err)
	}
	return nil
}

func (r *emailRepository) DeleteFinishedBatch(ctx context.Context, finishedBefore time.Time, limit int32) (int64, error) {
	n, err := r.db.DeleteFinishedEmailOutboxBatch(ctx, db.DeleteFinishedEmailOutboxBatchParams{
		FinishedBefore: sql.NullTime{Time: finishedBefore, Valid: true},
		BatchSize:      limit,
	})
	if err != nil {
		return 0, fmt.Errorf("delete finished email outbox: %w", err)
	}
	return n, nil
}

func (r *emailRepository) DeleteUnreferencedAttachmentBlobs(ctx context.Context, storedBefore time.Time, limit int32) (int64, error) {
	n, err := r.db.DeleteUnreferencedEmailAttachmentBlobs(ctx, db.DeleteUnreferencedEmailAttachmentBlobsParams{
		StoredBefore: storedBefore,
		BatchSize:    limit,
	})
	if err != nil {
		return 0, fmt.Errorf("delete unreferenced email attachment blobs: %w", err)
	}
	return n, nil
}

func parseUUID(v string) uuid.UUID {
	id, err := uuid.Parse(v)
	if err != nil {
		return uuid.Nil
	}
	return id
}
