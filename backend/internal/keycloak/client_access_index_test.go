package keycloak

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
)

// The index asks per client and per role, never per user, and gives the same
// answer as asking each user for their client roles.
func TestUsersWithClientAccessAsksPerRole(t *testing.T) {
	holders := map[string][]string{
		"c1/viewer": {"u1", "u2"},
		"c1/editor": {"u1"},
		"c2/admin":  {"u2", "u3"},
	}
	var calls atomic.Int64
	admin := revocationAdminFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		path := strings.TrimPrefix(r.URL.Path, "/admin/realms/moh/")
		parts := strings.Split(path, "/")
		switch {
		case path == "clients":
			_ = json.NewEncoder(w).Encode([]map[string]string{
				{"id": "c1", "clientId": "clims"}, {"id": "c2", "clientId": "poes"}, {"id": "", "clientId": "broken"},
			})
		case len(parts) == 3 && parts[2] == "roles":
			names := map[string][]string{"c1": {"viewer", "editor"}, "c2": {"admin"}}[parts[1]]
			roles := make([]map[string]string, len(names))
			for i, n := range names {
				roles[i] = map[string]string{"name": n}
			}
			_ = json.NewEncoder(w).Encode(roles)
		case len(parts) == 5 && parts[4] == "users":
			ids := holders[parts[1]+"/"+parts[3]]
			users := make([]map[string]string, len(ids))
			for i, id := range ids {
				users[i] = map[string]string{"id": id}
			}
			_ = json.NewEncoder(w).Encode(users)
		default:
			http.Error(w, fmt.Sprintf("unexpected %s", path), http.StatusNotFound)
		}
	})

	access, err := admin.UsersWithClientAccess(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for user, held := range access {
		for _, c := range held {
			got[user] = append(got[user], c.ClientID)
		}
		sort.Strings(got[user])
	}
	want := map[string][]string{"u1": {"clims"}, "u2": {"clims", "poes"}, "u3": {"poes"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("access = %v, want %v", got, want)
	}
	// 1 client list + 2 role lists + 3 holder lists.
	if n := calls.Load(); n != 6 {
		t.Fatalf("made %d admin calls, want 6", n)
	}
}

func TestUsersWithClientAccessReportsKeycloakErrors(t *testing.T) {
	admin := revocationAdminFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/clients") {
			_ = json.NewEncoder(w).Encode([]map[string]string{{"id": "c1", "clientId": "clims"}})
			return
		}
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	if _, err := admin.UsersWithClientAccess(context.Background()); err == nil {
		t.Fatal("want an error when Keycloak fails")
	}
}
