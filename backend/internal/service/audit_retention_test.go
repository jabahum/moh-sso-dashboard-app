package service

import (
	"context"
	"errors"
	"testing"
	"time"

	db "github.com/moh-sso-dashboard/internal/db/sqlc"
)

type pruneAuditStore struct {
	db.Store
	remaining int64
	calls     []db.DeleteAuditLogsCreatedBeforeParams
	failAt    int
}

func (s *pruneAuditStore) DeleteAuditLogsCreatedBefore(_ context.Context, arg db.DeleteAuditLogsCreatedBeforeParams) (int64, error) {
	s.calls = append(s.calls, arg)
	if s.failAt > 0 && len(s.calls) == s.failAt {
		return 0, errors.New("database went away")
	}
	n := int64(arg.BatchSize)
	if s.remaining < n {
		n = s.remaining
	}
	s.remaining -= n
	return n, nil
}

func TestPruneAuditLogsDeletesInBatchesUntilNothingIsLeft(t *testing.T) {
	store := &pruneAuditStore{remaining: 2*auditPruneBatch + 7}
	audit := &AuditService{store: store}
	cutoff := time.Date(2025, 12, 29, 0, 0, 0, 0, time.UTC)

	deleted, err := audit.PruneAuditLogs(context.Background(), cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2*auditPruneBatch+7 {
		t.Fatalf("deleted %d, want %d", deleted, 2*auditPruneBatch+7)
	}
	if len(store.calls) != 3 {
		t.Fatalf("made %d delete calls, want 3", len(store.calls))
	}
	for _, call := range store.calls {
		if !call.CreatedBefore.Equal(cutoff) || call.BatchSize != auditPruneBatch {
			t.Fatalf("delete called with %+v", call)
		}
	}
}

func TestPruneAuditLogsReportsWhatItDeletedBeforeAFailure(t *testing.T) {
	store := &pruneAuditStore{remaining: 3 * auditPruneBatch, failAt: 2}
	deleted, err := (&AuditService{store: store}).PruneAuditLogs(context.Background(), time.Now())
	if err == nil {
		t.Fatal("expected the store's error")
	}
	if deleted != auditPruneBatch {
		t.Fatalf("deleted %d before the failure, want %d", deleted, auditPruneBatch)
	}
}

func TestAuditRetentionDoesNothingWhenTurnedOff(t *testing.T) {
	store := &pruneAuditStore{remaining: 10}
	audit := &AuditService{store: store}
	audit.RunAuditRetention(context.Background(), 0, time.Hour, nil)
	if len(store.calls) != 0 {
		t.Fatalf("retention 0 still deleted (%d calls)", len(store.calls))
	}
}

func TestAuditRetentionRunsAtStartAndStopsWithItsContext(t *testing.T) {
	store := &pruneAuditStore{remaining: 3}
	audit := &AuditService{store: store}
	ctx, cancel := context.WithCancel(context.Background())
	var got int64
	done := make(chan struct{})
	go func() {
		audit.RunAuditRetention(ctx, 24*time.Hour, time.Hour, func(deleted int64, err error) {
			got = deleted
			cancel()
		})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("retention did not stop when its context ended")
	}
	if got != 3 {
		t.Fatalf("first run deleted %d, want 3", got)
	}
	if age := time.Since(store.calls[0].CreatedBefore); age < 24*time.Hour-time.Minute || age > 24*time.Hour+time.Minute {
		t.Fatalf("cutoff is %s old, want about 24h", age)
	}
}
