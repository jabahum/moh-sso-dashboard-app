package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/moh-sso-dashboard/internal/observability"
)

var errNoBroadcast = errors.New("no broadcast with this key")

// FindBroadcast returns the broadcast an application sent with this key, or
// errNoBroadcast; ErrIdempotencyConflict when the key was used for another.
func (r *PostgresRepository) FindBroadcast(ctx context.Context, application, key, hash string) (BroadcastResult, error) {
	return findBroadcast(ctx, r.DB, application, key, hash)
}

func findBroadcast(ctx context.Context, db notificationQuerier, application, key, hash string) (BroadcastResult, error) {
	var result BroadcastResult
	var stored string
	var created time.Time
	err := db.QueryRowContext(ctx, `SELECT id::text, request_hash, recipients, in_app, email, sms, skipped, created_at
 FROM ihp_application_broadcasts WHERE application_client_id=$1 AND idempotency_key=$2`, application, key).
		Scan(&result.ID, &stored, &result.Recipients, &result.InApp, &result.Email, &result.SMS, &result.Skipped, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return BroadcastResult{}, errNoBroadcast
	}
	if err != nil {
		return BroadcastResult{}, err
	}
	if stored != hash {
		return BroadcastResult{}, ErrIdempotencyConflict
	}
	result.CreatedAt = created.UTC().Format(time.RFC3339Nano)
	return result, nil
}

