-- Return only the rows the up migration changed to their pending state.
UPDATE notification_deliveries
SET
    status = 'PENDING',
    sent_at = NULL,
    provider = NULL,
    provider_status = NULL,
    updated_at = now()
WHERE channel = 'in_app'
  AND provider_status = 'BACKFILLED';
