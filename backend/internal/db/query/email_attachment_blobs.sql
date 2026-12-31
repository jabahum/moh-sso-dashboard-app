-- name: PutEmailAttachmentBlob :exec
INSERT INTO email_attachment_blobs (id, data, size_bytes)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO NOTHING;

-- name: GetEmailAttachmentBlob :one
SELECT data FROM email_attachment_blobs WHERE id = $1;
