package worker

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	logger "github.com/moh-sso-dashboard/internal/log"
	processRepository "github.com/moh-sso-dashboard/internal/repository/processes"
)

type startupProcessRepo struct {
	processRepository.ProcessRepository
	calls      []string
	reason     string
	failErr    error
	onClaimNow func()
}

func (r *startupProcessRepo) FailInterrupted(_ context.Context, reason string) ([]db.FailInterruptedProcessesRow, error) {
	r.calls = append(r.calls, "fail-interrupted")
	r.reason = reason
	return []db.FailInterruptedProcessesRow{{ID: uuid.New(), DocumentID: uuid.New()}}, r.failErr
}

func (r *startupProcessRepo) ClaimNextPending(context.Context) (db.Process, error) {
	r.calls = append(r.calls, "claim")
	if r.onClaimNow != nil {
		r.onClaimNow()
	}
	return db.Process{}, sql.ErrNoRows
}

func runWorkerUntilFirstClaim(t *testing.T, repo *startupProcessRepo) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	repo.onClaimNow = cancel
	w := &DocumentWorker{processRepo: repo, pollDelay: time.Millisecond, logger: logger.NewLogger()}
	done := make(chan error, 1)
	go func() { done <- w.Start(ctx) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not stop")
	}
}

func TestDocumentWorkerFailsInterruptedJobsBeforeClaimingNewOnes(t *testing.T) {
	repo := &startupProcessRepo{}
	runWorkerUntilFirstClaim(t, repo)
	if len(repo.calls) < 2 || repo.calls[0] != "fail-interrupted" || repo.calls[1] != "claim" {
		t.Fatalf("calls = %v, want fail-interrupted first, then claim", repo.calls)
	}
	if repo.reason != interruptedReason {
		t.Fatalf("reason = %q", repo.reason)
	}
	for _, call := range repo.calls[1:] {
		if call == "fail-interrupted" {
			t.Fatalf("interrupted jobs were failed again after start: %v", repo.calls)
		}
	}
}

func TestDocumentWorkerStillRunsWhenTheStartupResetFails(t *testing.T) {
	repo := &startupProcessRepo{failErr: errors.New("database unavailable")}
	runWorkerUntilFirstClaim(t, repo)
	if len(repo.calls) < 2 || repo.calls[1] != "claim" {
		t.Fatalf("calls = %v, want the worker to go on claiming jobs", repo.calls)
	}
}
