package users

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/moh-sso-dashboard/internal/config"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	"github.com/moh-sso-dashboard/internal/keycloak"
	logger "github.com/moh-sso-dashboard/internal/log"
)

// The realm user list carries no roles; holders come from Keycloak's role
// membership, directly or through a group, and must be enabled. A holder
// without an email address stays (SMS may reach them); an unknown role has
// nobody in it rather than failing.
func TestUsersByRealmRoleIncludeDirectAndGroupHolders(t *testing.T) {
	user := func(id string, enabled bool, email string) map[string]any {
		return map[string]any{"id": id, "username": id, "email": email, "enabled": enabled}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		switch {
		case r.URL.Path == "/realms/test/protocol/openid-connect/token":
			write(map[string]any{"access_token": "fixture", "expires_in": 300})
		case r.URL.Path == "/admin/realms/test/roles":
			write([]map[string]any{{"id": "r1", "name": "Surveillance"}})
		case r.URL.Path == "/admin/realms/test/roles/Surveillance/users":
			write([]map[string]any{{"id": "direct"}, {"id": "disabled"}, {"id": "no-email"}})
		case r.URL.Path == "/admin/realms/test/groups/district-team/children":
			write([]any{})
		case r.URL.Path == "/admin/realms/test/roles/Surveillance/groups":
			write([]map[string]any{{"id": "district-team"}})
		case r.URL.Path == "/admin/realms/test/groups/district-team/members":
			if r.URL.Query().Get("first") != "0" {
				write([]any{})
				return
			}
			write([]map[string]any{user("in-group", true, "group@example.invalid"), user("direct", true, "direct@example.invalid")})
		case r.URL.Path == "/admin/realms/test/users/count":
			write(5)
		case r.URL.Path == "/admin/realms/test/users":
			if r.URL.Query().Get("first") != "" && r.URL.Query().Get("first") != "0" {
				write([]any{})
				return
			}
			write([]map[string]any{
				user("direct", true, "direct@example.invalid"),
				user("in-group", true, "group@example.invalid"),
				user("disabled", false, "off@example.invalid"),
				user("other", true, "other@example.invalid"),
				user("no-email", true, ""),
			})
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	repo := NewUserRepository(keycloak.NewAdminClient(server.URL, "test", "fixture-admin", "fixture-secret"), &config.Config{}, emptyUserStore{}, logger.Logger{})
	got, err := repo.GetUsersByRealmRole(context.Background(), "surveillance")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, u := range got {
		ids = append(ids, u.ID)
	}
	sort.Strings(ids)
	if strings.Join(ids, ",") != "direct,in-group,no-email" {
		t.Fatalf("audience %v, want direct, in-group and no-email", ids)
	}
	none, err := repo.GetUsersByRealmRole(context.Background(), "retired-role")
	if err != nil || len(none) != 0 {
		t.Fatalf("unknown role: %v %v", none, err)
	}
}

// emptyUserStore: no portal-side user rows.
type emptyUserStore struct{ db.Store }

func (emptyUserStore) ListUsers(context.Context) ([]db.User, error) { return nil, nil }
