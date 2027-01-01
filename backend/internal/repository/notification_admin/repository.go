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
// notification to the same recipient into one row. Status matches the outcome
// a delivery reached (see notification_delivery_outcome, migration 000077).
type ActivityFilter struct {
	Search  string
	Channel string
	Status  string
	Group   bool
	Since   time.Time
	Limit   int32
	Offset  int32
}

// ActivityChannel sums one channel's deliveries of the newest notification
// in a row. An announcement can have thousands of deliveries on one channel,
// so only the counts are read; the delivery itself is given when the channel
// has just one.
type ActivityChannel struct {
	Channel   string
	Total     int64
	Sent      int64
	Failed    int64
	Waiting   int64
	Cancelled int64
	UpdatedAt time.Time

	// Set only when Total is 1.
	DeliveryID  uuid.NullUUID
	Status      string // the delivery's own status, which retry and cancel act on
	Outcome     string // the status it reached
	LastError   string
	Attempts    int32
	MaxAttempts int32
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
	Channels       []ActivityChannel
}

// ChannelTotal sums one channel's recent deliveries (Total, Sent, Failed,
// LastSentAt) and every delivery still waiting (Pending, Stuck).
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
	// TypeStats covers the types created since seenSince: how many since
	// countSince, and the newest one's time, title and severity.
	TypeStats(ctx context.Context, countSince, seenSince time.Time) ([]TypeStat, error)
	CountSince(ctx context.Context, notificationType string, since time.Time) (int64, error)
	// AdminEmailQueuedSince reports whether a notification of this type
	// created since then already has an email delivery to adminEmail.
	AdminEmailQueuedSince(ctx context.Context, notificationType, adminEmail string, since time.Time) (bool, error)
	// Activity returns one page of rows, newest first, and whether more
	// rows follow it.
	Activity(ctx context.Context, filter ActivityFilter) ([]ActivityRow, bool, error)
	// ChannelTotals sums deliveries of notifications created since
	// recentSince, and counts every waiting delivery, stuck when created
	// before stuckBefore.
	ChannelTotals(ctx context.Context, recentSince, stuckBefore time.Time) ([]ChannelTotal, error)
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

func (r *repository) TypeStats(ctx context.Context, countSince, seenSince time.Time) ([]TypeStat, error) {
	if err := r.ready(); err != nil {
		return nil, err
	}
	// One pass over the window's rows in (type, created_at DESC) order, which
	// idx_notifications_type_created_at gives: the first row of each type is
	// its newest, and the window count runs beside it.
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT ON (type)
			type,
			(COUNT(*) FILTER (WHERE created_at >= $1) OVER (PARTITION BY type))::bigint,
			created_at,
			title,
			COALESCE(severity, '')
		FROM notifications
		WHERE created_at >= $2
		ORDER BY type, created_at DESC
	`, countSince, seenSince)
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

func (r *repository) AdminEmailQueuedSince(ctx context.Context, notificationType, adminEmail string, since time.Time) (bool, error) {
	if err := r.ready(); err != nil {
		return false, err
	}
	var queued bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM notifications n
			JOIN notification_deliveries d ON d.notification_id = n.id
			WHERE n.type = $1
				AND n.created_at >= $2
				AND d.channel = 'email'
				AND lower(d.recipient->>'email') = lower($3)
		)
	`, notificationType, since, adminEmail).Scan(&queued)
	return queued, err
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

// activityRecipient is the first email address, else the first phone number,
// the notification was sent to. Rows with neither read as their role.
const activityRecipient = `
	LEFT JOIN LATERAL (
		SELECT a.address
		FROM (
			SELECT
				CASE WHEN d.channel = 'email' THEN NULLIF(d.recipient->>'email', '')
					ELSE NULLIF(COALESCE(d.recipient->>'phone', d.recipient->>'phone_number'), '')
				END AS address,
				d.channel,
				d.created_at
			FROM notification_deliveries d
			WHERE d.notification_id = n.id AND d.channel IN ('email', 'sms')
		) a
		WHERE a.address IS NOT NULL
		ORDER BY (a.channel = 'email') DESC, a.created_at
		LIMIT 1
	) r ON TRUE`

// activityDeliveryFilter keeps notifications with a delivery on the channel
// ($2) that reached the status ($3), when either is given.
const activityDeliveryFilter = `
	($2 = '' AND $3 = '' OR EXISTS (
		SELECT 1 FROM notification_deliveries d
		WHERE d.notification_id = n.id
			AND ($2 = '' OR d.channel = $2)
			AND ($3 = '' OR notification_delivery_outcome(d.id, d.channel, d.status) = $3)
	))`

