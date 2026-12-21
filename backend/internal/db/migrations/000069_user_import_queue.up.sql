-- Durable user imports share the existing import-job tables. Legacy jobs are
-- deliberately excluded from the new worker's claims.
ALTER TABLE import_jobs
  ADD COLUMN job_kind TEXT NOT NULL DEFAULT 'legacy',
  ADD COLUMN request_id UUID,
  ADD COLUMN review_token TEXT NOT NULL DEFAULT '',
  ADD COLUMN enabled BOOLEAN NOT NULL DEFAULT TRUE,
  ADD COLUMN email_verified BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN skipped_count INTEGER NOT NULL DEFAULT 0,
  ADD COLUMN lease_owner UUID,
  ADD COLUMN lease_until TIMESTAMPTZ,
  ADD COLUMN error_message TEXT NOT NULL DEFAULT '';
ALTER TABLE import_job_items ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX import_jobs_user_request ON import_jobs(created_by, request_id) WHERE job_kind='users';
CREATE INDEX import_jobs_user_queue ON import_jobs(status, lease_until, created_at) WHERE job_kind='users';
CREATE UNIQUE INDEX import_job_items_line ON import_job_items(job_id, row_number);
