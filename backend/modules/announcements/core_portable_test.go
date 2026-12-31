package announcements

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

type portableRepository struct {
	Repository
	ctx       context.Context
	created   CreateAnnouncementParams
	id, actor uuid.UUID
	item      Announcement
	err       error
}

func (r *portableRepository) Create(ctx context.Context, params CreateAnnouncementParams) (Announcement, error) {
	r.ctx, r.created = ctx, params
	return r.item, r.err
}
func (r *portableRepository) GetByID(context.Context, uuid.UUID) (Announcement, error) {
	return r.item, r.err
}
func (r *portableRepository) PublishNow(ctx context.Context, id, actor uuid.UUID) (Announcement, error) {
	r.ctx, r.id, r.actor = ctx, id, actor
	r.item.Status = AnnouncementStatusPUBLISHED
	r.item.PublishedBy = uuid.NullUUID{UUID: actor, Valid: true}
	return r.item, r.err
}
func (r *portableRepository) SetEmailAttachmentsExcluded(context.Context, uuid.UUID, bool) error {
	return r.err
}
func (r *portableRepository) ClaimDueNotifications(context.Context, int32, time.Duration) ([]DueNotification, error) {
	return []DueNotification{{ID: r.item.ID}}, r.err
}

type portablePublisher struct {
	ctx   context.Context
	items []Notification
}

func (p *portablePublisher) Publish(ctx context.Context, item Notification) error {
	p.ctx = ctx
	p.items = append(p.items, item)
	return errors.New("best effort failure")
}

type portableNormalizer struct {
	items []Attachment
	err   error
}

func (p *portableNormalizer) NormalizeAttachments(items []Attachment) ([]Attachment, error) {
	p.items = items
	return items, p.err
}

func TestPortableCoreCreateAndPublishUseOnlyFeatureContracts(t *testing.T) {
	type contextKey struct{}
	ctx := context.WithValue(context.Background(), contextKey{}, "request")
	actor := uuid.New()
	id := uuid.New()
	repo := &portableRepository{item: Announcement{ID: id, Title: "Title", Status: AnnouncementStatusDRAFT, CreatedBy: actor}}
	publisher := &portablePublisher{}
	core := NewServiceWithSettings(repo, ServicePorts{Notifications: publisher}, nil)
	item, err := core.CreateAnnouncementFromInput(ctx, CreateAnnouncementInput{
		Title: "Title", Message: "Message", Level: "warning", Status: "draft", AudienceType: "ALL_USERS",
		CreatedBy: actor, Summary: sql.NullString{String: "unused", Valid: false},
	})
	if err != nil || item.ID != id || repo.ctx != ctx || repo.created.Level != AnnouncementLevelWARNING ||
		repo.created.Status != AnnouncementStatusDRAFT || repo.created.AudienceType != AnnouncementAudienceTypeALLUSERS ||
		repo.created.Summary.Valid || repo.created.Summary.String != "unused" {
		t.Fatalf("create contract changed: %+v %v", repo.created, err)
	}
	if _, err := core.PublishAnnouncementNow(ctx, id, actor); err != nil {
		t.Fatal(err)
	}
	// Publishing queues nothing itself; the sender queues the notice.
	if repo.id != id || repo.actor != actor || len(publisher.items) != 1 {
		t.Fatal("publish queued notifications in the request")
	}
	if _, err := core.SendDueNotifications(ctx, 1); err == nil {
		t.Fatal("a publisher failure must be returned so the send is retried")
	}
	if publisher.ctx != ctx || len(publisher.items) != 2 ||
		publisher.items[0].Type != string(AnnouncementCreated) || publisher.items[1].Type != string(AnnouncementPublished) {
		t.Fatal("lifecycle delivery contract changed")
	}
	var metadata map[string]any
	if err := json.Unmarshal(publisher.items[1].Metadata, &metadata); err != nil || metadata["announcement_id"] != id.String() || metadata["published_by"] != actor.String() {
		t.Fatalf("publication metadata changed: %s", publisher.items[1].Metadata)
	}
	cause := errors.New("persistence unavailable")
	repo.err = cause
	if _, err := core.CreateAnnouncement(ctx, CreateAnnouncementParams{}); !errors.Is(err, cause) {
		t.Fatalf("repository cause lost: %v", err)
	}
}
