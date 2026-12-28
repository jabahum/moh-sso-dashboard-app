-- Event signing secrets are no longer stored: each is derived from
-- PLATFORM_EVENT_SIGNING_KEY and secret_salt. Stored secrets are dropped, so a
-- subscription made before this signs with a new secret until the application
-- rotates it (PUT /platform/events/subscription with rotateSecret).
ALTER TABLE ihp_application_event_subscriptions ADD COLUMN IF NOT EXISTS secret_salt TEXT;
UPDATE ihp_application_event_subscriptions
SET secret_salt = replace(gen_random_uuid()::text, '-', '')
WHERE secret_salt IS NULL;
ALTER TABLE ihp_application_event_subscriptions ALTER COLUMN secret_salt SET NOT NULL;
ALTER TABLE ihp_application_event_subscriptions DROP COLUMN IF EXISTS secret;

-- Announcements already sent as announcement.published. Those published
-- before this migration are marked sent, so none is replayed.
CREATE TABLE IF NOT EXISTS ihp_announcement_event_log (
    announcement_id UUID PRIMARY KEY REFERENCES announcements(id) ON DELETE CASCADE,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO ihp_announcement_event_log (announcement_id)
SELECT id FROM announcements WHERE status = 'PUBLISHED'
ON CONFLICT DO NOTHING;
