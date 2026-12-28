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
// subscription, or rotateSecret, stores salt, from which the handler derives
// the new secret it returns.
func (r *PostgresRepository) PutSubscription(ctx context.Context, p Principal, input SubscriptionInput, salt string) (Subscription, error) {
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
	err = tx.QueryRowContext(ctx, `INSERT INTO ihp_application_event_subscriptions (application_client_id, url, events, secret_salt, created_by)
 VALUES ($1, $2, $3, $4, $5)
 ON CONFLICT (application_client_id) DO UPDATE SET url = EXCLUDED.url, events = EXCLUDED.events,
   secret_salt = CASE WHEN $6 THEN EXCLUDED.secret_salt ELSE ihp_application_event_subscriptions.secret_salt END, updated_at = now()
 RETURNING url, events, created_at, updated_at, (xmax = 0)`,
		p.ApplicationID, input.URL, pq.Array(input.Events), salt, p.Subject, input.RotateSecret).
		Scan(&out.URL, pq.Array(&out.Events), &created, &updated, &inserted)
	if err != nil {
		return Subscription{}, err
	}
	out.Created = inserted
	if inserted || input.RotateSecret {
		out.issuedSalt = salt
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
	return r.EnqueueEvents(ctx, eventType, applicationIDs, []map[string]any{data})
}

// MaxEventBatch bounds the deliveries one EnqueueEvents call writes at once.
const MaxEventBatch = 5000

// EnqueueEvents queues one event per item for each subscribed application
// that wants eventType, in batched writes.
func (r *PostgresRepository) EnqueueEvents(ctx context.Context, eventType string, applicationIDs []string, items []map[string]any) error {
	return enqueueEvents(ctx, r.DB, eventType, applicationIDs, items)
}

type execQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func enqueueEvents(ctx context.Context, db execQuerier, eventType string, applicationIDs []string, items []map[string]any) error {
	if len(applicationIDs) == 0 || len(items) == 0 {
		return nil
	}
	rows, err := db.QueryContext(ctx, `SELECT application_client_id FROM ihp_application_event_subscriptions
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
	occurred := time.Now().UTC().Format(time.RFC3339Nano)
	var ids, apps, payloads []string
	flush := func() error {
		if len(ids) == 0 {
			return nil
		}
		_, err := db.ExecContext(ctx, `INSERT INTO ihp_application_event_deliveries (id, application_client_id, event_type, payload)
 SELECT d.id, d.app, $4, d.payload FROM unnest($1::uuid[], $2::text[], $3::jsonb[]) AS d(id, app, payload)`,
			pq.Array(ids), pq.Array(apps), pq.Array(payloads), eventType)
		ids, apps, payloads = ids[:0], apps[:0], payloads[:0]
		return err
	}
	for _, target := range targets {
		for _, data := range items {
			id := uuid.NewString()
			body, err := json.Marshal(EventEnvelope{ID: id, Type: eventType, OccurredAt: occurred, Data: data})
			if err != nil {
				return err
			}
			ids, apps, payloads = append(ids, id), append(apps, target), append(payloads, string(body))
			if len(ids) >= MaxEventBatch {
				if err := flush(); err != nil {
					return err
				}
			}
		}
	}
	return flush()
}

// PublishedAnnouncement is an announcement not yet sent as a portal event.
type PublishedAnnouncement struct {
	ID          string
	Title       string
	Summary     string
	Level       string
	LinkURL     string
	PublishedAt time.Time
	ExpiresAt   *time.Time
	// AllUsers is true for an announcement to everyone; otherwise ClientUUIDs
	// lists the Keycloak clients of the systems it is for.
	AllUsers    bool
	ClientUUIDs []string
}

// SendAnnouncementEvents queues announcement.published, once, for each
// published announcement to all users or to specific systems. resolve turns
// Keycloak client UUIDs into application ids. Announcements published before
// portal events existed are marked sent by the migration.
func (r *PostgresRepository) SendAnnouncementEvents(ctx context.Context, limit int, resolve func(ctx context.Context, clientUUIDs []string) ([]string, error)) (int, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// One scan at a time across backend replicas; announcement rows stay
	// unlocked so admins can keep editing them.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('ihp_announcement_event_log'))`); err != nil {
		return 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT a.id::text, a.title, COALESCE(a.summary, ''), a.level::text, COALESCE(a.link_url, ''),
   COALESCE(a.published_at, a.updated_at), a.expires_at, a.audience_type::text = 'ALL_USERS',
   COALESCE((SELECT array_agg(c.client_id::text) FROM announcement_clients c WHERE c.announcement_id = a.id), '{}')
 FROM announcements a
 WHERE a.status = 'PUBLISHED' AND a.deleted_at IS NULL
   AND a.audience_type::text IN ('ALL_USERS', 'SPECIFIC_CLIENTS')
   AND (a.expires_at IS NULL OR a.expires_at > now())
   AND NOT EXISTS (SELECT 1 FROM ihp_announcement_event_log l WHERE l.announcement_id = a.id)
 ORDER BY a.published_at NULLS LAST, a.id LIMIT $1`, limit)
	if err != nil {
		return 0, err
	}
	var found []PublishedAnnouncement
	for rows.Next() {
		var item PublishedAnnouncement
		var expires sql.NullTime
		if err := rows.Scan(&item.ID, &item.Title, &item.Summary, &item.Level, &item.LinkURL, &item.PublishedAt, &expires,
			&item.AllUsers, pq.Array(&item.ClientUUIDs)); err != nil {
			rows.Close()
			return 0, err
		}
		if expires.Valid {
			t := expires.Time.UTC()
			item.ExpiresAt = &t
		}
		found = append(found, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, item := range found {
		var targets []string
		if item.AllUsers {
			targets, err = subscribedApplications(ctx, tx, EventAnnouncementPublished)
		} else if len(item.ClientUUIDs) > 0 {
			targets, err = resolve(ctx, item.ClientUUIDs)
		}
		if err != nil {
			return 0, err
		}
		data := map[string]any{"announcementId": item.ID, "title": item.Title, "summary": item.Summary,
			"level": item.Level, "publishedAt": item.PublishedAt.UTC().Format(time.RFC3339Nano)}
		if item.LinkURL != "" {
			data["linkUrl"] = item.LinkURL
		}
		if item.ExpiresAt != nil {
			data["expiresAt"] = item.ExpiresAt.Format(time.RFC3339Nano)
		}
		if err := enqueueEvents(ctx, tx, EventAnnouncementPublished, targets, []map[string]any{data}); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO ihp_announcement_event_log (announcement_id) VALUES ($1) ON CONFLICT DO NOTHING`, item.ID); err != nil {
			return 0, err
		}
	}
	return len(found), tx.Commit()
}

func subscribedApplications(ctx context.Context, db execQuerier, eventType string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT application_client_id FROM ihp_application_event_subscriptions WHERE $1 = ANY(events)`, eventType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// DueEventDelivery is a delivery leased to the worker.
type DueEventDelivery struct {
	ID            string
	ApplicationID string
	EventType     string
	Payload       []byte
	Attempts      int
	URL           string
	SecretSalt    string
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
 RETURNING d.id::text, d.application_client_id, d.event_type, d.payload, d.attempts, s.url, s.secret_salt`, limit, int(eventLease.Seconds()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DueEventDelivery
	for rows.Next() {
		var item DueEventDelivery
		if err := rows.Scan(&item.ID, &item.ApplicationID, &item.EventType, &item.Payload, &item.Attempts, &item.URL, &item.SecretSalt); err != nil {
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
