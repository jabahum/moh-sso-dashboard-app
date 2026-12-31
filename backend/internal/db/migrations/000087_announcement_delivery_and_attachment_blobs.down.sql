DROP TABLE IF EXISTS email_attachment_blobs;
ALTER TABLE announcements DROP COLUMN IF EXISTS email_attachments_excluded;
ALTER TABLE announcements DROP COLUMN IF EXISTS notification_lease_until;
