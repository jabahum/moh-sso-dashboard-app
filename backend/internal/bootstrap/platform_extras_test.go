package bootstrap

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	platformfeature "github.com/moh-sso-dashboard/internal/features/platform"
	rbacfeature "github.com/moh-sso-dashboard/internal/features/rbac"
	userfeature "github.com/moh-sso-dashboard/internal/features/users"
	"github.com/moh-sso-dashboard/internal/keycloak"
)

func TestAccountEventNamesMatchThePlatformContract(t *testing.T) {
	users := []string{platformfeature.EventAnnouncementPublished, userfeature.AccountEventAccessChanged, userfeature.AccountEventDeleted, userfeature.AccountEventDisabled, userfeature.AccountEventEnabled}
	if !reflect.DeepEqual(users, platformfeature.EventTypes) {
		t.Fatalf("users %v, platform %v", users, platformfeature.EventTypes)
	}
}

type fakeAccess struct {
	ids []string
	err error
}

func (f fakeAccess) ListApplicationUserIDs(context.Context, string, []string) ([]string, error) {
	return f.ids, f.err
}

type fakeDirectory struct {
	mu    sync.Mutex
	users map[string]*keycloak.UserInfo
	err   error
	reads int
}

func (f *fakeDirectory) GetUser(id string) (*keycloak.UserInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	if f.err != nil {
		return nil, f.err
	}
	if user, ok := f.users[id]; ok {
		return user, nil
	}
	return nil, keycloak.ErrUserNotFound
}

func (f *fakeDirectory) SearchUsersByText(context.Context, string, int) ([]keycloak.KeycloakUser, error) {
	return []keycloak.KeycloakUser{{ID: "a", Username: "grace", FirstName: "Grace", LastName: "Nakato", Enabled: true}, {ID: "b", Username: "jo"}}, nil
}

func TestPlatformPeople(t *testing.T) {
	ctx := context.Background()
	directory := &fakeDirectory{users: map[string]*keycloak.UserInfo{
		"a": {ID: "a", Username: "grace", FirstName: "Grace", LastName: "Nakato", Email: "grace@example.org", Enabled: true},
		"b": {ID: "b", Username: "jo", Enabled: false},
	}}
	people := platformPeople{access: fakeAccess{ids: []string{"a", "b"}}, directory: directory}
	ids, err := people.UserIDs(ctx, "clims", nil)
	if err != nil || !ids["a"] || !ids["b"] || len(ids) != 2 {
		t.Fatalf("ids: %v %v", ids, err)
	}
	if _, err := (platformPeople{access: fakeAccess{err: rbacfeature.ErrUnknownApplicationRole}}).UserIDs(ctx, "clims", []string{"x"}); !errors.Is(err, platformfeature.ErrUnknownRole) {
		t.Fatalf("unknown role: %v", err)
	}
	person, err := people.Person(ctx, "a")
	if err != nil || person.DisplayName != "Grace Nakato" || person.Email != "grace@example.org" {
		t.Fatalf("person: %+v %v", person, err)
	}
	if person, _ := people.Person(ctx, "b"); person.DisplayName != "jo" || person.Enabled {
		t.Fatalf("username as name: %+v", person)
	}
	if _, err := people.Person(ctx, "gone"); !errors.Is(err, platformfeature.ErrRequestUserNotFound) {
		t.Fatalf("missing: %v", err)
	}
	found, err := people.Search(ctx, "gra", 100)
	if err != nil || len(found) != 2 || found[0].DisplayName != "Grace Nakato" {
		t.Fatalf("search: %+v %v", found, err)
	}
	many := []string{"a", "b", "gone"}
	for i := 0; i < 40; i++ {
		many = append(many, "a")
	}
	got, err := people.People(ctx, many)
	if err != nil || len(got) != 2 || got["gone"].ID != "" {
		t.Fatalf("people: %v %v", got, err)
	}
	directory.err = errors.New("keycloak down")
	if _, err := people.People(ctx, []string{"a"}); err == nil {
		t.Fatal("a directory failure must fail the lookup, not drop people")
	}
}

