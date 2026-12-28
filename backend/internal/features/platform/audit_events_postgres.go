package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/moh-sso-dashboard/internal/observability"
)

// RecordAuditEvents stores new events in audit_logs under the calling
// application and replays ones it already has. It runs in one transaction:
// a conflict or the quota refuses the whole batch.
func (r *PostgresRepository) RecordAuditEvents(ctx context.Context, p Principal, events []AuditEventInput) (AuditEventsResult, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return AuditEventsResult{}, err
	}
	defer tx.Rollback()
	// One lock per application keeps the quota and replay checks right across backend replicas.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "platform-audit-events:"+p.ApplicationID); err != nil {
		return AuditEventsResult{}, err
	}
	var scopes []string
	err = tx.QueryRowContext(ctx, `SELECT i.scopes FROM ihp_application_identities i JOIN ihp_systems s ON s.client_id=i.application_client_id
 WHERE i.oauth_client_id=$1 AND i.subject=$2 AND i.application_client_id=$3 AND i.enabled AND s.enabled AND s.lifecycle_status='active'
 FOR SHARE OF i,s`, p.ClientID, p.Subject, p.ApplicationID).Scan(pq.Array(&scopes))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (!contains(scopes, AuditWrite) || !p.HasScope(AuditWrite))) {
		return AuditEventsResult{}, ErrForbidden
	}
	if err != nil {
		return AuditEventsResult{}, err
	}

	ids := make([]string, len(events))
	for i, event := range events {
		ids[i] = event.ID
	}
	known := map[string]string{}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, request_hash FROM ihp_application_audit_events WHERE application_client_id=$1 AND event_id = ANY($2)`, p.ApplicationID, pq.Array(ids))
	if err != nil {
		return AuditEventsResult{}, err
	}
	for rows.Next() {
		var id, hash string
		if err := rows.Scan(&id, &hash); err != nil {
			rows.Close()
			return AuditEventsResult{}, err
		}
		known[id] = hash
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return AuditEventsResult{}, err
	}

	result := AuditEventsResult{Events: make([]AuditEventStatus, len(events))}
	for i, event := range events {
		status := AuditEventRecorded
		if hash, ok := known[event.ID]; ok {
			if hash != auditEventHash(event) {
				return AuditEventsResult{}, ErrIdempotencyConflict
			}
			status = AuditEventReplayed
			result.Replayed++
		} else {
			result.Recorded++
		}
		result.Events[i] = AuditEventStatus{ID: event.ID, Status: status}
	}
	if result.Recorded == 0 {
		return result, tx.Commit()
	}
	var recent int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ihp_application_audit_events WHERE application_client_id=$1 AND created_at > now()-interval '1 minute'`, p.ApplicationID).Scan(&recent); err != nil {
		return AuditEventsResult{}, err
	}
	if recent+result.Recorded > AuditEventsPerMinute {
		return AuditEventsResult{}, ErrAuditQuota
	}

	received := time.Now().UTC().Format(time.RFC3339Nano)
	for _, event := range events {
		if _, ok := known[event.ID]; ok {
			continue
		}
		metadata, err := json.Marshal(auditLogMetadata(ctx, p, event, received))
		if err != nil {
			return AuditEventsResult{}, err
		}
		userID := ""
		if event.Actor != nil {
			userID = event.Actor.UserID
		}
		auditID := uuid.NewString()
		// user_id links the event to the person's portal account when they
		// have one; otherwise their ID and name stay in the metadata.
		if _, err := tx.ExecContext(ctx, `INSERT INTO audit_logs (id, user_id, action, metadata, created_at, source_client_id)
 VALUES ($1, (SELECT id FROM users WHERE id = NULLIF($2, '')::uuid), $3, $4::jsonb, $5::timestamptz, $6)`,
			auditID, userID, p.ApplicationID+"."+event.Action, string(metadata), event.OccurredAt, p.ApplicationID); err != nil {
			return AuditEventsResult{}, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO ihp_application_audit_events (application_client_id, event_id, request_hash, audit_log_id, created_by)
 VALUES ($1, $2, $3, $4, $5)`, p.ApplicationID, event.ID, auditEventHash(event), auditID, p.Subject); err != nil {
			return AuditEventsResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return AuditEventsResult{}, err
	}
	return result, nil
}

// auditLogMetadata is what the Audit app shows for an application event.
// client_id, username, ip and success are the keys its filters already read.
func auditLogMetadata(ctx context.Context, p Principal, event AuditEventInput, received string) map[string]any {
	metadata := map[string]any{
		"source":          "application",
		"client_id":       p.ApplicationID,
		"oauth_client_id": p.ClientID,
		"event_id":        event.ID,
		"occurred_at":     event.OccurredAt,
		"received_at":     received,
		"outcome":         event.Outcome,
		"success":         event.Outcome == "success",
		"request_id":      observability.RequestIDFromContext(ctx),
		"correlation_id":  observability.CorrelationIDFromContext(ctx),
	}
	if a := event.Actor; a != nil {
		if a.UserID != "" {
			metadata["actor_user_id"] = a.UserID
		}
		if a.Username != "" {
			metadata["username"] = a.Username
		}
		if a.IP != "" {
			metadata["ip"] = a.IP
		}
	}
	if r := event.Resource; r != nil {
		metadata["resource_type"] = r.Type
		if r.ID != "" {
			metadata["resource_id"] = r.ID
		}
	}
	if len(event.Metadata) > 0 {
		metadata["details"] = event.Metadata
	}
	return metadata
}
