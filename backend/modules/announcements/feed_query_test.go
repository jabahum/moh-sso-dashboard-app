package announcements

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

// feedQueryRepo answers the feed from "the database": it returns what the
// query would, and the module checks only group audiences itself.
type feedQueryRepo struct {
	Repository
	items   []Announcement
	groups  map[uuid.UUID][]uuid.UUID
	queries []FeedCandidateQuery
}

func (r *feedQueryRepo) ListFeedCandidates(_ context.Context, q FeedCandidateQuery) ([]Announcement, error) {
	r.queries = append(r.queries, q)
	if q.Offset >= int32(len(r.items)) {
		return nil, nil
	}
	return r.items[q.Offset:], nil
}
func (r *feedQueryRepo) ListGroupAudience(_ context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	return r.groups[id], nil
}
func (r *feedQueryRepo) ListAttachmentsForAnnouncements(context.Context, []uuid.UUID) (map[uuid.UUID][]AnnouncementAttachment, error) {
	return nil, nil
}

type countingGroups struct {
	members map[string][]AudienceGroupMember
	calls   int
	fail    bool
}

func (g *countingGroups) ValidateGroup(context.Context, string) error { return nil }
func (g *countingGroups) ListGroupMembers(_ context.Context, id string) ([]AudienceGroupMember, error) {
	g.calls++
	if g.fail {
		return nil, errors.New("directory down")
	}
	return g.members[id], nil
}

func live(title string, audience AnnouncementAudienceType) Announcement {
	return Announcement{ID: uuid.New(), Title: title, Status: AnnouncementStatusPUBLISHED, AudienceType: audience,
		PublishAt: at(time.Now().Add(-time.Hour))}
}

func feedTitles(t *testing.T, m *Module) []string {
	t.Helper()
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/announcements/me", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("feed: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Data []FeedAnnouncementResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	titles := make([]string, len(body.Data))
	for i, item := range body.Data {
		titles[i] = item.Title
	}
	return titles
}

// The feed keeps the database's order (pinned, then priority), checks group
// membership once per group however many times the feed is read, and leaves
// out only the group announcement when the directory fails.
func TestFeedUsesTheQueryAndCachesGroupMembers(t *testing.T) {
	me := uuid.MustParse("10000000-0000-0000-0000-000000000001")
	mine, other := uuid.New(), uuid.New()
	inMine := live("Group I am in", AnnouncementAudienceTypeSPECIFICGROUPS)
	inOther := live("Group I am not in", AnnouncementAudienceTypeSPECIFICGROUPS)
	repo := &feedQueryRepo{
		items: []Announcement{live("Pinned for everyone", AnnouncementAudienceTypeALLUSERS), inMine,
			live("Role I have", AnnouncementAudienceTypeSPECIFICROLES), inOther},
		groups: map[uuid.UUID][]uuid.UUID{inMine.ID: {mine}, inOther.ID: {other}},
	}
	groups := &countingGroups{members: map[string][]AudienceGroupMember{mine.String(): {{UserID: me.String()}}}}
	d := httpDependencies()
	d.Repository = repo
	d.Actor = func(*http.Request) (Actor, error) {
		return Actor{UserID: me, RealmRoles: []string{"manager", "admin"}, ClientIDs: []string{"c-1"}}, nil
	}
	d.Ports = ServicePorts{Groups: groups}
	m, err := NewModule(d)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Pinned for everyone", "Group I am in", "Role I have"}
	for range 2 {
		got := feedTitles(t, m)
		if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
			t.Fatalf("feed = %v, want %v", got, want)
		}
	}
	if groups.calls != 2 {
		t.Fatalf("group directory asked %d times for 2 groups over 2 reads", groups.calls)
	}
	q := repo.queries[0]
	if q.UserID != me || !q.IsAdmin || len(q.Roles) != 2 || len(q.ClientIDs) != 1 {
		t.Fatalf("query did not describe the reader: %+v", q)
	}

	// A failing directory hides only the group announcements.
	groups.fail = true
	m.service.audienceCache = newAudienceCache()
	got := feedTitles(t, m)
	if len(got) != 2 || got[0] != "Pinned for everyone" || got[1] != "Role I have" {
		t.Fatalf("feed with the directory down = %v", got)
	}
}

func TestAudienceCacheExpires(t *testing.T) {
	cache := newAudienceCache()
	now := time.Now()
	cache.now = func() time.Time { return now }
	loads := 0
	load := func() ([]string, error) { loads++; return []string{"U-1"}, nil }
	for range 3 {
		if in, _ := cache.contains("group:g", "u-1", load); !in {
			t.Fatal("member not found (IDs compare case-insensitively)")
		}
	}
	now = now.Add(audienceCacheTTL)
	if in, _ := cache.contains("group:g", "u-2", load); in || loads != 2 {
		t.Fatalf("stale entry reused: loads=%d", loads)
	}
	if _, err := cache.contains("group:x", "u-1", func() ([]string, error) { return nil, errors.New("down") }); err == nil {
		t.Fatal("failed load not reported")
	}
	if _, ok := cache.entries["group:x"]; ok {
		t.Fatal("failed load cached")
	}
}
