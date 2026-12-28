DROP TABLE IF EXISTS ihp_announcement_event_log;
-- Derived secrets cannot be recovered; applications must rotate after a
-- rollback.
ALTER TABLE ihp_application_event_subscriptions ADD COLUMN IF NOT EXISTS secret TEXT NOT NULL DEFAULT '';
ALTER TABLE ihp_application_event_subscriptions ALTER COLUMN secret DROP DEFAULT;
ALTER TABLE ihp_application_event_subscriptions DROP COLUMN IF EXISTS secret_salt;