// Broadcast queues one notification per recipient: in their bell, by email
// unless they turned email off, by SMS where they turned it on and gave a
// phone number. All in one transaction, in bulk statements.
func (r *PostgresRepository) Broadcast(ctx context.Context, p Principal, key string, input BroadcastInput, recipients []BroadcastRecipient, skipped int) (BroadcastResult, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return BroadcastResult{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "platform-broadcasts:"+p.ApplicationID); err != nil {
		return BroadcastResult{}, err
	}
	if err := requireBoundScope(ctx, tx, p, NotificationsBroadcast); err != nil {
		return BroadcastResult{}, err
	}
	hash := broadcastHash(input)
	if replay, err := findBroadcast(ctx, tx, p.ApplicationID, key, hash); err == nil {
		replay.Replayed = true
		return replay, tx.Commit()
	} else if !errors.Is(err, errNoBroadcast) {
		return BroadcastResult{}, err
	}
	var recent int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ihp_application_broadcasts WHERE application_client_id=$1 AND created_at > now()-interval '1 hour'`, p.ApplicationID).Scan(&recent); err != nil {
		return BroadcastResult{}, err
	}
	if recent >= BroadcastsPerHour {
		return BroadcastResult{}, ErrBroadcastQuota
	}

	ids := make([]string, len(recipients))
	for i, recipient := range recipients {
		ids[i] = recipient.UserID
	}
	type preference struct {
		email, sms, verified bool
		phone, start, end    string
	}
	prefs := map[string]preference{}
	rows, err := tx.QueryContext(ctx, `SELECT user_id, email_enabled, sms_enabled, phone_verified, COALESCE(phone_number,''),
 COALESCE(quiet_hours_start,''), COALESCE(quiet_hours_end,'') FROM notification_preferences WHERE user_id = ANY($1::text[])`, pq.Array(ids))
	if err != nil {
		return BroadcastResult{}, err
	}
	for rows.Next() {
		var id string
		var pref preference
		if err := rows.Scan(&id, &pref.email, &pref.sms, &pref.verified, &pref.phone, &pref.start, &pref.end); err != nil {
			rows.Close()
			return BroadcastResult{}, err
		}
		prefs[id] = pref
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return BroadcastResult{}, err
	}

	broadcastID := uuid.NewString()
	result := BroadcastResult{ID: broadcastID, Skipped: skipped}
	wantInApp, wantEmail, wantSMS := slices.Contains(input.Channels, ChannelInApp), slices.Contains(input.Channels, ChannelEmail), slices.Contains(input.Channels, ChannelSMS)
	var notificationIDs, audiences []string
	var deliveryIDs, deliveryNotifications, channels, deliveryRecipients, payloads []string
	var scheduled []*time.Time
	emailPayload, _ := json.Marshal(map[string]string{"subject": input.Title, "text_body": input.Message, "application_id": p.ApplicationID, "broadcast_id": broadcastID})
	smsPayload, _ := json.Marshal(map[string]string{"body": smsBody(input.Title, input.Message)})
	for _, recipient := range recipients {
		pref, hasPref := prefs[recipient.UserID]
		email := wantEmail && recipient.Email != "" && (!hasPref || pref.email)
		sms := wantSMS && hasPref && pref.sms && pref.phone != "" && (pref.verified || !r.RequireVerifiedPhone)
		if !wantInApp && !email && !sms {
			continue
		}
		notificationID := uuid.NewString()
		notificationIDs = append(notificationIDs, notificationID)
		audience := ""
		if wantInApp {
			audience = "user:" + recipient.UserID
			result.InApp++
		}
		audiences = append(audiences, audience)
		result.Recipients++
		if email {
			to, _ := json.Marshal(map[string]string{"email": recipient.Email, "name": recipient.Name})
			deliveryIDs, deliveryNotifications, channels = append(deliveryIDs, uuid.NewString()), append(deliveryNotifications, notificationID), append(channels, ChannelEmail)
			deliveryRecipients, payloads = append(deliveryRecipients, string(to)), append(payloads, string(emailPayload))
			// An email inside the person's quiet hours waits until they end.
			scheduled = append(scheduled, r.quietUntil(pref.start, pref.end))
			result.Email++
		}
		if sms {
			to, _ := json.Marshal(map[string]string{"phone": pref.phone})
			deliveryIDs, deliveryNotifications, channels = append(deliveryIDs, uuid.NewString()), append(deliveryNotifications, notificationID), append(channels, ChannelSMS)
			deliveryRecipients, payloads = append(deliveryRecipients, string(to)), append(payloads, string(smsPayload))
			scheduled = append(scheduled, nil)
			result.SMS++
		}
	}
	metadata, _ := json.Marshal(map[string]string{"application_id": p.ApplicationID, "broadcast_id": broadcastID, "request_id": observability.RequestIDFromContext(ctx)})
	if len(notificationIDs) > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO notifications (id,type,title,message,severity,target_role,metadata,audience)
 SELECT n.id, 'platform.application', $2, $3, 'info', $4, $5::jsonb, n.audience FROM unnest($1::uuid[], $6::text[]) AS n(id, audience)`,
			pq.Array(notificationIDs), input.Title, input.Message, "application:"+p.ApplicationID, string(metadata), pq.Array(audiences)); err != nil {
			return BroadcastResult{}, err
		}
	}
	if len(deliveryIDs) > 0 {
		at := make([]sql.NullTime, len(scheduled))
		for i, when := range scheduled {
			if when != nil {
				at[i] = sql.NullTime{Time: *when, Valid: true}
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO notification_deliveries (id,notification_id,channel,recipient,payload,max_attempts,scheduled_at)
 SELECT d.id, d.notification_id, d.channel, d.recipient, d.payload, 5, d.scheduled_at FROM unnest($1::uuid[], $2::uuid[], $3::text[], $4::jsonb[], $5::jsonb[], $6::timestamptz[]) AS d(id, notification_id, channel, recipient, payload, scheduled_at)`,
			pq.Array(deliveryIDs), pq.Array(deliveryNotifications), pq.Array(channels), pq.Array(deliveryRecipients), pq.Array(payloads), pq.Array(at)); err != nil {
			return BroadcastResult{}, err
		}
	}
	var created time.Time
	if err := tx.QueryRowContext(ctx, `INSERT INTO ihp_application_broadcasts (id,application_client_id,idempotency_key,request_hash,recipients,in_app,email,sms,skipped,created_by)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING created_at`, broadcastID, p.ApplicationID, key, hash, result.Recipients, result.InApp, result.Email, result.SMS, result.Skipped, p.Subject).Scan(&created); err != nil {
		return BroadcastResult{}, err
	}
	result.CreatedAt = created.UTC().Format(time.RFC3339Nano)
	// Counts only: never recipients or message bodies in operational audit details.
	details, _ := json.Marshal(map[string]any{"requestId": observability.RequestIDFromContext(ctx), "recipients": result.Recipients, "channels": input.Channels})
	if _, err := tx.ExecContext(ctx, `INSERT INTO ihp_rbac_audit_events (actor_user_id,action,resource_type,resource_id,system_client_id,details)
 VALUES ($1,'application.notification.broadcast','application_broadcast',$2,$3,$4::jsonb)`, p.Subject, broadcastID, p.ApplicationID, string(details)); err != nil {
		return BroadcastResult{}, err
	}
	return result, tx.Commit()
}

// requireBoundScope rechecks, inside the transaction, that the caller's
// binding is enabled, its application active and the scope granted in both
// the binding and the token.
func requireBoundScope(ctx context.Context, tx *sql.Tx, p Principal, scope string) error {
	var scopes []string
	err := tx.QueryRowContext(ctx, `SELECT i.scopes FROM ihp_application_identities i JOIN ihp_systems s ON s.client_id=i.application_client_id
 WHERE i.oauth_client_id=$1 AND i.subject=$2 AND i.application_client_id=$3 AND i.enabled AND s.enabled AND s.lifecycle_status='active'
 FOR SHARE OF i,s`, p.ClientID, p.Subject, p.ApplicationID).Scan(pq.Array(&scopes))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (!contains(scopes, scope) || !p.HasScope(scope))) {
		return ErrForbidden
	}
	return err
}
