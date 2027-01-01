package announcements

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestNormalizeAnnouncementLink(t *testing.T) {
	for raw, want := range map[string]string{
		"":                         "",
		"  https://who.int/news  ": "https://who.int/news",
		"http://health.go.ug":      "http://health.go.ug",
		"www.who.int":              "https://www.who.int",
		"who.int/page?x=1":         "https://who.int/page?x=1",
		"www.who.int:8443/a":       "https://www.who.int:8443/a",
		"mailto:help@health.go.ug": "mailto:help@health.go.ug",
		"/apps/home":               "/apps/home",
		"HTTPS://WHO.INT":          "HTTPS://WHO.INT",
	} {
		got, err := NormalizeAnnouncementLink(raw)
		if err != nil || got != want {
			t.Fatalf("%q: got %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{
		"javascript:alert(1)", "JavaScript:alert(1)", " javascript:alert(1)", "java\tscript:alert(1)",
		"data:text/html,<script>alert(1)</script>", "vbscript:msgbox", "file:///etc/passwd",
		"//evil.example", "/\\evil.example", "https:evil.example", "https://", "https://user:pw@evil.example",
		"mailto:", "localhost:3000", "not a link", "ftp://files.example", "https://who.int/\nx",
		"https://" + strings.Repeat("a", 2100) + ".org",
	} {
		if got, err := NormalizeAnnouncementLink(raw); !errors.Is(err, ErrInvalidAnnouncementLink) {
			t.Fatalf("%q should be rejected, got %q, %v", raw, got, err)
		}
	}
}

func TestUnsafeStoredLinksAreNotShown(t *testing.T) {
	item := Announcement{ID: uuid.New(), LinkUrl: sql.NullString{String: "javascript:alert(1)", Valid: true}}
	if res := toAnnouncementResponse(item); res.LinkURL != nil {
		t.Fatalf("unsafe stored link returned: %v", *res.LinkURL)
	}
	s := &Service{settings: &Settings{FrontendBaseURL: "https://portal.example"}}
	if got := s.announcementRelatedLinkURL(item); got != "" {
		t.Fatalf("unsafe stored link in email: %q", got)
	}
	item.LinkUrl.String = "www.who.int"
	if res := toAnnouncementResponse(item); res.LinkURL == nil || *res.LinkURL != "https://www.who.int" {
		t.Fatalf("scheme-less stored link: %v", res.LinkURL)
	}
}

func TestCreateRejectsUnsafeLink(t *testing.T) {
	m, err := NewModule(httpDependencies())
	if err != nil {
		t.Fatal(err)
	}
	body := `{"title":"T","message":"M","level":"INFO","audience_type":"ALL_USERS","link_url":"javascript:alert(1)"}`
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/admin/announcements", strings.NewReader(body)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
}

type uploadRepo struct {
	Repository
	created []CreateAnnouncementAttachmentParams
}

func (r *uploadRepo) GetByID(_ context.Context, id uuid.UUID) (Announcement, error) {
	return Announcement{ID: id}, nil
}
func (r *uploadRepo) CountAttachments(context.Context, uuid.UUID) (int64, error) { return 0, nil }
func (r *uploadRepo) CreateAttachment(_ context.Context, p CreateAnnouncementAttachmentParams) (AnnouncementAttachment, error) {
	r.created = append(r.created, p)
	return AnnouncementAttachment{ID: p.ID, FileName: p.FileName, ContentType: p.ContentType}, nil
}

type recordingStorage struct {
	AttachmentStorage
	types []string
}

func (s *recordingStorage) Upload(_ context.Context, _ string, _ io.Reader, _ int64, contentType string) error {
	s.types = append(s.types, contentType)
	return nil
}

func TestAttachmentTypeComesFromFileName(t *testing.T) {
	upload := func(settings *Settings, name, claimed, content string) (*uploadRepo, *recordingStorage, error) {
		repo, storage := &uploadRepo{}, &recordingStorage{}
		s := NewServiceWithSettings(repo, ServicePorts{Storage: storage}, settings)
		_, err := s.UploadAttachment(context.Background(), uuid.New(), UploadAnnouncementAttachmentInput{
			FileName: name, ContentType: claimed, DataBase64: base64.StdEncoding.EncodeToString([]byte(content)),
		})
		return repo, storage, err
	}

	// The uploader's claimed type is ignored.
	repo, storage, err := upload(&Settings{}, "report.pdf", "text/html", "%PDF-1.4 report")
	if err != nil || storage.types[0] != "application/pdf" || repo.created[0].ContentType.String != "application/pdf" {
		t.Fatalf("pdf: %v %+v %+v", err, storage.types, repo.created)
	}

	// Without a configured allowlist, only the default types are accepted.
	for _, name := range []string{"page.html", "image.svg", "run.exe", "script.js", "noextension"} {
		if _, _, err := upload(&Settings{}, name, "", "x"); err == nil {
			t.Fatalf("%s accepted with no allowlist configured", name)
		}
	}

	// A web page renamed to an allowed type is refused.
	for _, content := range []string{"<!DOCTYPE html><script>alert(1)</script>", "<svg xmlns='http://www.w3.org/2000/svg' onload='x'/>"} {
		if _, _, err := upload(&Settings{}, "notes.txt", "text/plain", content); err == nil {
			t.Fatalf("html content accepted: %q", content)
		}
	}

	// A configured type without a known mapping is served as a download.
	settings := &Settings{}
	settings.Announcement.AllowedAttachmentTypes = "dwg"
	_, storage, err = upload(settings, "plan.dwg", "text/html", "binary")
	if err != nil || storage.types[0] != "application/octet-stream" {
		t.Fatalf("dwg: %v %+v", err, storage.types)
	}
}

func TestDownloadsAreServedSafely(t *testing.T) {
	id, file := uuid.New(), uuid.New()
	d := httpDependencies()
	// Stored before types were derived: the uploader claimed text/html.
	d.Repository = downloadRepo{item: Announcement{ID: id, Status: AnnouncementStatusPUBLISHED, AudienceType: AnnouncementAudienceTypeALLUSERS},
		file: AnnouncementAttachment{ID: file, AnnouncementID: id, FileName: "page.html", OriginalFileName: "page.html",
			ContentType: sql.NullString{String: "text/html", Valid: true}, StorageKey: "fixture"}}
	d.Ports.Storage = downloadStorage{}
	m, err := NewModule(d)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("GET", "/announcements/"+id.String()+"/attachments/"+file.String()+"/download", nil))
	if got := w.Header().Get("Content-Type"); got != "application/octet-stream" {
		t.Fatalf("content type %q", got)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("missing protective headers: %v", w.Header())
	}
}

func TestFeedCarriesNoInternalFields(t *testing.T) {
	author := uuid.New()
	item := Announcement{
		ID: uuid.New(), Title: "Clinic hours", Message: "Open", Status: AnnouncementStatusPUBLISHED,
		CreatedBy: author, UpdatedBy: uuid.NullUUID{UUID: author, Valid: true}, PublishedBy: uuid.NullUUID{UUID: author, Valid: true},
		NotifyBySms: true, SmsMessage: sql.NullString{String: "SMS-TEXT", Valid: true},
	}
	attachments := []AnnouncementAttachment{{ID: uuid.New(), AnnouncementID: item.ID, FileName: "a.pdf", OriginalFileName: "a.pdf",
		StorageProvider: "s3", StorageKey: "announcements/key", Checksum: sql.NullString{String: "CHECKSUM", Valid: true},
		UploadedBy: uuid.NullUUID{UUID: author, Valid: true}, FileSize: 3}}
	body, err := json.Marshal(toFeedAnnouncementResponse(item, attachments))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, leak := range []string{author.String(), "SMS-TEXT", "CHECKSUM", "s3", "announcements/key", "created_by",
		"sms_message", "notify_by", "storage_provider", "uploaded_by", "audience_type", "version"} {
		if strings.Contains(text, leak) {
			t.Fatalf("feed exposes %q: %s", leak, text)
		}
	}
	for _, want := range []string{"Clinic hours", "download_url", `"attachment_count":1`, "application/pdf"} {
		if !strings.Contains(text, want) {
			t.Fatalf("feed lacks %q: %s", want, text)
		}
	}
}
