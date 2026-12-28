package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Event delivery limits.
const (
	MaxEventAttempts = 10
	eventLease       = 2 * time.Minute
)

// PutSubscription creates or changes the application's subscription. A new
// subscription, or rotateSecret, stores and returns a new secret.
func (r *PostgresRepository) PutSubscription(ctx context.Context, p Principal, input SubscriptionInput, secret string) (Subscription, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Subscription{}, err
	}
	defer tx.Rollback()
	var scopes []string
	var launch sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT i.scopes, s.launch_url FROM ihp_application_identities i JOIN ihp_systems s ON s.client_id=i.application_client_id
 WHERE i.oauth_client_id=$1 AND i.subject=$2 AND i.application_client_id=$3 AND i.enabled AND s.enabled AND s.lifecycle_status='active'
 FOR SHARE OF i,s`, p.ClientID, p.Subject, p.ApplicationID).Scan(pq.Array(&scopes), &launch)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (!contains(scopes, EventsSubscribe) || !p.HasScope(EventsSubscribe))) {
		return Subscription{}, ErrForbidden
	}
	if err != nil {
		return Subscription{}, err
	}
	// Callbacks are always HTTPS, on the registered launch address when
	// there is one.
	if !strings.HasPrefix(strings.ToLower(input.URL), "https://") || !taskURLAllowed(input.URL, launch.String) {
		return Subscription{}, ErrCallbackURL
	}
	var out Subscription
	var created, updated time.Time
	var inserted bool
	err = tx.QueryRowContext(ctx, `INSERT INTO ihp_application_event_subscriptions (application_client_id, url, events, secret, created_by)
 VALUES ($1, $2, $3, $4, $5)
 ON CONFLICT (application_client_id) DO UPDATE SET url = EXCLUDED.url, events = EXCLUDED.events,
   secret = CASE WHEN $6 THEN EXCLUDED.secret ELSE ihp_application_event_subscriptions.secret END, updated_at = now()
 RETURNING url, events, created_at, updated_at, (xmax = 0)`,
		p.ApplicationID, input.URL, pq.Array(input.Events), secret, p.Subject, input.RotateSecret).
		Scan(&out.URL, pq.Array(&out.Events), &created, &updated, &inserted)
	if err != nil {
		return Subscription{}, err
	}
	out.Created = inserted
	if inserted || input.RotateSecret {
		out.Secret = secret
	}
	out.CreatedAt, out.UpdatedAt = created.UTC().Format(time.RFC3339Nano), updated.UTC().Format(time.RFC3339Nano)
	action := "application.events.subscription.updated"
	if inserted {
		action = "application.events.subscription.created"
	}
	details, _ := json.Marshal(map[string]any{"url": input.URL, "events": input.Events, "secretRotated": inserted || input.RotateSecret})
	if _, err := tx.ExecContext(ctx, `INSERT INTO ihp_rbac_audit_events (actor_user_id,action,resource_type,resource_id,system_client_id,details)
 VALUES ($1,$2,'application_event_subscription',$3,$3,$4::jsonb)`, p.Subject, action, p.ApplicationID, string(details)); err != nil {
		return Subscription{}, err
	}
	return out, tx.Commit()
}

// GetSubscription returns the application's subscription without its secret.
func (r *PostgresRepository) GetSubscription(ctx context.Context, application string) (Subscription, error) {
	var out Subscription
	var created, updated time.Time
	err := r.DB.QueryRowContext(ctx, `SELECT url, events, created_at, updated_at FROM ihp_application_event_subscriptions WHERE application_client_id=$1`, application).
		Scan(&out.URL, pq.Array(&out.Events), &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Subscription{}, ErrNoSubscription
	}
	if err != nil {
		return Subscription{}, err
	}
	out.CreatedAt, out.UpdatedAt = created.UTC().Format(time.RFC3339Nano), updated.UTC().Format(time.RFC3339Nano)
	return out, nil
}

// DeleteSubscription removes the subscription and drops pending deliveries.
func (r *PostgresRepository) DeleteSubscription(ctx context.Context, p Principal) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := requireBoundScope(ctx, tx, p, EventsSubscribe); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM ihp_application_event_subscriptions WHERE application_client_id=$1`, p.ApplicationID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoSubscription
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ihp_application_event_deliveries WHERE application_client_id=$1 AND status='pending'`, p.ApplicationID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ihp_rbac_audit_events (actor_user_id,action,resource_type,resource_id,system_client_id,details)
 VALUES ($1,'application.events.subscription.deleted','application_event_subscription',$2,$2,'{}'::jsonb)`, p.Subject, p.ApplicationID); err != nil {
		return err
	}
	return tx.Commit()
}

