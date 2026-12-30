package users

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

type PostgresAccountRequestStore struct{ DB *sql.DB }

const accountRequestColumns = `id::text, first_name, last_name, email, phone_number, job_title,
 district, organisation_category, organisation, applications, status, decision_note,
 reviewed_by, reviewed_at, user_id, created_at, updated_at`

func scanAccountRequest(scanner interface{ Scan(...any) error }) (*AccountRequest, error) {
	var request AccountRequest
	var reviewedAt sql.NullTime
	err := scanner.Scan(&request.ID, &request.FirstName, &request.LastName, &request.Email,
		&request.PhoneNumber, &request.JobTitle, &request.District, &request.OrganisationCategory,
		&request.Organisation, pq.Array(&request.Applications), &request.Status, &request.DecisionNote,
		&request.ReviewedBy, &reviewedAt, &request.UserID, &request.CreatedAt, &request.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAccountRequestNotFound
	}
	if err != nil {
		return nil, err
	}
	if reviewedAt.Valid {
		at := reviewedAt.Time
		request.ReviewedAt = &at
	}
	if request.Applications == nil {
		request.Applications = []string{}
	}
	return &request, nil
}

func (s *PostgresAccountRequestStore) Create(ctx context.Context, request *AccountRequest) error {
	row := s.DB.QueryRowContext(ctx, `INSERT INTO ihp_account_requests
 (first_name, last_name, email, phone_number, job_title, district, organisation_category, organisation, applications)
 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
 RETURNING `+accountRequestColumns,
		request.FirstName, request.LastName, request.Email, request.PhoneNumber, request.JobTitle,
		request.District, request.OrganisationCategory, request.Organisation, pq.Array(request.Applications))
	created, err := scanAccountRequest(row)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		return ErrAccountRequestPending
	}
	if err != nil {
		return err
	}
	*request = *created
	return nil
}

func (s *PostgresAccountRequestStore) Get(ctx context.Context, id string) (*AccountRequest, error) {
	if _, err := uuid.Parse(strings.TrimSpace(id)); err != nil {
		return nil, ErrAccountRequestNotFound
	}
	return scanAccountRequest(s.DB.QueryRowContext(ctx,
		`SELECT `+accountRequestColumns+` FROM ihp_account_requests WHERE id = $1::uuid`, id))
}

func (s *PostgresAccountRequestStore) List(ctx context.Context, status string, limit int) ([]AccountRequest, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+accountRequestColumns+` FROM ihp_account_requests
 WHERE ($1 = '' OR status = $1)
 ORDER BY CASE WHEN $1 = 'pending' THEN created_at END ASC, created_at DESC LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	requests := []AccountRequest{}
	for rows.Next() {
		request, err := scanAccountRequest(rows)
		if err != nil {
			return nil, err
		}
		requests = append(requests, *request)
	}
	return requests, rows.Err()
}

// Decide changes only a pending request, so two reviewers cannot both decide it.
func (s *PostgresAccountRequestStore) Decide(ctx context.Context, id, status, note, reviewer, userID string) (*AccountRequest, error) {
	if _, err := uuid.Parse(strings.TrimSpace(id)); err != nil {
		return nil, ErrAccountRequestNotFound
	}
	decided, err := scanAccountRequest(s.DB.QueryRowContext(ctx, `UPDATE ihp_account_requests
 SET status = $2, decision_note = $3, reviewed_by = $4, reviewed_at = now(), user_id = $5, updated_at = now()
 WHERE id = $1::uuid AND status = 'pending'
 RETURNING `+accountRequestColumns, id, status, note, reviewer, userID))
	if errors.Is(err, ErrAccountRequestNotFound) {
		if _, getErr := s.Get(ctx, id); getErr != nil {
			return nil, getErr
		}
		return nil, ErrAccountRequestDecided
	}
	return decided, err
}

func (s *PostgresAccountRequestStore) PendingSince(ctx context.Context, since time.Time, exceptID string) (int, error) {
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM ihp_account_requests
 WHERE status = 'pending' AND created_at > $1 AND id::text <> $2`, since, exceptID).Scan(&count)
	return count, err
}

func (s *PostgresAccountRequestStore) DeleteDecidedBefore(ctx context.Context, before time.Time) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM ihp_account_requests
 WHERE status <> 'pending' AND reviewed_at < $1`, before)
	return err
}

// Lock takes a session-level advisory lock on one connection kept out of the
// pool until unlock, so every portal instance sees it. A connection whose
// unlock fails is discarded, which ends its session and the lock with it.
func (s *PostgresAccountRequestStore) Lock(ctx context.Context, id string) (func(), error) {
	if _, err := uuid.Parse(strings.TrimSpace(id)); err != nil {
		return nil, ErrAccountRequestNotFound
	}
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	const key = `hashtextextended('ihp_account_request:' || $1, 0)`
	var held bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(`+key+`)`, id).Scan(&held); err != nil {
		conn.Close()
		return nil, err
	}
	if !held {
		conn.Close()
		return nil, ErrAccountRequestBusy
	}
	return func() {
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(unlockCtx, `SELECT pg_advisory_unlock(`+key+`)`, id); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		conn.Close()
	}, nil
}
