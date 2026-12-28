-- Audit events that connected applications send to the platform API
-- (POST /api/v1/platform/audit-events). They are stored in audit_logs with
-- the sending application in source_client_id, so the Audit app lists them
-- next to the portal's own events. The portal sets source_client_id from the
-- caller's token, never from the request.
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS source_client_id TEXT;

CREATE INDEX IF NOT EXISTS idx_audit_logs_source_created
    ON audit_logs (source_client_id, created_at DESC)
    WHERE source_client_id IS NOT NULL;

-- One row per accepted application event: makes resending an event safe
-- (same id and content: replayed; same id, other content: refused) and
-- counts the per-application quota.
CREATE TABLE IF NOT EXISTS ihp_application_audit_events (
    application_client_id TEXT NOT NULL REFERENCES ihp_systems(client_id),
    event_id TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    audit_log_id UUID REFERENCES audit_logs(id) ON DELETE SET NULL,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (application_client_id, event_id)
);

CREATE INDEX IF NOT EXISTS idx_application_audit_events_recent
    ON ihp_application_audit_events (application_client_id, created_at DESC);
