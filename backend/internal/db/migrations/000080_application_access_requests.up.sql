-- Access requests a connected application files for a person, from inside the
-- application: the application and its own request ID, so it can file the same
-- request again safely and check what was decided.
ALTER TABLE ihp_access_requests ADD COLUMN IF NOT EXISTS source_client_id TEXT;
ALTER TABLE ihp_access_requests ADD COLUMN IF NOT EXISTS source_request_id TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS ihp_access_requests_source_idx
    ON ihp_access_requests (source_client_id, source_request_id)
    WHERE source_request_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ihp_access_requests_source_recent_idx
    ON ihp_access_requests (source_client_id, created_at DESC)
    WHERE source_client_id IS NOT NULL;
