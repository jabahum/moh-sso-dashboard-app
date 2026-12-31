-- Announcement email and SMS are sent by a background sender, not by the
-- request that publishes. Publishing sets notifications_due_at; the sender
-- claims a due announcement by moving the time forward (a lease, so two
-- replicas never send the same one and a failed send is retried later) and
-- clears it once the notifications are queued. Edits to a live announcement
-- never set it, and existing rows start with nothing due.
ALTER TABLE announcements
ADD COLUMN IF NOT EXISTS notifications_due_at TIMESTAMPTZ NULL;

CREATE INDEX IF NOT EXISTS idx_announcements_notifications_due
ON announcements (notifications_due_at)
WHERE notifications_due_at IS NOT NULL;

-- Set when a publish request asked for the announcement's attachments to be
-- left out of its email.
ALTER TABLE announcements
ADD COLUMN IF NOT EXISTS email_attachments_excluded BOOLEAN NOT NULL DEFAULT FALSE;

-- Email attachment files, stored once by content (id = SHA-256 of data).
-- Notification deliveries and email outbox rows refer to them by id instead
-- of each carrying its own base64 copy.
CREATE TABLE IF NOT EXISTS email_attachment_blobs (
    id TEXT PRIMARY KEY,
    data BYTEA NOT NULL,
    size_bytes BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
