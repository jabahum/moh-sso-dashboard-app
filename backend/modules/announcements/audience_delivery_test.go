package announcements

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
)

// audienceRepo stores what delivery and delete need.
type audienceRepo struct {
	Repository
	item   Announcement
	phones map[uuid.UUID]string
	// unverified lists people whose number is not verified.
	unverified map[uuid.UUID]struct{}
	health     []AnnouncementHealthContextAudience
	deleted    int
	notFound   bool
}

func (r *audienceRepo) GetByID(context.Context, uuid.UUID) (Announcement, error) {
	if r.notFound {
		return Announcement{}, sql.ErrNoRows
	}
	return r.item, nil
}
func (r *audienceRepo) SoftDelete(context.Context, uuid.UUID, uuid.UUID) error {
	r.deleted++
	return nil
}
func (r *audienceRepo) SaveAudienceSnapshot(context.Context, uuid.UUID, string, []string) error {
	return nil
}
func (r *audienceRepo) ListHealthContextAudience(context.Context, uuid.UUID) ([]AnnouncementHealthContextAudience, error) {
	return r.health, nil
}
func (r *audienceRepo) ListSMSRecipientsForUsers(_ context.Context, ids []uuid.UUID) ([]AnnouncementSMSRecipient, error) {
	var out []AnnouncementSMSRecipient
	for _, id := range ids {
		if phone, ok := r.phones[id]; ok {
			_, unverified := r.unverified[id]
			out = append(out, AnnouncementSMSRecipient{ID: id, PhoneNumber: phone, PhoneVerified: !unverified})
		}
	}
	return out, nil
}
func (r *audienceRepo) CompleteNotifications(context.Context, uuid.UUID, bool, bool) (Announcement, error) {
	return r.item, nil
}

type usersByRole struct {
	UserDirectory
	all    []AudienceUser
	byRole map[string][]AudienceUser
	asked  []string
}

func (u *usersByRole) ListUsers(context.Context) ([]AudienceUser, error) { return u.all, nil }
func (u *usersByRole) GetUsersByRealmRole(_ context.Context, role string) ([]AudienceUser, error) {
	u.asked = append(u.asked, role)
	return u.byRole[role], nil
}

func channelRecipients(items []Notification, channel NotificationChannel, key string) []string {
	var out []string
	for _, item := range items {
		for _, delivery := range item.Deliveries {
			if delivery.Channel == channel {
				out = append(out, delivery.Recipient[key].(string))
			}
		}
	}
	slices.Sort(out)
	return out
}

