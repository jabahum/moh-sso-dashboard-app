package platform

import (
	"context"
	"time"
)

// ReportStatus stores the calling application's latest status.
func (r *PostgresRepository) ReportStatus(ctx context.Context, p Principal, input StatusInput) (ApplicationStatus, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return ApplicationStatus{}, err
	}
	defer tx.Rollback()
	if err := requireBoundScope(ctx, tx, p, StatusWrite); err != nil {
		return ApplicationStatus{}, err
	}
	var reported time.Time
	if err := tx.QueryRowContext(ctx, `INSERT INTO ihp_application_status (application_client_id, status, message, reported_by, reported_at)
 VALUES ($1, $2, $3, $4, now())
 ON CONFLICT (application_client_id) DO UPDATE SET status = EXCLUDED.status, message = EXCLUDED.message,
   reported_by = EXCLUDED.reported_by, reported_at = EXCLUDED.reported_at
 RETURNING reported_at`, p.ApplicationID, input.Status, input.Message, p.Subject).Scan(&reported); err != nil {
		return ApplicationStatus{}, err
	}
	if err := tx.Commit(); err != nil {
		return ApplicationStatus{}, err
	}
	return effectiveStatus(ApplicationStatus{ApplicationID: p.ApplicationID, Status: input.Status, Message: input.Message}, reported, reported), nil
}

// ListApplicationStatuses returns every active, enabled application's latest
// report, with stale ones shown as unknown.
func (r *PostgresRepository) ListApplicationStatuses(ctx context.Context) ([]ApplicationStatus, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT st.application_client_id, st.status, st.message, st.reported_at, now()
 FROM ihp_application_status st JOIN ihp_systems s ON s.client_id = st.application_client_id
 WHERE s.enabled AND s.lifecycle_status = 'active' ORDER BY st.application_client_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ApplicationStatus{}
	for rows.Next() {
		var item ApplicationStatus
		var reported, now time.Time
		if err := rows.Scan(&item.ApplicationID, &item.Status, &item.Message, &reported, &now); err != nil {
			return nil, err
		}
		items = append(items, effectiveStatus(item, reported, now))
	}
	return items, rows.Err()
}
