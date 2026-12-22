DROP TABLE IF EXISTS notification_user_states;
DROP INDEX IF EXISTS idx_notifications_audience_created_at;
ALTER TABLE notifications DROP COLUMN IF EXISTS audience;
