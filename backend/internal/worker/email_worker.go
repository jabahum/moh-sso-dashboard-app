package worker

import (
	"context"
	"errors"
	"time"

	logger "github.com/moh-sso-dashboard/internal/log"
	"github.com/moh-sso-dashboard/internal/model"
	repository "github.com/moh-sso-dashboard/internal/repository/email"
	"github.com/moh-sso-dashboard/internal/service"
	"github.com/mohuganda/moh-sso-dashboard/backend/core"
)

type EmailSender interface {
	Send(ctx context.Context, msg model.Message) error
}

type EmailWorker struct {
	status    *core.WorkerStatus
	heartbeat func(context.Context)
	repo      repository.EmailRepository
	sender    EmailSender
	pollEvery time.Duration
	batchSize int32
	logger    *logger.Logger
	// lastStuckReset is when emails stuck in PROCESSING were last released.
	lastStuckReset time.Time
	// retention is how long finished (SENT, FAILED, CANCELLED) emails are
	// kept; 0 keeps them forever.
	retention time.Duration
	lastPrune time.Time
	// pausedUntil holds off claiming while the mail server refuses mail.
	pausedUntil time.Time
}

// smtpUnavailablePause is how long the worker waits after the mail server
// could not be reached or asked it to wait.
const smtpUnavailablePause = 30 * time.Second

// pruneInterval is how often finished emails past their retention, and
// stored attachment files nothing refers to, are deleted.
const pruneInterval = time.Hour

// pruneBatchSize is how many rows one delete removes, so no delete holds its
// locks for long; pruneMaxBatches bounds one clean-up run.
const (
	pruneBatchSize  = 500
	pruneMaxBatches = 100
)

// blobGracePeriod is how long a stored attachment file is kept after it was
// last stored, whether or not anything refers to it yet: the file is stored
// just before the email or delivery that refers to it is saved.
const blobGracePeriod = 24 * time.Hour

// stuckResetInterval is how often the worker releases emails another worker
// left PROCESSING when it stopped mid-batch.
const stuckResetInterval = time.Minute

func NewEmailWorker(
	repo repository.EmailRepository,
	sender EmailSender,
	pollEvery time.Duration,
	batchSize int32,
	logger *logger.Logger,
) (*EmailWorker, error) {
	if repo == nil {
		return nil, errors.New("email repository is required")
	}

	if sender == nil {
		return nil, errors.New("email sender is required")
	}

	if logger == nil {
		return nil, errors.New("logger is required")
	}

	if pollEvery <= 0 {
		pollEvery = 5 * time.Second
	}

	if batchSize <= 0 {
		batchSize = 20
	}

	return &EmailWorker{
		repo:      repo,
		sender:    sender,
		pollEvery: pollEvery,
		batchSize: batchSize,
		logger:    logger,
	}, nil
}

func (w *EmailWorker) Start(ctx context.Context) error {
	if w == nil {
		return errors.New("email worker is nil")
	}

	defer w.status.Stop()

	w.logger.Info("email worker started")

	ticker := time.NewTicker(w.pollEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			w.logger.Info("email worker shutting down")
			return nil

		case <-ticker.C:
			w.process(ctx)
		}
	}
}

func (w *EmailWorker) process(ctx context.Context) {
	defer recoverWorkerPanic(w.logger, "email worker")

	select {
	case <-ctx.Done():
		return
	default:
	}

	w.releaseStuck(ctx)
	w.prune(ctx)
	if time.Now().Before(w.pausedUntil) {
		if w.heartbeat != nil {
			w.heartbeat(ctx)
		}
		return
	}

	items, err := w.repo.ClaimNextBatch(ctx, w.batchSize)
	if ctx.Err() == nil {
		w.status.RecordPoll(time.Now(), err)
	}
	if err != nil {
		w.logger.Error(
			"email worker failed to claim batch",
			"error", err,
		)
		return
	}

	if w.heartbeat != nil {
		w.heartbeat(ctx)
	}
	if len(items) == 0 {
		return
	}

	w.logger.Info(
		"email worker claimed batch",
		"count", len(items),
	)

	for i, item := range items {
		if ctx.Err() != nil {
			// Stopping: hand back what was not tried, without using attempts.
			w.release(items[i:])
			return
		}
		if w.heartbeat != nil {
			w.heartbeat(ctx)
		}
		if !w.sendOne(ctx, item) {
			w.release(items[i+1:])
			return
		}
	}
}