type fakeUserApplications struct {
	roles map[string][]string
}

func (f *fakeUserApplications) ApplicationsForUser(_ context.Context, _ string, roles map[string][]string) ([]string, error) {
	f.roles = roles
	out := []string{"clims"}
	for client := range roles {
		out = append(out, client)
	}
	sort.Strings(out)
	return out, nil
}

type fakeRoleReader struct{ err error }

func (f fakeRoleReader) GetUserRoleMappings(context.Context, string) ([]string, map[string][]string, error) {
	if f.err != nil {
		return nil, nil, f.err
	}
	return nil, map[string][]string{"dhis2": {"dhis_access"}}, nil
}

type recordingSink struct {
	calls []string
}

func (s *recordingSink) EnqueueEvent(_ context.Context, event string, apps []string, data map[string]any) error {
	added, _ := data["addedRoles"].([]string)
	removed, _ := data["removedRoles"].([]string)
	s.calls = append(s.calls, event+" "+strings.Join(apps, ",")+" "+data["userId"].(string)+" "+strings.Join(added, ",")+"/"+strings.Join(removed, ","))
	if data["addedRoles"] != nil && (added == nil || removed == nil) {
		s.calls = append(s.calls, "nil role list")
	}
	return nil
}

func (s *recordingSink) EnqueueEvents(_ context.Context, event string, apps []string, items []map[string]any) error {
	for _, data := range items {
		added, _ := data["addedRoles"].([]string)
		removed, _ := data["removedRoles"].([]string)
		s.calls = append(s.calls, event+" "+strings.Join(apps, ",")+" "+data["userId"].(string)+" "+strings.Join(added, ",")+"/"+strings.Join(removed, ",")+" "+data["groupId"].(string))
		if added == nil || removed == nil {
			s.calls = append(s.calls, "nil role list")
		}
	}
	return nil
}

func TestPlatformGroupAccessEvents(t *testing.T) {
	sink := &recordingSink{}
	events := platformAccountEvents{sink: sink}
	events.GroupAccessChanged(context.Background(), rbacfeature.GroupAccessChange{GroupID: "g1", ClientID: "clims", UserIDs: []string{"u1", "u2"}, Removed: []string{"lab"}})
	want := []string{"user.access_changed clims u1 /lab g1", "user.access_changed clims u2 /lab g1"}
	if !reflect.DeepEqual(sink.calls, want) {
		t.Fatalf("calls: %q", sink.calls)
	}
}

func TestPlatformAccountEvents(t *testing.T) {
	ctx := context.Background()
	apps := &fakeUserApplications{}
	sink := &recordingSink{}
	events := platformAccountEvents{applications: apps, roles: fakeRoleReader{}, sink: sink}
	if got := events.ApplicationsForUser(ctx, "u1"); !reflect.DeepEqual(got, []string{"clims", "dhis2"}) {
		t.Fatalf("applications: %v", got)
	}
	// Without Keycloak roles, group-granted applications are still told.
	events.roles = fakeRoleReader{err: errors.New("down")}
	if got := events.ApplicationsForUser(ctx, "u1"); !reflect.DeepEqual(got, []string{"clims"}) || apps.roles != nil {
		t.Fatalf("roles unavailable: %v %v", got, apps.roles)
	}
	events.AccountChanged(ctx, platformfeature.EventUserDisabled, "u1", []string{"clims"})
	events.ClientAccessChanged(ctx, "u1", "clims", []string{"clims_lab"}, nil)
	want := []string{"user.disabled clims u1 /", "user.access_changed clims u1 clims_lab/"}
	if !reflect.DeepEqual(sink.calls, want) {
		t.Fatalf("calls: %q", sink.calls)
	}
}
