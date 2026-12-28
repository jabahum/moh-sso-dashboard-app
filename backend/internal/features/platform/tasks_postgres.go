package platform

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"
)

// UpsertTask creates the calling application's task or updates it. An update
// older than the stored one is ignored and reported stale.
func (r *PostgresRepository) UpsertTask(ctx context.Context, p Principal, task TaskInput) (TaskStatus, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return TaskStatus{}, err
	}
	defer tx.Rollback()
	// One lock per application keeps the quota right across backend replicas.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "platform-tasks:"+p.ApplicationID); err != nil {
		return TaskStatus{}, err
	}
	var scopes []string
	var launch sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT i.scopes, s.launch_url FROM ihp_application_identities i JOIN ihp_systems s ON s.client_id=i.application_client_id
 WHERE i.oauth_client_id=$1 AND i.subject=$2 AND i.application_client_id=$3 AND i.enabled AND s.enabled AND s.lifecycle_status='active'
 FOR SHARE OF i,s`, p.ClientID, p.Subject, p.ApplicationID).Scan(pq.Array(&scopes), &launch)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (!contains(scopes, TasksWrite) || !p.HasScope(TasksWrite))) {
		return TaskStatus{}, ErrForbidden
	}
	if err != nil {
		return TaskStatus{}, err
	}
	if !taskURLAllowed(task.URL, launch.String) {
		return TaskStatus{}, ErrTaskURL
	}

	var stored time.Time
	err = tx.QueryRowContext(ctx, `SELECT source_updated_at FROM ihp_application_tasks WHERE application_client_id=$1 AND task_id=$2 FOR UPDATE`, p.ApplicationID, task.ID).Scan(&stored)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return TaskStatus{}, err
	}
	incoming, _ := time.Parse(time.RFC3339Nano, task.UpdatedAt)
	if exists && incoming.Before(stored) {
		result, err := taskStatus(ctx, tx, p.ApplicationID, task.ID)
		if err != nil {
			return TaskStatus{}, err
		}
		result.Stale = true
		return result, tx.Commit()
	}

	var recent int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ihp_application_tasks WHERE application_client_id=$1 AND updated_at > now()-interval '1 minute'`, p.ApplicationID).Scan(&recent); err != nil {
		return TaskStatus{}, err
	}
	if recent >= TasksPerMinute {
		return TaskStatus{}, ErrTaskQuota
	}

	var due any
	if task.DueAt != "" {
		due = task.DueAt
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ihp_application_tasks
 (application_client_id, task_id, assignee_user_id, title, description, url, priority, status, due_at, source_updated_at, closed_at)
 VALUES ($1, $2, $3::uuid, $4, $5, $6, $7, $8, $9::timestamptz, $10::timestamptz, CASE WHEN $8 = 'open' THEN NULL ELSE now() END)
 ON CONFLICT (application_client_id, task_id) DO UPDATE SET
   assignee_user_id = EXCLUDED.assignee_user_id, title = EXCLUDED.title, description = EXCLUDED.description,
   url = EXCLUDED.url, priority = EXCLUDED.priority, status = EXCLUDED.status, due_at = EXCLUDED.due_at,
   source_updated_at = EXCLUDED.source_updated_at, updated_at = now(),
   closed_at = CASE WHEN EXCLUDED.status = 'open' THEN NULL
                    ELSE COALESCE(ihp_application_tasks.closed_at, now()) END`,
		p.ApplicationID, task.ID, task.Assignee.UserID, task.Title, task.Description, task.URL, task.Priority, task.Status, due, task.UpdatedAt); err != nil {
		return TaskStatus{}, err
	}
	result, err := taskStatus(ctx, tx, p.ApplicationID, task.ID)
	if err != nil {
		return TaskStatus{}, err
	}
	result.Created = !exists
	return result, tx.Commit()
}

func taskStatus(ctx context.Context, tx *sql.Tx, application, id string) (TaskStatus, error) {
	var result TaskStatus
	var updated time.Time
	err := tx.QueryRowContext(ctx, `SELECT task_id, application_client_id, assignee_user_id::text, status, source_updated_at
 FROM ihp_application_tasks WHERE application_client_id=$1 AND task_id=$2`, application, id).Scan(&result.ID, &result.ApplicationID, &result.AssigneeUserID, &result.Status, &updated)
	result.UpdatedAt = updated.UTC().Format(time.RFC3339Nano)
	return result, err
}

// ListUserTasks returns a person's tasks from active, enabled applications:
// open ones (high priority, then soonest due, then newest), or ones closed as
// done in the last 30 days (newest first). At most 200.
func (r *PostgresRepository) ListUserTasks(ctx context.Context, userID, status string) ([]UserTask, error) {
	query := `SELECT t.task_id, t.application_client_id, COALESCE(NULLIF(s.display_name, ''), s.client_id), t.title, t.description, t.url,
 t.priority, t.status, t.due_at, t.source_updated_at
 FROM ihp_application_tasks t JOIN ihp_systems s ON s.client_id = t.application_client_id
 WHERE t.assignee_user_id = $1::uuid AND s.enabled AND s.lifecycle_status = 'active'`
	if status == TaskDone {
		query += ` AND t.status = 'done' AND t.closed_at > now() - interval '30 days' ORDER BY t.closed_at DESC`
	} else {
		query += ` AND t.status = 'open' ORDER BY (t.priority = 'high') DESC, t.due_at ASC NULLS LAST, t.source_updated_at DESC`
	}
	rows, err := r.DB.QueryContext(ctx, query+` LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []UserTask{}
	for rows.Next() {
		var item UserTask
		var due sql.NullTime
		var updated time.Time
		if err := rows.Scan(&item.ID, &item.Application.ID, &item.Application.Name, &item.Title, &item.Description, &item.URL,
			&item.Priority, &item.Status, &due, &updated); err != nil {
			return nil, err
		}
		if due.Valid {
			item.DueAt = due.Time.UTC().Format(time.RFC3339Nano)
		}
		item.UpdatedAt = updated.UTC().Format(time.RFC3339Nano)
		items = append(items, item)
	}
	return items, rows.Err()
}
