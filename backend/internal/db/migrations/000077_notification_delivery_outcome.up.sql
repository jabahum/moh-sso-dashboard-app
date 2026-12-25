-- An email delivery is marked SENT once the notification worker hands it to
-- the email outbox. Whether the email then went out is the outbox email's
-- status. notification_delivery_outcome gives the status a delivery reached:
-- for a handed-off email, its outbox email's status (PENDING reads as
-- PROCESSING and RETRYING as RETRY); otherwise the delivery's own status.
CREATE OR REPLACE FUNCTION notification_delivery_outcome(p_delivery_id uuid, p_channel text, p_status text)
RETURNS text
LANGUAGE sql
STABLE
AS $$
  SELECT CASE
    WHEN p_channel = 'email' AND p_status = 'SENT' THEN COALESCE((
      SELECT CASE e.status
               WHEN 'PENDING' THEN 'PROCESSING'
               WHEN 'RETRYING' THEN 'RETRY'
               ELSE e.status
             END
      FROM email_outbox e
      WHERE e.metadata ? 'delivery_id'
        AND e.metadata->>'delivery_id' = p_delivery_id::text
      ORDER BY e.created_at DESC
      LIMIT 1
    ), p_status)
    ELSE p_status
  END
$$;
