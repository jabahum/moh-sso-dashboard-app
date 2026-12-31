package users

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/authz"
	models "github.com/moh-sso-dashboard/internal/model"
)

func directoryUsers() []models.User {
	signedIn := func(days int) *time.Time {
		at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, days)
		return &at
	}
	return []models.User{
		{ID: "u1", Username: "akello", FirstName: "Grace", LastName: "Akello", Email: "grace@example.org", Organisation: "Masaka RRH", Enabled: true, LastLoginAt: signedIn(3)},
		{ID: "u2", Username: "okello", FirstName: "Peter", LastName: "Okello", Email: "peter@example.org", Organisation: "masaka rrh", Enabled: false, LastLoginAt: signedIn(1)},
		{ID: "u3", Username: "nambi", FirstName: "Sarah", LastName: "Nambi", Email: "sarah@example.org", Organisation: "Baylor", Enabled: true, RequirePwdChange: true, PhoneNumber: "+256 772 123456"},
		{ID: "u4", Username: "zz-service", Email: "svc@example.org", Enabled: true},
		{ID: "u5", Username: "mukasa", FirstName: "John", LastName: "Mukasa", Organisation: "Baylor", Enabled: false, RequirePwdChange: true},
	}
}

func ids(page DirectoryPage) []string {
	out := []string{}
	for _, u := range page.Users {
		out = append(out, u.ID)
	}
	return out
}

func TestDirectoryFiltersSortsAndPages(t *testing.T) {
	apps := map[string][]string{"u1": {"clims"}, "u3": {"clims", "poes"}}
	for _, tc := range []struct {
		name  string
		query DirectoryQuery
		join  directoryJoin
		want  []string
		total int
	}{
		{"everyone, in Keycloak's order", DirectoryQuery{Status: "all"}, directoryJoin{}, []string{"u1", "u2", "u3", "u4", "u5"}, 5},
		{"search a name, case ignored", DirectoryQuery{Status: "all", Search: "OKELLO"}, directoryJoin{}, []string{"u2"}, 1},
		{"search phone digits", DirectoryQuery{Status: "all", Search: "0772 123"}, directoryJoin{}, []string{"u3"}, 1},
		{"two digits do not search phones", DirectoryQuery{Status: "all", Search: "77"}, directoryJoin{}, []string{}, 0},
		{"active", DirectoryQuery{Status: "active"}, directoryJoin{}, []string{"u1", "u3", "u4"}, 3},
		{"disabled", DirectoryQuery{Status: "disabled"}, directoryJoin{}, []string{"u2", "u5"}, 2},
		{"invite pending, enabled or not", DirectoryQuery{Status: "invite-pending"}, directoryJoin{}, []string{"u3", "u5"}, 2},
		{"never signed in", DirectoryQuery{Status: "all", NeverLoggedIn: true}, directoryJoin{}, []string{"u3", "u4", "u5"}, 3},
		{"organisation, case ignored", DirectoryQuery{Status: "all", Organisation: "MASAKA RRH"}, directoryJoin{}, []string{"u1", "u2"}, 2},
		{"application", DirectoryQuery{Status: "all", Application: "poes"}, directoryJoin{applications: apps}, []string{"u3"}, 1},
		{"work area", DirectoryQuery{Status: "all"}, directoryJoin{within: map[string]bool{"u2": true, "u5": true}}, []string{"u2", "u5"}, 2},
		{"name A–Z, username when no name", DirectoryQuery{Status: "all", Sort: "name"}, directoryJoin{}, []string{"u1", "u5", "u2", "u3", "u4"}, 5},
		{"name Z–A", DirectoryQuery{Status: "all", Sort: "name", Order: "desc"}, directoryJoin{}, []string{"u4", "u3", "u2", "u5", "u1"}, 5},
		{"last sign-in, never last", DirectoryQuery{Status: "all", Sort: "lastLogin"}, directoryJoin{}, []string{"u2", "u1", "u3", "u4", "u5"}, 5},
		{"last sign-in newest first, never still last", DirectoryQuery{Status: "all", Sort: "lastLogin", Order: "desc"}, directoryJoin{}, []string{"u1", "u2", "u3", "u4", "u5"}, 5},
		{"second page", DirectoryQuery{Status: "all", Page: 2, PageSize: 2}, directoryJoin{}, []string{"u3", "u4"}, 5},
		{"a page past the end gives the last", DirectoryQuery{Status: "all", Page: 9, PageSize: 2}, directoryJoin{}, []string{"u5"}, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := buildDirectoryPage(directoryUsers(), tc.query, tc.join)
			if got := ids(page); !reflect.DeepEqual(got, tc.want) || page.Total != tc.total || page.AllUsers != 5 {
				t.Fatalf("got %v (total %d of %d), want %v (total %d)", got, page.Total, page.AllUsers, tc.want, tc.total)
			}
		})
	}

	page := buildDirectoryPage(directoryUsers(), DirectoryQuery{Status: "all", Page: 9, PageSize: 2}, directoryJoin{})
	if page.Page != 3 || page.PageSize != 2 {
		t.Fatalf("page %d size %d, want the last page, 3", page.Page, page.PageSize)
	}
	if big := buildDirectoryPage(directoryUsers(), DirectoryQuery{Status: "all", PageSize: 5000}, directoryJoin{}); big.PageSize != directoryMaxPageSize {
		t.Fatalf("page size %d, want it capped at %d", big.PageSize, directoryMaxPageSize)
	}
	// Organisations come from everyone, not just the page, spelled as first seen.
	if !reflect.DeepEqual(page.Organisations, []string{"Baylor", "Masaka RRH"}) {
		t.Fatalf("organisations %v", page.Organisations)
	}
}

