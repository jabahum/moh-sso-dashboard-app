DROP TABLE IF EXISTS ihp_application_audit_events;
DROP INDEX IF EXISTS idx_audit_logs_source_created;
ALTER TABLE audit_logs DROP COLUMN IF EXISTS source_client_id;
