package service

import (
	"context"
	"errors"
	"time"

	db "github.com/moh-sso-dashboard/internal/db/sqlc"
)

// auditPruneBatch bounds each delete so a large backlog never holds long
// locks on audit_logs, which every API call writes to.
const auditPruneBatch = 5000

// PruneAuditLogs deletes audit rows created before cutoff, in batches. It
// returns how many it deleted.
func (a *AuditService) PruneAuditLogs(ctx context.Context, cutoff time.Time) (int64, error) {
	if a == nil || a.store == nil {
		return 0, errors.New("audit service or store is nil")
	}
	var total int64
	for {
		deleted, err := a.store.DeleteAuditLogsCreatedBefore(ctx, db.DeleteAuditLogsCreatedBeforeParams{
			CreatedBefore: cutoff,
			BatchSize:     auditPruneBatch,
		})
		total += deleted
		if err != nil {
			return total, err
		}
		if deleted < auditPruneBatch {
			return total, nil
		}
		if err := ctx.Err(); err != nil {
			return total, err
		}
	}
}

// RunAuditRetention deletes audit rows older than keep, at start and then
// every interval, until ctx ends. onResult hears about runs that deleted
// rows or failed.
func (a *AuditService) RunAuditRetention(
	ctx context.Context,
	keep time.Duration,
	interval time.Duration,
	onResult func(deleted int64, err error),
) {
	if keep <= 0 || interval <= 0 {
		return
	}
	run := func() {
		deleted, err := a.PruneAuditLogs(ctx, time.Now().Add(-keep))
		if onResult != nil && (deleted > 0 || err != nil) {
			onResult(deleted, err)
		}
	}
	run()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}
