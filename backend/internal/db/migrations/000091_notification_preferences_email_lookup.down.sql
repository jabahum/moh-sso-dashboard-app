CREATE INDEX IF NOT EXISTS idx_notifications_unread
    ON notifications (target_role, read);

DROP INDEX IF EXISTS idx_notification_preferences_lower_email;