// SMS reaches the audience's people, not its email addresses: someone with a
// phone and no email gets it, two people sharing an email each get it, and
// one phone number gets one message.
func TestSMSReachesPeopleNotEmailAddresses(t *testing.T) {
	phoneOnly, sharedA, sharedB, samePhone := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	users := &usersByRole{all: []AudienceUser{
		{ID: phoneOnly.String(), Enabled: true},
		{ID: sharedA.String(), Enabled: true, Email: "ward@example.org"},
		{ID: sharedB.String(), Enabled: true, Email: "Ward@example.org"},
		{ID: samePhone.String(), Enabled: true, Email: "other@example.org"},
	}}
	repo := &audienceRepo{
		item: Announcement{ID: uuid.New(), Title: "Outage", Status: AnnouncementStatusPUBLISHED,
			AudienceType: AnnouncementAudienceTypeALLUSERS, NotifyByEmail: true, NotifyBySms: true},
		phones: map[uuid.UUID]string{phoneOnly: "+256700000001", sharedA: "+256700000002", sharedB: "+256700000003", samePhone: "+256 700 000 003"},
	}
	publisher := &recordingPublisher{}
	settings := &Settings{}
	settings.SMS.Enabled = true
	core := NewServiceWithSettings(repo, ServicePorts{Users: users, Notifications: publisher}, settings)

	if _, err := core.notifyAnnouncementPublished(context.Background(), repo.item, uuid.New(), AnnouncementEmailOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := channelRecipients(publisher.items, NotificationChannelSMS, "phone"); !slices.Equal(got, []string{"+256700000001", "+256700000002", "+256700000003"}) {
		t.Fatalf("sms phones = %v", got)
	}
	if got := channelRecipients(publisher.items, NotificationChannelEmail, "email"); len(got) != 2 {
		t.Fatalf("expected one email per address, got %v", got)
	}
}

// "Admins only" reaches admin and super_admin by email, as in the feed, and
// role names are looked up once whatever their capitalisation.
func TestAdminsOnlyEmailMatchesTheFeed(t *testing.T) {
	admin, super := uuid.New(), uuid.New()
	users := &usersByRole{byRole: map[string][]AudienceUser{
		"admin":       {{ID: admin.String(), Enabled: true, Email: "admin@example.org"}},
		"super_admin": {{ID: super.String(), Enabled: true, Email: "super@example.org"}},
	}}
	repo := &audienceRepo{item: Announcement{ID: uuid.New(), AudienceType: AnnouncementAudienceTypeADMINSONLY}}
	core := NewServiceWithSettings(repo, ServicePorts{Users: users}, nil)
	recipients, err := core.resolveAnnouncementEmailRecipients(context.Background(), repo.item)
	if err != nil || len(recipients) != 2 {
		t.Fatalf("admins-only email reached %d: %v", len(recipients), err)
	}
	for _, actor := range []Actor{{RealmRoles: []string{"admin"}}, {RealmRoles: []string{"super_admin"}}} {
		if !actorIsAdmin(actor) {
			t.Fatalf("feed does not show admins-only to %v", actor.RealmRoles)
		}
	}
}

type perNodeHealth struct {
	HealthAudience
	calls map[bool][]uuid.UUID
}

func (h *perNodeHealth) ListAudienceUserIDs(_ context.Context, ids []uuid.UUID, descendants bool) ([]string, error) {
	if h.calls == nil {
		h.calls = map[bool][]uuid.UUID{}
	}
	h.calls[descendants] = append(h.calls[descendants], ids...)
	return nil, nil
}

// One health node with descendants does not widen the others.
func TestHealthAudienceExpandsEachNodeWithItsOwnSetting(t *testing.T) {
	wide, narrow := uuid.New(), uuid.New()
	health := &perNodeHealth{}
	repo := &audienceRepo{
		item:   Announcement{ID: uuid.New(), AudienceType: AnnouncementAudienceTypeSPECIFICHEALTHCONTEXTS},
		health: []AnnouncementHealthContextAudience{{ContextNodeID: wide, IncludeDescendants: true}, {ContextNodeID: narrow}},
	}
	core := NewServiceWithSettings(repo, ServicePorts{Users: &usersByRole{}, HealthContexts: health}, nil)
	if _, err := core.resolveAnnouncementAudience(context.Background(), repo.item); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(health.calls[true], []uuid.UUID{wide}) || !slices.Equal(health.calls[false], []uuid.UUID{narrow}) {
		t.Fatalf("expansion = %v", health.calls)
	}
}

func TestDeleteRecallsQueuedNotifications(t *testing.T) {
	id := uuid.New()
	repo := &audienceRepo{item: Announcement{ID: id, Title: "Mistake"}}
	var recalledFor uuid.UUID
	recall := NotificationRecallFunc(func(_ context.Context, announcementID uuid.UUID) (int, error) {
		recalledFor = announcementID
		return 40, nil
	})
	core := NewServiceWithSettings(repo, ServicePorts{NotificationRecall: recall}, nil)

	recalled, err := core.DeleteAnnouncement(context.Background(), id, uuid.New())
	if err != nil || recalled != 40 || recalledFor != id || repo.deleted != 1 {
		t.Fatalf("recalled=%d for=%s deleted=%d err=%v", recalled, recalledFor, repo.deleted, err)
	}

	// A failed recall is reported; the announcement is still deleted.
	failing := NotificationRecallFunc(func(context.Context, uuid.UUID) (int, error) { return 0, errors.New("db down") })
	core = NewServiceWithSettings(repo, ServicePorts{NotificationRecall: failing}, nil)
	if _, err := core.DeleteAnnouncement(context.Background(), id, uuid.New()); !errors.Is(err, ErrNotificationRecallFailed) || repo.deleted != 2 {
		t.Fatalf("recall failure: %v deleted=%d", err, repo.deleted)
	}

	// Deleting an announcement that does not exist is not a success.
	repo.notFound = true
	if _, err := core.DeleteAnnouncement(context.Background(), id, uuid.New()); !errors.Is(err, ErrAnnouncementNotFound) || repo.deleted != 2 {
		t.Fatalf("unknown id: %v deleted=%d", err, repo.deleted)
	}
}

// With RequireVerifiedPhone, unverified numbers get no SMS (their owners
// still get the email); without it, every saved number does.
func TestSMSToUnverifiedPhonesFollowsTheSetting(t *testing.T) {
	verified, unverified := uuid.New(), uuid.New()
	for _, require := range []bool{true, false} {
		users := &usersByRole{all: []AudienceUser{
			{ID: verified.String(), Enabled: true, Email: "a@example.org"},
			{ID: unverified.String(), Enabled: true, Email: "b@example.org"},
		}}
		repo := &audienceRepo{
			item: Announcement{ID: uuid.New(), Title: "Outage", Status: AnnouncementStatusPUBLISHED,
				AudienceType: AnnouncementAudienceTypeALLUSERS, NotifyByEmail: true, NotifyBySms: true},
			phones:     map[uuid.UUID]string{verified: "+256700000001", unverified: "+256700000002"},
			unverified: map[uuid.UUID]struct{}{unverified: {}},
		}
		publisher := &recordingPublisher{}
		settings := &Settings{}
		settings.SMS.Enabled = true
		settings.SMS.RequireVerifiedPhone = require
		core := NewServiceWithSettings(repo, ServicePorts{Users: users, Notifications: publisher}, settings)
		if _, err := core.notifyAnnouncementPublished(context.Background(), repo.item, uuid.New(), AnnouncementEmailOptions{}); err != nil {
			t.Fatal(err)
		}
		want := []string{"+256700000001", "+256700000002"}
		if require {
			want = want[:1]
		}
		if got := channelRecipients(publisher.items, NotificationChannelSMS, "phone"); !slices.Equal(got, want) {
			t.Fatalf("require=%v: sms phones = %v", require, got)
		}
		if got := channelRecipients(publisher.items, NotificationChannelEmail, "email"); len(got) != 2 {
			t.Fatalf("require=%v: email = %v", require, got)
		}
	}
}
