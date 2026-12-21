package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/moh-sso-dashboard/internal/http/apierror"
)

type PostgresImportJobStore struct{ DB *sql.DB }

const importJobColumns = `id::text,created_by,request_id::text,review_token,filename,
 CASE WHEN status='previewed' THEN 'queued' ELSE status::text END,total_rows,
 success_count,skipped_count,failure_count,enabled,email_verified,error_message,created_at,updated_at`

type jobScanner interface{ Scan(...any) error }

func scanImportJob(scanner jobScanner) (*UserImportJob, error) {
	var job UserImportJob
	err := scanner.Scan(&job.ID, &job.ActorID, &job.RequestID, &job.ReviewToken, &job.Filename, &job.Status, &job.Total, &job.Created, &job.Skipped, &job.Failed, &job.Enabled, &job.EmailVerified, &job.Error, &job.CreatedAt, &job.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrImportJobNotFound
	}
	job.Processed = job.Created + job.Skipped + job.Failed
	job.Rows = []ImportUserRow{}
	return &job, err
}
func (s *PostgresImportJobStore) Enqueue(ctx context.Context, job *UserImportJob, items []ImportUserRow) (*UserImportJob, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Serialize submissions from one actor to make both deduplication and the
	// active-job cap correct under concurrent HTTP retries.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, job.ActorID); err != nil {
		return nil, err
	}
	existing, err := scanImportJob(tx.QueryRowContext(ctx, `SELECT `+importJobColumns+` FROM import_jobs WHERE job_kind='users' AND created_by=$1 AND request_id=$2`, job.ActorID, job.RequestID))
	if err == nil {
		if existing.ReviewToken != job.ReviewToken {
			return nil, apierror.New(409, "IMPORT_REQUEST_REUSED", "This request ID belongs to another file or set of options. Preview the file again")
		}
		return existing, tx.Commit()
	}
	if !errors.Is(err, ErrImportJobNotFound) {
		return nil, err
	}
	var active int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM import_jobs WHERE job_kind='users' AND created_by=$1 AND status IN ('previewed','running')`, job.ActorID).Scan(&active); err != nil {
		return nil, err
	}
	if active >= 3 {
		return nil, apierror.New(409, "IMPORT_QUEUE_FULL", "Wait for one of your active imports to finish before starting another")
	}
	job, err = scanImportJob(tx.QueryRowContext(ctx, `INSERT INTO import_jobs(id,filename,status,total_rows,valid_rows,created_by,job_kind,request_id,review_token,enabled,email_verified,skipped_count)
 VALUES($1,$2,'previewed',$3,$4,$5,'users',$6,$7,$8,$9,$10) RETURNING `+importJobColumns, job.ID, job.Filename, job.Total, job.Total-job.Skipped, job.ActorID, job.RequestID, job.ReviewToken, job.Enabled, job.EmailVerified, job.Skipped))
	if err != nil {
		return nil, err
	}
	statement, err := tx.PrepareContext(ctx, pq.CopyIn("import_job_items", "id", "job_id", "row_number", "username", "email", "first_name", "last_name", "status", "error_msg", "enabled"))
	if err != nil {
		return nil, err
	}
	defer statement.Close()
	for _, row := range items {
		if _, err = statement.ExecContext(ctx, uuid.New(), job.ID, row.Row, row.Username, row.Email, row.FirstName, row.LastName, row.Status, row.Message, job.Enabled); err != nil {
			return nil, err
		}
	}
	if _, err = statement.ExecContext(ctx); err != nil {
		return nil, err
	}
	if err = statement.Close(); err != nil {
		return nil, err
	}
	return job, tx.Commit()
}
func (s *PostgresImportJobStore) Get(ctx context.Context, actor, id string, offset, limit int) (*UserImportJob, error) {
	job, err := scanImportJob(s.DB.QueryRowContext(ctx, `SELECT `+importJobColumns+` FROM import_jobs WHERE id=$1 AND created_by=$2 AND job_kind='users'`, id, actor))
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT row_number,COALESCE(username,''),COALESCE(email,''),COALESCE(first_name,''),COALESCE(last_name,''),status,COALESCE(error_msg,''),user_id FROM import_job_items WHERE job_id=$1 ORDER BY row_number LIMIT $2 OFFSET $3`, id, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var row ImportUserRow
		if err = rows.Scan(&row.Row, &row.Username, &row.Email, &row.FirstName, &row.LastName, &row.Status, &row.Message, &row.UserID); err != nil {
			return nil, err
		}
		job.Rows = append(job.Rows, row)
	}
	return job, rows.Err()
}
func (s *PostgresImportJobStore) List(ctx context.Context, actor string) ([]UserImportJob, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+importJobColumns+` FROM import_jobs WHERE created_by=$1 AND job_kind='users' ORDER BY created_at DESC LIMIT 20`, actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []UserImportJob{}
	for rows.Next() {
		job, err := scanImportJob(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *job)
	}
	return result, rows.Err()
}
func (s *PostgresImportJobStore) Claim(ctx context.Context, owner string) (*UserImportJob, error) {
	return scanImportJob(s.DB.QueryRowContext(ctx, `UPDATE import_jobs SET status='running',lease_owner=$1,lease_until=now()+interval '90 seconds',updated_at=now()
 WHERE id=(SELECT id FROM import_jobs WHERE job_kind='users' AND (status='previewed' OR (status='running' AND lease_until<now())) ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1) RETURNING `+importJobColumns, owner))
}
func importLeaseResult(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrImportLeaseLost
	}
	return nil
}
func (s *PostgresImportJobStore) Renew(ctx context.Context, id, owner string) error {
	return importLeaseResult(s.DB.ExecContext(ctx, `UPDATE import_jobs SET lease_until=now()+interval '90 seconds' WHERE id=$1 AND lease_owner=$2 AND status='running' AND lease_until>now()`, id, owner))
}
func countedImportStatus(status string) (created, skipped, failed int) {
	switch status {
	case "created":
		created = 1
	case "invalid", "duplicate", "exists":
		skipped = 1
	case "failed", "not_processed":
		failed = 1
	}
	return
}
func (s *PostgresImportJobStore) SaveRow(ctx context.Context, id, owner string, row ImportUserRow) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked string
	err = tx.QueryRowContext(ctx, `SELECT id::text FROM import_jobs WHERE id=$1 AND lease_owner=$2 AND status='running' AND lease_until>now() FOR UPDATE`, id, owner).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrImportLeaseLost
	}
	if err != nil {
		return err
	}
	var previous string
	if err = tx.QueryRowContext(ctx, `SELECT status FROM import_job_items WHERE job_id=$1 AND row_number=$2 FOR UPDATE`, id, row.Row).Scan(&previous); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE import_job_items SET status=$3,error_msg=$4,user_id=$5 WHERE job_id=$1 AND row_number=$2`, id, row.Row, row.Status, row.Message, row.UserID); err != nil {
		return err
	}
	c, k, f := countedImportStatus(row.Status)
	oldC, oldK, oldF := countedImportStatus(previous)
	if _, err = tx.ExecContext(ctx, `UPDATE import_jobs SET success_count=success_count+$2,skipped_count=skipped_count+$3,failure_count=failure_count+$4,updated_at=now() WHERE id=$1`, id, c-oldC, k-oldK, f-oldF); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *PostgresImportJobStore) Finish(ctx context.Context, id, owner, status, message string) error {
	if status != "completed" && status != "failed" {
		return fmt.Errorf("invalid terminal import status")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE import_jobs SET status=$3::import_job_status,error_message=$4,lease_owner=NULL,lease_until=NULL,updated_at=now() WHERE id=$1 AND lease_owner=$2 AND status='running' AND lease_until>now()`, id, owner, status, message)
	if err = importLeaseResult(result, err); err != nil {
		return err
	}
	if status == "failed" {
		if _, err = tx.ExecContext(ctx, `WITH unfinished AS (UPDATE import_job_items SET status='not_processed',error_msg='Import stopped. Retry failed rows after reviewing the job error.' WHERE job_id=$1 AND status IN ('ready','processing') RETURNING id) UPDATE import_jobs SET failure_count=failure_count+(SELECT count(*) FROM unfinished) WHERE id=$1`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
