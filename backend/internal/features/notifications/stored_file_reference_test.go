package notifications

import (
	"testing"

	"github.com/moh-sso-dashboard/internal/model"
)

// A caller cannot point a delivery at a file the portal stored.
func TestRequestsCannotNameStoredFiles(t *testing.T) {
	input := model.Notification{Deliveries: []model.NotificationDeliveryRequest{{
		Channel:     model.NotificationChannelEmail,
		Attachments: []model.Attachment{{FileName: "notice.pdf", BlobID: "abc"}},
	}}}
	dropStoredFileReferences(&input)
	if input.Deliveries[0].Attachments[0].BlobID != "" {
		t.Fatal("blob_id from a request must be dropped")
	}
}