type directoryRepository struct {
	Repository
	users []models.User
}

func (r *directoryRepository) ListUsers() ([]models.User, error) { return r.users, nil }

func directoryRequest(t *testing.T, permissions []authz.Permission, sources DirectorySources, query string) (int, DirectoryPage, string) {
	t.Helper()
	handler := NewHandler(NewService(&directoryRepository{users: directoryUsers()}, nil), nil, nil).WithDirectorySources(sources)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(authz.ContextKey, authz.Context{UserID: "admin", Permissions: permissions})
	})
	router.GET("/users/directory", handler.ListUserDirectory)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/users/directory?"+query, nil))
	var body struct {
		Data DirectoryPage `json:"data"`
	}
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	return recorder.Code, body.Data, recorder.Body.String()
}

func directoryTestSources() DirectorySources {
	return DirectorySources{
		Applications: func(context.Context) ([]DirectoryApplication, map[string][]string, error) {
			return []DirectoryApplication{{ClientID: "clims", DisplayName: "CLIMS"}}, map[string][]string{"u1": {"clims"}}, nil
		},
		WorkAreas: func(context.Context) (map[string][]DirectoryWorkArea, error) {
			return map[string][]DirectoryWorkArea{"u1": {{ContextID: "c1", Name: "Masaka", ContextType: "DISTRICT", IsDefault: true}}}, nil
		},
		UsersWithin: func(_ context.Context, contextID string) ([]string, error) {
			if contextID != "c1" {
				return nil, errors.New("no such context")
			}
			return []string{"u1"}, nil
		},
	}
}

// Rows carry applications and work areas only for callers who may see them,
// and only they may filter by them.
func TestDirectoryShowsAccessOnlyToThoseWhoMaySeeIt(t *testing.T) {
	everything := []authz.Permission{authz.PermissionUsersRead, authz.PermissionRBACRead, authz.PermissionHealthContextsRead}
	code, page, body := directoryRequest(t, everything, directoryTestSources(), "page_size=1")
	if code != http.StatusOK || len(page.Users) != 1 || !reflect.DeepEqual(page.Users[0].Applications, []string{"clims"}) ||
		len(page.Users[0].WorkAreas) != 1 || len(page.Applications) != 1 || page.Total != 5 {
		t.Fatalf("%d %s", code, body)
	}

	usersOnly := []authz.Permission{authz.PermissionUsersRead}
	code, page, body = directoryRequest(t, usersOnly, directoryTestSources(), "page_size=1")
	if code != http.StatusOK || page.Users[0].Applications != nil || page.Users[0].WorkAreas != nil || page.Applications != nil {
		t.Fatalf("users:read alone saw access: %d %s", code, body)
	}
	for _, query := range []string{"application=clims", "work_area=c1"} {
		if code, _, body := directoryRequest(t, usersOnly, directoryTestSources(), query); code != http.StatusForbidden {
			t.Fatalf("%s without permission: %d %s", query, code, body)
		}
	}

	if code, page, body := directoryRequest(t, everything, directoryTestSources(), "work_area=c1"); code != http.StatusOK || !reflect.DeepEqual(ids(page), []string{"u1"}) {
		t.Fatalf("work area filter: %d %s", code, body)
	}
	if code, _, _ := directoryRequest(t, everything, directoryTestSources(), "work_area=nowhere"); code != http.StatusBadRequest {
		t.Fatalf("unknown work area: %d", code)
	}
	for _, query := range []string{"status=gone", "sort=email", "order=up"} {
		if code, _, _ := directoryRequest(t, everything, directoryTestSources(), query); code != http.StatusBadRequest {
			t.Fatalf("%s: %d, want 400", query, code)
		}
	}
}

// When application access can't be read, the page still lists people and says
// so; filtering by an application then fails rather than showing nobody.
func TestDirectoryWithoutApplications(t *testing.T) {
	sources := directoryTestSources()
	sources.Applications = func(context.Context) ([]DirectoryApplication, map[string][]string, error) {
		return nil, nil, fmt.Errorf("keycloak down")
	}
	everything := []authz.Permission{authz.PermissionUsersRead, authz.PermissionRBACRead}
	code, page, body := directoryRequest(t, everything, sources, "")
	if code != http.StatusOK || !page.ApplicationsUnavailable || page.Total != 5 {
		t.Fatalf("%d %s", code, body)
	}
	if code, _, _ := directoryRequest(t, everything, sources, "application=clims"); code != http.StatusServiceUnavailable {
		t.Fatalf("application filter while unavailable: %d", code)
	}
}
