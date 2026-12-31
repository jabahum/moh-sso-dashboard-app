package users

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/moh-sso-dashboard/internal/keycloak"
)

// A user's client roles take two Keycloak requests, however many clients the
// realm has, and a failure is reported instead of leaving clients out.
func TestUserClientRolesTakeTwoRequestsAndReportFailures(t *testing.T) {
	for _, failing := range []bool{false, true} {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/realms/test/protocol/openid-connect/token":
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fixture-token", "expires_in": 300})
				return
			case "/admin/realms/test/users/u1/role-mappings":
				requests.Add(1)
				if failing {
					w.WriteHeader(http.StatusBadGateway)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"realmMappings": []map[string]string{{"name": "user"}},
					"clientMappings": map[string]any{
						"clims":    map[string]any{"id": "uuid-clims", "client": "clims", "mappings": []map[string]string{{"name": "nurse"}, {"name": "clerk"}}},
						"no-roles": map[string]any{"id": "uuid-empty", "client": "no-roles", "mappings": []map[string]string{}},
					},
				})
			case "/admin/realms/test/clients":
				requests.Add(1)
				clients := []map[string]string{{"id": "uuid-clims", "clientId": "clims", "name": "CLIMS"}}
				for i := range 40 {
					clients = append(clients, map[string]string{"id": "uuid-other-" + string(rune('a'+i%26)), "clientId": "other"})
				}
				_ = json.NewEncoder(w).Encode(clients)
			default:
				t.Errorf("unexpected request %s", r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		client := keycloak.NewAdminClient(server.URL, "test", "fixture-admin", "fixture-secret")
		repo := &userRepository{keycloakClient: client}
		got, err := repo.GetUserClientRoles(context.Background(), "u1")
		server.Close()
		if failing {
			if err == nil || got != nil {
				t.Fatalf("failure hidden: %+v %v", got, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		want := keycloak.UserClientRoleAssignment{Id: "uuid-clims", ClientID: "clims", ClientName: "CLIMS", Roles: []string{"clerk", "nurse"}}
		if len(got) != 1 || got[0].Id != want.Id || got[0].ClientID != want.ClientID || got[0].ClientName != want.ClientName || len(got[0].Roles) != 2 || got[0].Roles[0] != "clerk" {
			t.Fatalf("got %+v, want [%+v]", got, want)
		}
		if n := requests.Load(); n != 2 {
			t.Fatalf("%d Keycloak requests, want 2", n)
		}
	}
}
