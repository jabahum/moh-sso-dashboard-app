package announcements

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

type markingRepo struct {
	Repository
	item        Announcement
	published   int
	snapshots   int
	due         bool
	completed   int
	emailQueued bool
}

func (r *markingRepo) GetByID(context.Context, uuid.UUID) (Announcement, error) {
	return r.item, nil
}
func (r *markingRepo) PublishNow(context.Context, uuid.UUID, uuid.UUID) (Announcement, error) {
	r.published++
	r.due = true
	r.item.Status = AnnouncementStatusPUBLISHED
	return r.item, nil
}
func (r *markingRepo) SaveAudienceSnapshot(context.Context, uuid.UUID, string, []string) error {
	r.snapshots++
	return nil
}
func (r *markingRepo) SetEmailAttachmentsExcluded(context.Context, uuid.UUID, bool) error {
	return nil
}
func (r *markingRepo) ClaimDueNotifications(context.Context, int32, time.Duration) ([]DueNotification, error) {
	if !r.due {
		return nil, nil
	}
	return []DueNotification{{ID: r.item.ID}}, nil
}
func (r *markingRepo) CompleteNotifications(_ context.Context, _ uuid.UUID, emailQueued, _ bool) (Announcement, error) {
	r.completed++
	r.due = false
	r.emailQueued = emailQueued
	r.item.EmailNotificationSentAt.Valid = emailQueued
	return r.item, nil
}

type oneUser struct{ UserDirectory }

func (oneUser) ListUsers(context.Context) ([]AudienceUser, error) {
	return []AudienceUser{{ID: uuid.NewString(), Username: "nurse", Email: "nurse@example.invalid", Enabled: true}}, nil
}

type failingPublisher struct{ calls int }

func (p *failingPublisher) Publish(context.Context, Notification) error {
	p.calls++
	return errors.New("notification service down")
}

type deliveryRecorder struct{ items []Notification }

func (p *deliveryRecorder) Publish(_ context.Context, item Notification) error {
	p.items = append(p.items, item)
	return nil
}

type rejectingNormalizer struct{}

func (rejectingNormalizer) NormalizeAttachments([]Attachment) ([]Attachment, error) {
	return nil, errors.New("attachment type not allowed")
}

func emailAnnouncement() Announcement {
	return Announcement{ID: uuid.New(), Title: "Outage", Status: AnnouncementStatusDRAFT,
		AudienceType: AnnouncementAudienceTypeALLUSERS, NotifyByEmail: true}
}

func TestEmailMarkedOnlyAfterPublisherAcceptsIt(t *testing.T) {
	repo := &markingRepo{item: emailAnnouncement()}
	publisher := &failingPublisher{}
	core := NewServiceWithSettings(repo, ServicePorts{Users: oneUser{}, Notifications: publisher}, nil)

	if _, err := core.PublishAnnouncementNow(context.Background(), repo.item.ID, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, err := core.SendDueNotifications(context.Background(), 10); err == nil {
		t.Fatal("a publisher failure must be returned so the send is retried")
	}
	if publisher.calls != 1 || repo.completed != 0 {
		t.Fatalf("email recorded as sent although it was never handed off: calls=%d completed=%d", publisher.calls, repo.completed)
	}

	// The claim was not completed, so the next run sends and records it.
	ok := &deliveryRecorder{}
	core = NewServiceWithSettings(repo, ServicePorts{Users: oneUser{}, Notifications: ok}, nil)
	if _, err := core.SendDueNotifications(context.Background(), 10); err != nil {
		t.Fatal(err)
	}
	if len(ok.items) != 1 || repo.completed != 1 || !repo.emailQueued {
		t.Fatalf("retry did not resend: notifications=%d completed=%d", len(ok.items), repo.completed)
	}
	hasEmail := false
	for _, delivery := range ok.items[0].Deliveries {
		hasEmail = hasEmail || delivery.Channel == NotificationChannelEmail
	}
	if !hasEmail {
		t.Fatal("retry notification carried no email delivery")
	}

	// Once completed, nothing is due and nothing is sent again.
	if _, err := core.SendDueNotifications(context.Background(), 10); err != nil || len(ok.items) != 1 {
		t.Fatalf("sent twice: %d %v", len(ok.items), err)
	}
}
