// Package notification_admin holds the queries behind Admin -> Notifications:
// the rules admins set per notification type, how often each type is sent,
// the activity list and per-channel totals.
package notification_admin

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	storepkg "github.com/moh-sso-dashboard/internal/db/sqlc"
)

// Rule is an admin's override of the built-in rule for one notification type.
type Rule struct {
	Type                string
	AdminEmail          string
	RepeatCount         int
	RepeatWindowMinutes int
	UpdatedBy           string
	UpdatedAt           time.Time
}

// TypeStat is how often one notification type was created.
type TypeStat struct {
	Type           string
	Since          int64
	LastAt         time.Time
	LatestTitle    string
	LatestSeverity string
}

// ActivityFilter narrows the activity list. Group folds repeats of the same
// notification to the same recipient into one row.
type ActivityFilter struct {
	Search  string
	Channel string
	Status  string
	Group   bool
	Since   time.Time
	Limit   int32
	Offset  int32
}

// ActivityDelivery is one channel's delivery of the newest notification in a row.
type ActivityDelivery struct {
	ID          uuid.UUID
	Channel     string
	Status      string
	LastError   string
	Attempts    int32
	MaxAttempts int32
	UpdatedAt   time.Time
}

// ActivityRow is one notification, or one group of repeats.
type ActivityRow struct {
	NotificationID uuid.UUID
	Type           string
	Title          string
	Message        string
	Severity       string
	Recipient      string
	Count          int64
	FirstAt        time.Time
	LastAt         time.Time
	Deliveries     []ActivityDelivery
}

// ChannelTotal sums one channel's deliveries.
type ChannelTotal struct {
	Channel    string
	Total      int64
	Sent       int64
	Failed     int64
	Pending    int64
	Stuck      int64
	LastSentAt sql.NullTime
}

type Repository interface {
	ListRules(ctx context.Context) ([]Rule, error)
	UpsertRule(ctx context.Context, rule Rule) (Rule, error)
	DeleteRule(ctx context.Context, notificationType string) error
	TypeStats(ctx context.Context, since time.Time) ([]TypeStat, error)
	CountSince(ctx context.Context, notificationType string, since time.Time) (int64, error)
	Activity(ctx context.Context, filter ActivityFilter) ([]ActivityRow, int64, error)
	ChannelTotals(ctx context.Context, stuckBefore time.Time) ([]ChannelTotal, error)
}

type repository struct {
	db *sql.DB
}

func NewRepository(store storepkg.Store) Repository {
	var primaryDB *sql.DB
	if sqlStore, ok := store.(*storepkg.SQLStore); ok && sqlStore != nil {
		primaryDB = sqlStore.DB()
	}
	return &repository{db: primaryDB}
}

// NewRepositoryForDB is used by tests that hold a *sql.DB.
func NewRepositoryForDB(db *sql.DB) Repository {
	return &repository{db: db}
}

var errNoDatabase = errors.New("notification admin database is nil")

func (r *repository) ready() error {
	if r == nil || r.db == nil {
		return errNoDatabase
	}
	return nil
}

func (r *repository) ListRules(ctx context.Context) ([]Rule, error) {
	if err := r.ready(); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT type, admin_email, repeat_count, repeat_window_minutes, COALESCE(updated_by, ''), updated_at
		FROM notification_rules
		ORDER BY type
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	rules := []Rule{}
	for rows.Next() {
		var rule Rule
		if err := rows.Scan(&rule.Type, &rule.AdminEmail, &rule.RepeatCount, &rule.RepeatWindowMinutes, &rule.UpdatedBy, &rule.UpdatedAt); err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

func (r *repository) UpsertRule(ctx context.Context, rule Rule) (Rule, error) {
	if err := r.ready(); err != nil {
		return Rule{}, err
	}
	var saved Rule
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO notification_rules (type, admin_email, repeat_count, repeat_window_minutes, updated_by, updated_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), now())
		ON CONFLICT (type) DO UPDATE SET
			admin_email = EXCLUDED.admin_email,
			repeat_count = EXCLUDED.repeat_count,
			repeat_window_minutes = EXCLUDED.repeat_window_minutes,
			updated_by = EXCLUDED.updated_by,
			updated_at = now()
		RETURNING type, admin_email, repeat_count, repeat_window_minutes, COALESCE(updated_by, ''), updated_at
	`, rule.Type, rule.AdminEmail, rule.RepeatCount, rule.RepeatWindowMinutes, rule.UpdatedBy).Scan(
		&saved.Type, &saved.AdminEmail, &saved.RepeatCount, &saved.RepeatWindowMinutes, &saved.UpdatedBy, &saved.UpdatedAt,
	)
	return saved, err
}

func (r *repository) DeleteRule(ctx context.Context, notificationType string) error {
	if err := r.ready(); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM notification_rules WHERE type = $1`, notificationType)
	return err
}

func (r *repository) TypeStats(ctx context.Context, since time.Time) ([]TypeStat, error) {
	if err := r.ready(); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT
			type,
			COUNT(*) FILTER (WHERE created_at >= $1)::bigint,
			MAX(created_at),
			(ARRAY_AGG(title ORDER BY created_at DESC))[1],
			COALESCE((ARRAY_AGG(severity ORDER BY created_at DESC))[1], '')
		FROM notifications
		GROUP BY type
	`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stats := []TypeStat{}
	for rows.Next() {
		var stat TypeStat
		if err := rows.Scan(&stat.Type, &stat.Since, &stat.LastAt, &stat.LatestTitle, &stat.LatestSeverity); err != nil {
			return nil, err
		}
		stats = append(stats, stat)
	}
	return stats, rows.Err()
}

func (r *repository) CountSince(ctx context.Context, notificationType string, since time.Time) (int64, error) {
	if err := r.ready(); err != nil {
		return 0, err
	}
	var count int64
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM notifications WHERE type = $1 AND created_at >= $2
	`, notificationType, since).Scan(&count)
	return count, err
}