func (r *repository) Activity(ctx context.Context, filter ActivityFilter) ([]ActivityRow, bool, error) {
	if err := r.ready(); err != nil {
		return nil, false, err
	}
	if filter.Limit <= 0 || filter.Limit > 200 {
		filter.Limit = 50
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	channel := strings.TrimSpace(filter.Channel)
	status := strings.ToUpper(strings.TrimSpace(filter.Status))
	search := likePattern(filter.Search)

	// One row more than the page says whether another page follows, without
	// counting every match.
	var (
		rows *sql.Rows
		err  error
	)
	if !filter.Group && search == "" {
		// Newest first straight off the created_at index: the recipient is
		// looked up only for the rows on the page.
		rows, err = r.db.QueryContext(ctx, `
			SELECT n.id, n.type, n.title, n.message, COALESCE(n.severity, ''),
				COALESCE(r.address, 'role:' || n.target_role), 1::bigint, n.created_at, n.created_at
			FROM notifications n
			`+activityRecipient+`
			WHERE n.created_at >= $1 AND `+activityDeliveryFilter+`
			ORDER BY n.created_at DESC, n.id
			LIMIT $4 OFFSET $5
		`, filter.Since, channel, status, filter.Limit+1, filter.Offset)
	} else {
		rows, err = r.db.QueryContext(ctx, `
			WITH base AS (
				SELECT n.id, n.type, n.title, n.created_at,
					COALESCE(r.address, 'role:' || n.target_role) AS recipient
				FROM notifications n
				`+activityRecipient+`
				WHERE n.created_at >= $1 AND `+activityDeliveryFilter+`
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
			SELECT g.latest_id, n.type, n.title, n.message, COALESCE(n.severity, ''),
				g.recipient, g.repeats, g.first_at, g.last_at
			FROM grouped g
			JOIN notifications n ON n.id = g.latest_id
			ORDER BY g.last_at DESC, g.latest_id
			LIMIT $6 OFFSET $7
		`, filter.Since, channel, status, search, filter.Group, filter.Limit+1, filter.Offset)
	}
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	items := []ActivityRow{}
	for rows.Next() {
		var row ActivityRow
		if err := rows.Scan(&row.NotificationID, &row.Type, &row.Title, &row.Message, &row.Severity,
			&row.Recipient, &row.Count, &row.FirstAt, &row.LastAt); err != nil {
			return nil, false, err
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(items) > int(filter.Limit)
	if hasMore {
		items = items[:filter.Limit]
	}
	if len(items) == 0 {
		return items, false, nil
	}
	if err := r.attachActivityChannels(ctx, items); err != nil {
		return nil, false, err
	}
	return items, hasMore, nil
}

// attachActivityChannels adds each row's per-channel delivery counts.
func (r *repository) attachActivityChannels(ctx context.Context, items []ActivityRow) error {
	ids := make([]string, len(items))
	index := make(map[uuid.UUID]int, len(items))
	for i, item := range items {
		ids[i] = item.NotificationID.String()
		index[item.NotificationID] = i
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT
			notification_id,
			channel,
			COUNT(*)::bigint,
			COUNT(*) FILTER (WHERE outcome = 'SENT')::bigint,
			COUNT(*) FILTER (WHERE outcome = 'FAILED')::bigint,
			COUNT(*) FILTER (WHERE outcome IN ('PENDING', 'PROCESSING', 'RETRY'))::bigint,
			COUNT(*) FILTER (WHERE outcome = 'CANCELLED')::bigint,
			MAX(updated_at),
			MIN(id::text),
			MIN(status),
			MIN(outcome),
			COALESCE(MAX(last_error), ''),
			MAX(attempts),
			MAX(max_attempts)
		FROM (
			SELECT d.id, d.notification_id, d.channel, d.status, d.last_error, d.attempts,
				d.max_attempts, d.updated_at,
				notification_delivery_outcome(d.id, d.channel, d.status) AS outcome
			FROM notification_deliveries d
			WHERE d.notification_id = ANY($1::uuid[])
		) x
		GROUP BY notification_id, channel
		ORDER BY notification_id, channel
	`, pq.Array(ids))
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			notificationID uuid.UUID
			c              ActivityChannel
			deliveryID     string
		)
		if err := rows.Scan(&notificationID, &c.Channel, &c.Total, &c.Sent, &c.Failed, &c.Waiting,
			&c.Cancelled, &c.UpdatedAt, &deliveryID, &c.Status, &c.Outcome, &c.LastError,
			&c.Attempts, &c.MaxAttempts); err != nil {
			return err
		}
		if c.Total == 1 {
			if id, err := uuid.Parse(deliveryID); err == nil {
				c.DeliveryID = uuid.NullUUID{UUID: id, Valid: true}
			}
		} else {
			// The aggregates of several deliveries describe none of them.
			c.Status, c.Outcome, c.LastError, c.Attempts, c.MaxAttempts = "", "", "", 0, 0
		}
		if i, ok := index[notificationID]; ok {
			items[i].Channels = append(items[i].Channels, c)
		}
	}
	return rows.Err()
}

func (r *repository) ChannelTotals(ctx context.Context, recentSince, stuckBefore time.Time) ([]ChannelTotal, error) {
	if err := r.ready(); err != nil {
		return nil, err
	}
	// Recent deliveries are found through their notifications' created_at
	// index, and waiting ones through the (channel, status) index, so
	// neither reads the whole table.
	rows, err := r.db.QueryContext(ctx, `
		WITH recent AS (
			SELECT
				d.channel,
				COUNT(*)::bigint AS total,
				COUNT(*) FILTER (WHERE d.status = 'SENT')::bigint AS sent,
				COUNT(*) FILTER (WHERE d.status = 'FAILED')::bigint AS failed,
				MAX(d.sent_at) AS last_sent_at
			FROM notifications n
			JOIN notification_deliveries d ON d.notification_id = n.id
			WHERE n.created_at >= $1
			GROUP BY d.channel
		),
		waiting AS (
			SELECT
				channel,
				COUNT(*)::bigint AS pending,
				COUNT(*) FILTER (WHERE created_at < $2)::bigint AS stuck
			FROM notification_deliveries
			WHERE status IN ('PENDING', 'PROCESSING', 'RETRY')
			GROUP BY channel
		)
		SELECT
			COALESCE(recent.channel, waiting.channel),
			COALESCE(recent.total, 0),
			COALESCE(recent.sent, 0),
			COALESCE(recent.failed, 0),
			COALESCE(waiting.pending, 0),
			COALESCE(waiting.stuck, 0),
			recent.last_sent_at
		FROM recent
		FULL JOIN waiting ON waiting.channel = recent.channel
		ORDER BY 1
	`, recentSince, stuckBefore)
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
