-- In-app notifications are delivered once stored (the bell reads the
-- notifications table), but no worker ever claimed in_app deliveries, so they
-- stayed PENDING. Record the existing ones as sent when they were created.
UPDATE notification_deliveries
SET
    status = 'SENT',
    sent_at = COALESCE(sent_at, created_at),
    locked_at = NULL,
    last_error = NULL,
    provider = COALESCE(provider, 'portal_inbox'),
    provider_status = 'BACKFILLED',
    updated_at = now()
WHERE channel = 'in_app'
  AND status IN ('PENDING', 'PROCESSING', 'RETRY');