// likePattern escapes LIKE wildcards so a search matches literally.
func likePattern(search string) string {
	search = strings.TrimSpace(search)
	if search == "" {
		return ""
	}
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(search) + "%"
}

func (r *repository) Activity(ctx context.Context, filter ActivityFilter) ([]ActivityRow, int64, error) {
	if err := r.ready(); err != nil {
		return nil, 0, err
	}
	if filter.Limit <= 0 || filter.Limit > 200 {
		filter.Limit = 50
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	rows, err := r.db.QueryContext(ctx, `
		WITH base AS (
			SELECT
				n.id,
				n.type,
				n.title,
				n.created_at,
				COALESCE(
					(SELECT NULLIF(d.recipient->>'email', '') FROM notification_deliveries d
						WHERE d.notification_id = n.id AND d.channel = 'email' ORDER BY d.created_at LIMIT 1),
					(SELECT NULLIF(COALESCE(d.recipient->>'phone', d.recipient->>'phone_number'), '') FROM notification_deliveries d
						WHERE d.notification_id = n.id AND d.channel = 'sms' ORDER BY d.created_at LIMIT 1),
					'role:' || n.target_role
				) AS recipient
			FROM notifications n
			WHERE n.created_at >= $1
				AND ($2 = '' AND $3 = '' OR EXISTS (
					SELECT 1 FROM notification_deliveries d
					WHERE d.notification_id = n.id
						AND ($2 = '' OR d.channel = $2)
						AND ($3 = '' OR d.status = $3)
				))
		),
		filtered AS (
			SELECT * FROM base
			WHERE $4 = ''
				OR title ILIKE $4
				OR type ILIKE $4
				OR recipient ILIKE $4
		),
		grouped AS (
			SELECT
				CASE WHEN $5 THEN type || E'\x1f' || title || E'\x1f' || recipient ELSE id::text END AS group_key,
				(ARRAY_AGG(id ORDER BY created_at DESC))[1] AS latest_id,
				(ARRAY_AGG(recipient ORDER BY created_at DESC))[1] AS recipient,
				COUNT(*)::bigint AS repeats,
				MIN(created_at) AS first_at,
				MAX(created_at) AS last_at
			FROM filtered
			GROUP BY 1
		)
		SELECT
			g.latest_id,
			n.type,
			n.title,
			n.message,
			COALESCE(n.severity, ''),
			g.recipient,
			g.repeats,
			g.first_at,
			g.last_at,
			COUNT(*) OVER ()::bigint AS total
		FROM grouped g
		JOIN notifications n ON n.id = g.latest_id
		ORDER BY g.last_at DESC, g.latest_id
		LIMIT $6 OFFSET $7
	`, filter.Since, strings.TrimSpace(filter.Channel), strings.ToUpper(strings.TrimSpace(filter.Status)),
		likePattern(filter.Search), filter.Group, filter.Limit, filter.Offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []ActivityRow{}
	var total int64
	ids := []string{}
	index := map[uuid.UUID]int{}
	for rows.Next() {
		var row ActivityRow
		if err := rows.Scan(&row.NotificationID, &row.Type, &row.Title, &row.Message, &row.Severity,
			&row.Recipient, &row.Count, &row.FirstAt, &row.LastAt, &total); err != nil {
			return nil, 0, err
		}
		index[row.NotificationID] = len(items)
		ids = append(ids, row.NotificationID.String())
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(items) == 0 {
		return items, 0, nil
	}

	deliveryRows, err := r.db.QueryContext(ctx, `
		SELECT id, notification_id, channel, status, COALESCE(last_error, ''), attempts, max_attempts, updated_at
		FROM notification_deliveries
		WHERE notification_id = ANY($1::uuid[])
		ORDER BY created_at
	`, pq.Array(ids))
	if err != nil {
		return nil, 0, err
	}
	defer deliveryRows.Close()

	for deliveryRows.Next() {
		var delivery ActivityDelivery
		var notificationID uuid.UUID
		if err := deliveryRows.Scan(&delivery.ID, &notificationID, &delivery.Channel, &delivery.Status,
			&delivery.LastError, &delivery.Attempts, &delivery.MaxAttempts, &delivery.UpdatedAt); err != nil {
			return nil, 0, err
		}
		if i, ok := index[notificationID]; ok {
			items[i].Deliveries = append(items[i].Deliveries, delivery)
		}
	}
	return items, total, deliveryRows.Err()
}

func (r *repository) ChannelTotals(ctx context.Context, stuckBefore time.Time) ([]ChannelTotal, error) {
	if err := r.ready(); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT
			channel,
			COUNT(*)::bigint,
			COUNT(*) FILTER (WHERE status = 'SENT')::bigint,
			COUNT(*) FILTER (WHERE status = 'FAILED')::bigint,
			COUNT(*) FILTER (WHERE status IN ('PENDING', 'PROCESSING', 'RETRY'))::bigint,
			COUNT(*) FILTER (WHERE status IN ('PENDING', 'PROCESSING', 'RETRY') AND created_at < $1)::bigint,
			MAX(sent_at)
		FROM notification_deliveries
		GROUP BY channel
		ORDER BY channel
	`, stuckBefore)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	totals := []ChannelTotal{}
	for rows.Next() {
		var total ChannelTotal
		if err := rows.Scan(&total.Channel, &total.Total, &total.Sent, &total.Failed, &total.Pending, &total.Stuck, &total.LastSentAt); err != nil {
			return nil, err
		}
		totals = append(totals, total)
	}
	return totals, rows.Err()
}
