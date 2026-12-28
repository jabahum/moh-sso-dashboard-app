DROP INDEX IF EXISTS ihp_access_requests_source_recent_idx;
DROP INDEX IF EXISTS ihp_access_requests_source_idx;
ALTER TABLE ihp_access_requests DROP COLUMN IF EXISTS source_request_id;
ALTER TABLE ihp_access_requests DROP COLUMN IF EXISTS source_client_id;