// sendOne sends one claimed email and records the outcome. It reports false
// when the rest of the batch should wait because the mail server cannot take
// more mail for now.
func (w *EmailWorker) sendOne(ctx context.Context, item repository.OutboxMessage) bool {
	// A send that has started finishes, and its outcome is recorded, even when
	// the worker is asked to stop: an email the server accepted must be marked
	// SENT, or it would be sent again later. Shutdown waits for workers, and
	// the sender's own timeouts bound the wait.
	markCtx := context.WithoutCancel(platformMessageContext(ctx, item.Message.Metadata))
	logPlatformAttempt(markCtx, "email_delivery_attempt", item.ID)

	err := w.sender.Send(markCtx, item.Message)
	if err == nil {
		if err := w.repo.MarkSent(markCtx, item.ID); err != nil {
			w.logger.Error("email worker failed to mark email as sent", "email_id", item.ID, "error", err)
			return true
		}
		w.logger.Info("email sent successfully", "email_id", item.ID)
		return true
	}
	failure := service.ClassifyEmailFailure(err)
	if item.Message.Metadata["application_id"] != "" {
		err = errors.New("platform email transport failed")
	}
	attempts := item.Attempts + 1

	// Each email carries its own limit (max_attempts, default 5); a recipient
	// the server refused for good fails at once.
	if attempts >= item.MaxAttempts || failure == service.EmailFailureRejected {
		if markErr := w.repo.MarkFailed(markCtx, item.ID, attempts, err.Error()); markErr != nil {
			w.logger.Error("email worker failed to mark email as failed", "email_id", item.ID, "attempts", attempts, "error", markErr)
			return true
		}
		w.logger.Error("email permanently failed", "email_id", item.ID, "attempts", attempts, "error", err)
		return true
	}

	delay := retryDelay(attempts)
	if markErr := w.repo.MarkRetry(markCtx, item.ID, attempts, err.Error(), delay); markErr != nil {
		w.logger.Error("email worker failed to mark email for retry", "email_id", item.ID, "attempts", attempts, "error", markErr)
	} else {
		w.logger.Error("email send failed and scheduled for retry", "email_id", item.ID, "attempts", attempts, "retry_after", delay.String(), "error", err)
	}

	if failure == service.EmailFailureUnavailable {
		// The server is refusing mail for now. Trying the rest of the batch
		// would only use up their attempts, so they wait, and so does the
		// worker, trying one email per pause until the server recovers.
		w.pausedUntil = time.Now().Add(smtpUnavailablePause)
		w.logger.Warn("email worker pausing: the mail server cannot take mail for now", "pause", smtpUnavailablePause.String())
		return false
	}
	return true
}

// release hands claimed emails back to the queue without using an attempt.
func (w *EmailWorker) release(items []repository.OutboxMessage) {
	if len(items) == 0 {
		return
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	if err := w.repo.ReleaseClaims(context.Background(), ids); err != nil {
		w.logger.Error("email worker failed to hand back claimed emails", "count", len(ids), "error", err)
	}
}

// releaseStuck returns emails stuck in PROCESSING (their worker stopped
// mid-send) to the queue, at most once per stuckResetInterval.
func (w *EmailWorker) releaseStuck(ctx context.Context) {
	now := time.Now()
	if !w.lastStuckReset.IsZero() && now.Sub(w.lastStuckReset) < stuckResetInterval {
		return
	}
	w.lastStuckReset = now

	released, err := w.repo.ResetStuckJobs(ctx)
	if err != nil {
		w.logger.Error("email worker failed to release stuck emails", "error", err)
		return
	}
	if released > 0 {
		w.logger.Warn("email worker released emails stuck in processing", "count", released)
	}
}

// SetRetention makes the worker delete SENT emails this long after they were
// sent, and FAILED and CANCELLED emails this long after they last changed.
// Zero or less keeps them forever.
func (w *EmailWorker) SetRetention(retention time.Duration) { w.retention = retention }

// prune deletes finished emails older than the retention, then stored
// attachment files nothing refers to any more, at most once per
// pruneInterval.
func (w *EmailWorker) prune(ctx context.Context) {
	now := time.Now()
	if !w.lastPrune.IsZero() && now.Sub(w.lastPrune) < pruneInterval {
		return
	}
	w.lastPrune = now

	if w.retention > 0 {
		cutoff := now.Add(-w.retention)
		deleted, err := pruneInBatches(ctx, func(ctx context.Context) (int64, error) {
			return w.repo.DeleteFinishedBatch(ctx, cutoff, pruneBatchSize)
		})
		if err != nil {
			w.logger.Error("email worker failed to delete old finished emails", "error", err)
		}
		if deleted > 0 {
			w.logger.Info("email worker deleted old finished emails", "count", deleted)
		}
	}

	storedBefore := now.Add(-blobGracePeriod)
	deleted, err := pruneInBatches(ctx, func(ctx context.Context) (int64, error) {
		return w.repo.DeleteUnreferencedAttachmentBlobs(ctx, storedBefore, pruneBatchSize)
	})
	if err != nil {
		w.logger.Error("email worker failed to delete unused attachment files", "error", err)
	}
	if deleted > 0 {
		w.logger.Info("email worker deleted unused attachment files", "count", deleted)
	}
}

// pruneInBatches runs deleteBatch until it deletes less than a full batch,
// the context ends or pruneMaxBatches have run, and returns the total.
func pruneInBatches(ctx context.Context, deleteBatch func(context.Context) (int64, error)) (int64, error) {
	var total int64
	for range pruneMaxBatches {
		if ctx.Err() != nil {
			return total, nil
		}
		deleted, err := deleteBatch(ctx)
		total += deleted
		if err != nil {
			return total, err
		}
		if deleted < pruneBatchSize {
			return total, nil
		}
	}
	return total, nil
}

func (w *EmailWorker) SetHeartbeat(callback func(context.Context)) { w.heartbeat = callback }

func (w *EmailWorker) SetStatus(status *core.WorkerStatus) { w.status = status }
