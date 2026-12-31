package email

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	"github.com/moh-sso-dashboard/internal/model"
)

// AttachmentBlobs stores email attachment files once, by content.
type AttachmentBlobs interface {
	PutEmailAttachmentBlob(ctx context.Context, arg db.PutEmailAttachmentBlobParams) error
	GetEmailAttachmentBlob(ctx context.Context, id string) ([]byte, error)
}

// StoreAttachmentBlobs stores the bytes of each attachment that carries them
// and returns the attachments with a BlobID in place of the bytes. Identical
// files are stored once. Attachments without bytes are returned unchanged.
func StoreAttachmentBlobs(ctx context.Context, blobs AttachmentBlobs, attachments []model.Attachment) ([]model.Attachment, error) {
	if blobs == nil || len(attachments) == 0 {
		return attachments, nil
	}
	out := make([]model.Attachment, len(attachments))
	for i, attachment := range attachments {
		data := attachment.Data
		if len(data) == 0 && strings.TrimSpace(attachment.DataBase64) != "" {
			decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(attachment.DataBase64))
			if err != nil {
				return nil, fmt.Errorf("attachment %d: invalid data_base64: %w", i+1, err)
			}
			data = decoded
		}
		if len(data) == 0 {
			out[i] = attachment
			continue
		}
		sum := sha256.Sum256(data)
		id := hex.EncodeToString(sum[:])
		if err := blobs.PutEmailAttachmentBlob(ctx, db.PutEmailAttachmentBlobParams{ID: id, Data: data, SizeBytes: int64(len(data))}); err != nil {
			return nil, fmt.Errorf("store attachment %q: %w", attachment.FileName, err)
		}
		attachment.Data, attachment.DataBase64, attachment.BlobID = nil, "", id
		out[i] = attachment
	}
	return out, nil
}

// StoreDeliveryAttachments stores the attachments of every delivery, writing
// each distinct file once however many deliveries carry it.
func StoreDeliveryAttachments(ctx context.Context, blobs AttachmentBlobs, deliveries []model.NotificationDeliveryRequest) ([]model.NotificationDeliveryRequest, error) {
	if blobs == nil {
		return deliveries, nil
	}
	stored := map[string]model.Attachment{}
	out := make([]model.NotificationDeliveryRequest, len(deliveries))
	for i, delivery := range deliveries {
		if len(delivery.Attachments) > 0 {
			attachments := make([]model.Attachment, len(delivery.Attachments))
			for j, attachment := range delivery.Attachments {
				// Deliveries of one notification share the same files: store
				// each once, keyed by what identifies its bytes.
				key := attachment.FileName + "\x00" + attachment.DataBase64
				if len(attachment.Data) > 0 {
					key = attachment.FileName + "\x00" + string(attachment.Data)
				}
				if done, ok := stored[key]; ok {
					attachments[j] = done
					continue
				}
				result, err := StoreAttachmentBlobs(ctx, blobs, []model.Attachment{attachment})
				if err != nil {
					return nil, err
				}
				stored[key] = result[0]
				attachments[j] = result[0]
			}
			delivery.Attachments = attachments
		}
		out[i] = delivery
	}
	return out, nil
}

// ErrAttachmentBlobsUnavailable is returned when an attachment names a stored
// file but no store was configured to read it.
var ErrAttachmentBlobsUnavailable = errors.New("attachment refers to a stored file but no attachment store is configured")

// LoadAttachmentBlobs reads the bytes of each attachment that names a stored
// file, for sending.
func LoadAttachmentBlobs(ctx context.Context, blobs AttachmentBlobs, attachments []model.Attachment) ([]model.Attachment, error) {
	out := make([]model.Attachment, len(attachments))
	for i, attachment := range attachments {
		if attachment.BlobID != "" && len(attachment.Data) == 0 && attachment.DataBase64 == "" {
			if blobs == nil {
				return nil, ErrAttachmentBlobsUnavailable
			}
			data, err := blobs.GetEmailAttachmentBlob(ctx, attachment.BlobID)
			if err != nil {
				return nil, fmt.Errorf("load attachment %q: %w", attachment.FileName, err)
			}
			attachment.Data = data
		}
		out[i] = attachment
	}
	return out, nil
}
