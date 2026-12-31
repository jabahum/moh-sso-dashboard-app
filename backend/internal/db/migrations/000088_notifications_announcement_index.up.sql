-- Deleting an announcement withdraws its queued email and SMS, found through
-- the announcement_id in their notification's metadata.
CREATE INDEX IF NOT EXISTS idx_notifications_announcement_id
ON notifications ((metadata->>'announcement_id'))
WHERE metadata ? 'announcement_id';
