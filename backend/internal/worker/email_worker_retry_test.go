package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	logger "github.com/moh-sso-dashboard/internal/log"
	"github.com/moh-sso-dashboard/internal/model"
	emailrepo "github.com/moh-sso-dashboard/internal/repository/email"
)

type retryRecordingEmailRepository struct {
	emailrepo.EmailRepository
	items      []emailrepo.OutboxMessage
	retried    []time.Duration
	retryCount []int32
	failed     []int32
	resets     int
	prunedTo   []time.Time
	blobPrunes []time.Time
	// fullBatches is how many prune calls return a full batch first.
	fullBatches int
}

func (r *retryRecordingEmailRepository) DeleteFinishedBatch(_ context.Context, before time.Time, limit int32) (int64, error) {
	r.prunedTo = append(r.prunedTo, before)
	if r.fullBatches > 0 {
		r.fullBatches--
		return int64(limit), nil
	}
	return 0, nil
}

func (r *retryRecordingEmailRepository) DeleteUnreferencedAttachmentBlobs(_ context.Context, before time.Time, _ int32) (int64, error) {
	r.blobPrunes = append(r.blobPrunes, before)
	return 0, nil
}

func (r *retryRecordingEmailRepository) ResetStuckJobs(context.Context) (int64, error) {
	r.resets++
	return 0, nil
}

func (r *retryRecordingEmailRepository) ClaimNextBatch(context.Context, int32) ([]emailrepo.OutboxMessage, error) {
	items := r.items
	r.items = nil
	return items, nil
}

func (r *retryRecordingEmailRepository) MarkRetry(_ context.Context, _ string, attempts int32, _ string, retryAfter time.Duration) error {
	r.retryCount = append(r.retryCount, attempts)
	r.retried = append(r.retried, retryAfter)
	return nil
}

func (r *retryRecordingEmailRepository) MarkFailed(_ context.Context, _ string, attempts int32, _ string) error {
	r.failed = append(r.failed, attempts)
	return nil
}

type failingEmailSender struct{}

func (failingEmailSender) Send(context.Context, model.Message) error {
	return errors.New("smtp unavailable")
}

// A failed send is retried after a backoff, and only the email's own
// max_attempts ends it: there is no separate, lower worker cap.
func TestEmailWorkerBacksOffAndHonoursMaxAttempts(t *testing.T) {
	worker, err := NewEmailWorker(&retryRecordingEmailRepository{}, failingEmailSender{}, time.Second, 20, logger.NewLogger())
	if err != nil {
		t.Fatal(err)
	}

	for attempts, want := range map[int32]time.Duration{0: 30 * time.Second, 1: 2 * time.Minute, 3: 5 * time.Minute} {
		repo := &retryRecordingEmailRepository{items: []emailrepo.OutboxMessage{{ID: "m", Attempts: attempts, MaxAttempts: 5}}}
		worker.repo = repo
		worker.process(context.Background())
		if len(repo.failed) != 0 || len(repo.retried) != 1 {
			t.Fatalf("after %d earlier attempts: retried=%v failed=%v, want one retry", attempts, repo.retried, repo.failed)
		}
		if repo.retried[0] != want || repo.retryCount[0] != attempts+1 {
			t.Fatalf("after %d earlier attempts: retry attempt %d after %s, want attempt %d after %s", attempts, repo.retryCount[0], repo.retried[0], attempts+1, want)
		}
	}

	repo := &retryRecordingEmailRepository{items: []emailrepo.OutboxMessage{{ID: "m", Attempts: 4, MaxAttempts: 5}}}
	worker.repo = repo
	worker.process(context.Background())
	if len(repo.retried) != 0 || len(repo.failed) != 1 || repo.failed[0] != 5 {
		t.Fatalf("final attempt: retried=%v failed=%v, want failed on attempt 5", repo.retried, repo.failed)
	}
}

// Emails a stopped worker left PROCESSING are released before claiming, at
// most once a minute.
func TestEmailWorkerReleasesStuckEmailsOncePerInterval(t *testing.T) {
	repo := &retryRecordingEmailRepository{}
	worker, err := NewEmailWorker(repo, failingEmailSender{}, time.Second, 20, logger.NewLogger())
	if err != nil {
		t.Fatal(err)
	}
	worker.process(context.Background())
	worker.process(context.Background())
	if repo.resets != 1 {
		t.Fatalf("released %d times in one interval, want 1", repo.resets)
	}
	worker.lastStuckReset = time.Now().Add(-stuckResetInterval)
	worker.process(context.Background())
	if repo.resets != 2 {
		t.Fatalf("released %d times after the interval, want 2", repo.resets)
	}
}

// Finished emails are deleted only when a retention is set, at most once an
// hour, and only those finished before the retention window. Unused
// attachment files are cleaned up either way, once they are a day old.
func TestEmailWorkerPrunesFinishedEmailsOnlyWithRetention(t *testing.T) {
	repo := &retryRecordingEmailRepository{}
	worker, err := NewEmailWorker(repo, failingEmailSender{}, time.Second, 20, logger.NewLogger())
	if err != nil {
		t.Fatal(err)
	}
	worker.process(context.Background())
	if len(repo.prunedTo) != 0 {
		t.Fatal("pruned with no retention set")
	}
	if len(repo.blobPrunes) != 1 {
		t.Fatalf("cleaned up attachment files %d times, want 1", len(repo.blobPrunes))
	}
	if age := time.Since(repo.blobPrunes[0]); age < 24*time.Hour-time.Minute || age > 24*time.Hour+time.Minute {
		t.Fatalf("cleaned up files stored before %s ago, want a day", age)
	}

	worker.SetRetention(30 * 24 * time.Hour)
	worker.lastPrune = time.Time{}
	worker.process(context.Background())
	worker.process(context.Background())
	if len(repo.prunedTo) != 1 {
		t.Fatalf("pruned %d times in one interval, want 1", len(repo.prunedTo))
	}
	if age := time.Since(repo.prunedTo[0]); age < 30*24*time.Hour-time.Minute || age > 30*24*time.Hour+time.Minute {
		t.Fatalf("pruned emails sent before %s ago, want 30 days", age)
	}
}

// A backlog is deleted in batches until a batch comes back short.
func TestEmailWorkerPrunesInBatches(t *testing.T) {
	repo := &retryRecordingEmailRepository{fullBatches: 2}
	worker, err := NewEmailWorker(repo, failingEmailSender{}, time.Second, 20, logger.NewLogger())
	if err != nil {
		t.Fatal(err)
	}
	worker.SetRetention(24 * time.Hour)
	worker.process(context.Background())
	if len(repo.prunedTo) != 3 {
		t.Fatalf("ran %d delete batches, want 3 (two full, one short)", len(repo.prunedTo))
	}
}
