-- Save the user's email with their notification preferences, so an email
-- addressed to someone who switched email off can be skipped.
ALTER TABLE notification_preferences
    ADD COLUMN IF NOT EXISTS email TEXT;

CREATE INDEX IF NOT EXISTS idx_notification_preferences_email_disabled
    ON notification_preferences (lower(email))
    WHERE email_enabled = FALSE;
