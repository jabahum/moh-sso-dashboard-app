-- Announcement email and SMS are sent by a background sender, not by the
-- request that publishes. The sender leases an announcement while it sends,
-- so two replicas never send the same one and a failed send is retried once
-- the lease runs out.
ALTER TABLE announcements
ADD COLUMN IF NOT EXISTS notification_lease_until TIMESTAMPTZ NULL;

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
