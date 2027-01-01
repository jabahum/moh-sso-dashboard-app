-- name: PutEmailAttachmentBlob :exec
-- Storing a file that is already stored marks it as just stored, so the
-- clean-up below cannot remove it before the email that refers to it is
-- saved.
INSERT INTO email_attachment_blobs (id, data, size_bytes)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE SET created_at = now();

-- name: GetEmailAttachmentBlob :one
SELECT data FROM email_attachment_blobs WHERE id = $1;

-- name: DeleteUnreferencedEmailAttachmentBlobs :execrows
-- Deletes up to batch_size stored files that were stored before stored_before
-- and that nothing refers to any more. A file is referred to by blob_id from
-- the attachments of an email outbox row or of a notification delivery's
-- payload; these are the only places the portal writes a blob_id.
WITH referenced AS (
  SELECT a.value->>'blob_id' AS blob_id
  FROM email_outbox e
  CROSS JOIN LATERAL jsonb_array_elements(
    CASE WHEN jsonb_typeof(e.attachments) = 'array' THEN e.attachments ELSE '[]'::jsonb END
  ) AS a(value)
  UNION
  SELECT a.value->>'blob_id' AS blob_id
  FROM notification_deliveries d
  CROSS JOIN LATERAL jsonb_array_elements(
    CASE WHEN jsonb_typeof(d.payload->'attachments') = 'array' THEN d.payload->'attachments' ELSE '[]'::jsonb END
  ) AS a(value)
)
DELETE FROM email_attachment_blobs
WHERE id IN (
  SELECT b.id
  FROM email_attachment_blobs b
  WHERE b.created_at < sqlc.arg(stored_before)
    AND NOT EXISTS (SELECT 1 FROM referenced r WHERE r.blob_id = b.id)
  LIMIT sqlc.arg(batch_size)
);
