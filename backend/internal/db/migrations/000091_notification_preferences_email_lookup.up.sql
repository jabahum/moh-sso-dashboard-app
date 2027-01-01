-- Sending a notification reads the email and quiet-hours settings of every
-- address it emails in one query (lower(email) = ANY(...)). The index from
-- 000071 covers only people who switched email off, so this one covers all.
CREATE INDEX IF NOT EXISTS idx_notification_preferences_lower_email
    ON notification_preferences (lower(email));

-- No query reads notifications by (target_role, read) any more: each
-- person's read state is in notification_user_states (000073).
DROP INDEX IF EXISTS idx_notifications_unread;