// ListEventDeliveries returns the application's 50 latest deliveries.
func (r *PostgresRepository) ListEventDeliveries(ctx context.Context, application string) ([]EventDelivery, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id::text, event_type, status, attempts, last_error, created_at, delivered_at
 FROM ihp_application_event_deliveries WHERE application_client_id=$1 ORDER BY created_at DESC, id DESC LIMIT 50`, application)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []EventDelivery{}
	for rows.Next() {
		var item EventDelivery
		var created time.Time
		var delivered sql.NullTime
		if err := rows.Scan(&item.ID, &item.Event, &item.Status, &item.Attempts, &item.LastError, &created, &delivered); err != nil {
			return nil, err
		}
		item.CreatedAt = created.UTC().Format(time.RFC3339Nano)
		if delivered.Valid {
			item.DeliveredAt = delivered.Time.UTC().Format(time.RFC3339Nano)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// EventEnvelope is the JSON body of each delivery.
type EventEnvelope struct {
	ID         string         `json:"id"`
	Type       string         `json:"type"`
	OccurredAt string         `json:"occurredAt"`
	Data       map[string]any `json:"data"`
}

// EnqueueEvent queues an event for each listed application subscribed to it.
// Applications without a subscription for the event get nothing.
func (r *PostgresRepository) EnqueueEvent(ctx context.Context, eventType string, applicationIDs []string, data map[string]any) error {
	if len(applicationIDs) == 0 {
		return nil
	}
	rows, err := r.DB.QueryContext(ctx, `SELECT application_client_id FROM ihp_application_event_subscriptions
 WHERE application_client_id = ANY($1::text[]) AND $2 = ANY(events)`, pq.Array(applicationIDs), eventType)
	if err != nil {
		return err
	}
	var targets []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		targets = append(targets, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(targets) == 0 {
		return err
	}
	now := time.Now().UTC()
	ids, payloads := make([]string, len(targets)), make([]string, len(targets))
	for i := range targets {
		ids[i] = uuid.NewString()
		body, _ := json.Marshal(EventEnvelope{ID: ids[i], Type: eventType, OccurredAt: now.Format(time.RFC3339Nano), Data: data})
		payloads[i] = string(body)
	}
	_, err = r.DB.ExecContext(ctx, `INSERT INTO ihp_application_event_deliveries (id, application_client_id, event_type, payload)
 SELECT d.id, d.app, $4, d.payload FROM unnest($1::uuid[], $2::text[], $3::jsonb[]) AS d(id, app, payload)`,
		pq.Array(ids), pq.Array(targets), pq.Array(payloads), eventType)
	return err
}

// DueEventDelivery is a delivery leased to the worker.
type DueEventDelivery struct {
	ID            string
	ApplicationID string
	EventType     string
	Payload       []byte
	Attempts      int
	URL           string
	Secret        string
}

// LeaseEventDeliveries takes up to limit due deliveries for a short lease.
// Deliveries whose subscription is gone, or no longer wants the event, are
// marked failed.
func (r *PostgresRepository) LeaseEventDeliveries(ctx context.Context, limit int) ([]DueEventDelivery, error) {
	if _, err := r.DB.ExecContext(ctx, `UPDATE ihp_application_event_deliveries d SET status='failed', last_error='no subscription for this event'
 WHERE d.status='pending' AND NOT EXISTS (SELECT 1 FROM ihp_application_event_subscriptions s WHERE s.application_client_id=d.application_client_id AND d.event_type = ANY(s.events))`); err != nil {
		return nil, err
	}
	rows, err := r.DB.QueryContext(ctx, `WITH due AS (
   SELECT id FROM ihp_application_event_deliveries
   WHERE status='pending' AND next_attempt_at <= now() AND (locked_until IS NULL OR locked_until < now())
   ORDER BY next_attempt_at LIMIT $1 FOR UPDATE SKIP LOCKED)
 UPDATE ihp_application_event_deliveries d SET locked_until = now() + $2 * interval '1 second', attempts = d.attempts + 1
 FROM due, ihp_application_event_subscriptions s
 WHERE d.id = due.id AND s.application_client_id = d.application_client_id
 RETURNING d.id::text, d.application_client_id, d.event_type, d.payload, d.attempts, s.url, s.secret`, limit, int(eventLease.Seconds()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DueEventDelivery
	for rows.Next() {
		var item DueEventDelivery
		if err := rows.Scan(&item.ID, &item.ApplicationID, &item.EventType, &item.Payload, &item.Attempts, &item.URL, &item.Secret); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// eventRetryDelay is the wait before attempt n+1: 30s, 1m, 2m, … capped at 1h.
func eventRetryDelay(attempts int) time.Duration {
	delay := 30 * time.Second << max(attempts-1, 0)
	if attempts > 8 || delay > time.Hour {
		return time.Hour
	}
	return delay
}

// FinishEventDelivery records the outcome of an attempt: delivered, retried
// later, or failed after MaxEventAttempts.
func (r *PostgresRepository) FinishEventDelivery(ctx context.Context, item DueEventDelivery, deliveryErr error) error {
	if deliveryErr == nil {
		_, err := r.DB.ExecContext(ctx, `UPDATE ihp_application_event_deliveries SET status='delivered', delivered_at=now(), locked_until=NULL, last_error='' WHERE id=$1`, item.ID)
		return err
	}
	message := deliveryErr.Error()
	if len(message) > 300 {
		message = message[:300]
	}
	status := "pending"
	if item.Attempts >= MaxEventAttempts {
		status = "failed"
	}
	_, err := r.DB.ExecContext(ctx, `UPDATE ihp_application_event_deliveries SET status=$2, last_error=$3, locked_until=NULL, next_attempt_at=now() + $4 * interval '1 second' WHERE id=$1`,
		item.ID, status, message, int(eventRetryDelay(item.Attempts).Seconds()))
	return err
}

// PruneEventDeliveries removes finished deliveries older than keep.
func (r *PostgresRepository) PruneEventDeliveries(ctx context.Context, keep time.Duration) error {
	_, err := r.DB.ExecContext(ctx, `DELETE FROM ihp_application_event_deliveries WHERE status <> 'pending' AND created_at < now() - $1 * interval '1 second'`, int(keep.Seconds()))
	return err
}
