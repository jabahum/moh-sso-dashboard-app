DROP TABLE IF EXISTS email_attachment_blobs;
DROP INDEX IF EXISTS idx_announcements_notifications_due;
ALTER TABLE announcements DROP COLUMN IF EXISTS email_attachments_excluded;
ALTER TABLE announcements DROP COLUMN IF EXISTS notifications_due_at;
