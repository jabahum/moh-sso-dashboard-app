package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// The holders of a role are everyone whose token carries it: direct holders,
// holders of a composite role that includes it, and members of a group that
// holds it or of any of that group's subgroups. The name matches whatever its
// case.
func TestRealmRoleHolderIDsFollowsCompositesAndSubgroups(t *testing.T) {
	ids := func(values ...string) []map[string]string {
		out := make([]map[string]string, len(values))
		for i, v := range values {
			out[i] = map[string]string{"id": v}
		}
		return out
	}
	admin := revocationAdminFixture(t, func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/admin/realms/moh/")
		var body any
		switch path {
		case "roles":
			body = []map[string]any{
				{"id": "r-nurse", "name": "Nurse"},
				{"id": "r-clinical", "name": "clinical", "composite": true},
				{"id": "r-default", "name": "default-roles-moh", "composite": true},
			}
		case "roles-by-id/r-clinical/composites/realm":
			body = []map[string]string{{"id": "r-nurse", "name": "Nurse"}}
		case "roles-by-id/r-default/composites/realm":
			body = []map[string]string{{"id": "r-offline", "name": "offline_access"}}
		case "roles/Nurse/users":
			body = ids("u1")
		case "roles/clinical/users":
			body = ids("u2", "u1")
		case "roles/Nurse/groups":
			body = ids("g1")
		case "roles/clinical/groups":
			body = ids()
		case "groups/g1/members":
			body = ids("u3")
		case "groups/g1/children":
			body = []map[string]string{{"id": "g2", "name": "ward"}}
		case "groups/g2/members":
			body = ids("u4")
		case "groups/g2/children":
			body = []map[string]string{}
		default:
			http.Error(w, "unexpected "+path, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(body)
	})

	got, err := admin.RealmRoleHolderIDs(context.Background(), "nurse")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if want := []string{"u1", "u2", "u3", "u4"}; !slices.Equal(got, want) {
		t.Fatalf("holders = %v, want %v", got, want)
	}
	if _, err := admin.RealmRoleHolderIDs(context.Background(), "surgeon"); !errors.Is(err, ErrRoleNotFound) {
		t.Fatalf("unknown role: %v", err)
	}
}
