package email

import (
	"testing"

	"github.com/moh-sso-dashboard/internal/model"
)

// A file the portal stored is accepted by reference; its type is still
// checked, and a reference alongside bytes is dropped in favour of the bytes.
func TestNormalizeAcceptsStoredFileReferences(t *testing.T) {
	got, err := NormalizeAttachments(nil, []model.Attachment{{FileName: "notice.pdf", BlobID: "abc"}})
	if err != nil || len(got) != 1 || got[0].BlobID != "abc" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := NormalizeAttachments(nil, []model.Attachment{{FileName: "run.exe", BlobID: "abc"}}); err == nil {
		t.Fatal("a stored file of a type that is not allowed must be refused")
	}
	got, err = NormalizeAttachments(nil, []model.Attachment{{FileName: "notice.pdf", BlobID: "abc", DataBase64: "JVBERi0xLjQK"}})
	if err != nil || got[0].BlobID != "" || len(got[0].Data) == 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := LoadAttachmentBlobs(t.Context(), nil, []model.Attachment{{FileName: "notice.pdf", BlobID: "abc"}}); err == nil {
		t.Fatal("a reference with no store to read it must fail")
	}
}
