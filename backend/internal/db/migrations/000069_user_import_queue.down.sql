DROP INDEX IF EXISTS import_job_items_line;
DROP INDEX IF EXISTS import_jobs_user_queue;
DROP INDEX IF EXISTS import_jobs_user_request;
ALTER TABLE import_job_items DROP COLUMN user_id;
ALTER TABLE import_jobs DROP COLUMN job_kind, DROP COLUMN request_id, DROP COLUMN review_token,
  DROP COLUMN enabled, DROP COLUMN email_verified, DROP COLUMN skipped_count,
  DROP COLUMN lease_owner, DROP COLUMN lease_until, DROP COLUMN error_message;
