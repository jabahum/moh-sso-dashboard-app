-- audit_logs gets a row for every API call, but only migration 000078's
-- partial index (application events) existed: the list, export, totals and
-- sign-in reports all read the whole table. These match their filters.

-- Date-range lists and exports, newest first (every audit query filters on
-- created_at); also what the retention job deletes by.
CREATE INDEX IF NOT EXISTS idx_audit_logs_created_id
    ON audit_logs (created_at DESC, id DESC);

-- Sign-in reports and the action filter.
CREATE INDEX IF NOT EXISTS idx_audit_logs_action_created
    ON audit_logs (action, created_at DESC);

-- A person's events, their last sign-in, and deleting a user (ON DELETE SET
-- NULL looks rows up by user_id).
CREATE INDEX IF NOT EXISTS idx_audit_logs_user_created
    ON audit_logs (user_id, created_at DESC)
    WHERE user_id IS NOT NULL;

-- Deleting audit rows sets this reference to NULL; without an index every
-- deleted row scans the table.
CREATE INDEX IF NOT EXISTS idx_application_audit_events_audit_log
    ON ihp_application_audit_events (audit_log_id)
    WHERE audit_log_id IS NOT NULL;
