package announcements

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// A small world in which each person differs in roles, clients, groups and
// health contexts.
type agreementWorld struct {
	users   []AudienceUser
	roles   map[string][]string // user ID -> realm roles
	clients map[string][]ClientAccess
	groups  map[string][]string // group ID -> member user IDs
	health  map[string][]string // context ID + "/" + descendants -> user IDs
}

func (w agreementWorld) ListUsers(context.Context) ([]AudienceUser, error) { return w.users, nil }
func (w agreementWorld) GetUserByID(_ context.Context, id uuid.UUID) (*AudienceUser, error) {
	for _, user := range w.users {
		if user.ID == id.String() {
			return &user, nil
		}
	}
	return nil, nil
}
func (w agreementWorld) GetUsersByRealmRole(_ context.Context, role string) ([]AudienceUser, error) {
	var out []AudienceUser
	for _, user := range w.users {
		if actorHas(w.roles[user.ID], role) {
			out = append(out, user)
		}
	}
	return out, nil
}
func (w agreementWorld) GetUserClientRoles(_ context.Context, id string) ([]ClientAccess, error) {
	return w.clients[id], nil
}
func (w agreementWorld) ValidateGroup(context.Context, string) error { return nil }
func (w agreementWorld) ListGroupMembers(_ context.Context, id string) ([]AudienceGroupMember, error) {
	var out []AudienceGroupMember
	for _, member := range w.groups[id] {
		out = append(out, AudienceGroupMember{UserID: member})
	}
	return out, nil
}
func (w agreementWorld) ResolveAudienceUserIDs(context.Context, string, []uuid.UUID, bool) ([]string, error) {
	return nil, nil
}
func (w agreementWorld) ListAudienceUserIDs(_ context.Context, ids []uuid.UUID, descendants bool) ([]string, error) {
	var out []string
	for _, id := range ids {
		key := id.String() + "/false"
		if descendants {
			key = id.String() + "/true"
		}
		out = append(out, w.health[key]...)
	}
	return out, nil
}

// agreementRepo holds one announcement and its stored audience.
type agreementRepo struct {
	Repository
	item    Announcement
	roles   []string
	users   []uuid.UUID
	clients []uuid.UUID
	groups  []uuid.UUID
	health  []AnnouncementHealthContextAudience
}

func (r *agreementRepo) ListRoleAudience(context.Context, uuid.UUID) ([]string, error) {
	return r.roles, nil
}
func (r *agreementRepo) ListUserAudience(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return r.users, nil
}
func (r *agreementRepo) ListClientAudience(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return r.clients, nil
}
func (r *agreementRepo) ListGroupAudience(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return r.groups, nil
}
func (r *agreementRepo) ListHealthContextAudience(context.Context, uuid.UUID) ([]AnnouncementHealthContextAudience, error) {
	return r.health, nil
}

// Whoever sees an announcement in their feed is whoever is emailed about it,
// for every kind of audience.
func TestFeedAndEmailReachTheSamePeople(t *testing.T) {
	alice, bob, carol, dan := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	clims, poes := uuid.New(), uuid.New()
	ward, lab := uuid.New(), uuid.New()
	district := uuid.New()
	user := func(id uuid.UUID, name string) AudienceUser {
		return AudienceUser{ID: id.String(), Username: name, Email: name + "@example.org", Enabled: true}
	}
	world := agreementWorld{
		users: []AudienceUser{user(alice, "alice"), user(bob, "bob"), user(carol, "carol"), user(dan, "dan")},
		roles: map[string][]string{
			alice.String(): {"Admin", "manager"}, bob.String(): {"nurse"},
			carol.String(): {"super_admin"}, dan.String(): {"MANAGER"},
		},
		clients: map[string][]ClientAccess{
			alice.String(): {{ID: clims.String(), ClientID: "clims"}},
			bob.String():   {{ID: poes.String(), ClientID: "poes"}},
		},
		groups: map[string][]string{ward.String(): {bob.String(), carol.String()}, lab.String(): {dan.String()}},
		health: map[string][]string{
			district.String() + "/false": {alice.String()},
			district.String() + "/true":  {alice.String(), dan.String()},
		},
	}
	actorFor := func(id uuid.UUID) Actor {
		actor := Actor{UserID: id, RealmRoles: world.roles[id.String()]}
		for _, access := range world.clients[id.String()] {
			actor.ClientIDs = append(actor.ClientIDs, access.ID, access.ClientID)
		}
		return actor
	}

	for name, repo := range map[string]*agreementRepo{
		"everyone":         {item: Announcement{AudienceType: AnnouncementAudienceTypeALLUSERS}},
		"admins":           {item: Announcement{AudienceType: AnnouncementAudienceTypeADMINSONLY}},
		"roles":            {item: Announcement{AudienceType: AnnouncementAudienceTypeSPECIFICROLES}, roles: []string{"Manager"}},
		"users":            {item: Announcement{AudienceType: AnnouncementAudienceTypeSPECIFICUSERS}, users: []uuid.UUID{bob, dan}},
		"clients":          {item: Announcement{AudienceType: AnnouncementAudienceTypeSPECIFICCLIENTS}, clients: []uuid.UUID{clims}},
		"groups":           {item: Announcement{AudienceType: AnnouncementAudienceTypeSPECIFICGROUPS}, groups: []uuid.UUID{ward, lab}},
		"health context":   {item: Announcement{AudienceType: AnnouncementAudienceTypeSPECIFICHEALTHCONTEXTS}, health: []AnnouncementHealthContextAudience{{ContextNodeID: district}}},
		"health and below": {item: Announcement{AudienceType: AnnouncementAudienceTypeHEALTHCONTEXTANDDESCENDANTS}, health: []AnnouncementHealthContextAudience{{ContextNodeID: district, IncludeDescendants: true}}},
	} {
		repo.item.ID, repo.item.Status = uuid.New(), AnnouncementStatusPUBLISHED
		core := NewServiceWithSettings(repo, ServicePorts{Users: world, Groups: world, HealthContexts: world}, nil)
		h := &httpHandler{announcementService: core}

		var feed []string
		for _, person := range world.users {
			visible, err := h.visible(context.Background(), actorFor(uuid.MustParse(person.ID)), repo.item)
			if err != nil {
				t.Fatalf("%s: feed check: %v", name, err)
			}
			if visible {
				feed = append(feed, person.Username)
			}
		}
		recipients, err := core.resolveAnnouncementEmailRecipients(context.Background(), repo.item)
		if err != nil {
			t.Fatalf("%s: email recipients: %v", name, err)
		}
		var email []string
		for _, recipient := range recipients {
			email = append(email, strings.TrimSuffix(recipient.Email, "@example.org"))
		}
		slices.Sort(feed)
		slices.Sort(email)
		if len(feed) == 0 || !slices.Equal(feed, email) {
			t.Fatalf("%s: feed reaches %v but email reaches %v", name, feed, email)
		}
	}
}
