DROP INDEX IF EXISTS idx_notification_preferences_email_disabled;

ALTER TABLE notification_preferences
    DROP COLUMN IF EXISTS email;
