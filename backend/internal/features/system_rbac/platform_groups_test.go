package system_rbac

import (
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"testing"

	"github.com/moh-sso-dashboard/internal/authz"
)

func sortedRoles(roles map[string][]string) map[string][]string {
	out := map[string][]string{}
	for client, names := range roles {
		copied := append([]string(nil), names...)
		sort.Strings(copied)
		out[client] = copied
	}
	return out
}

// The YAML seed creates exactly the three platform groups, each with its tier's realm
// role and client roles.
func TestConfiguredGroupsMatchPlatformGroups(t *testing.T) {
	seed, err := LoadSeedFile("../../../config/system-rbac.seed.yaml")
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]SeedGroup{}
	for _, group := range FlattenGroups(seed.Groups) {
		byPath[NormalizeGroupPath(group.Path)] = group
	}
	want := PlatformGroups()
	if len(byPath) != len(want)+1 {
		t.Fatalf("seed groups = %d, want /MOH and the %d platform groups", len(byPath), len(want))
	}
	if root, ok := byPath["/MOH"]; !ok || len(root.RealmRoles) != 0 || len(root.SystemRoles) != 0 {
		t.Fatalf("/MOH must exist and grant nothing itself: %+v", root)
	}
	for _, platform := range want {
		group, ok := byPath[platform.Path]
		if !ok {
			t.Fatalf("seed is missing %s", platform.Path)
		}
		if !reflect.DeepEqual(group.RealmRoles, []string{platform.RealmRole}) {
			t.Errorf("%s realm roles = %v, want [%s]", platform.Path, group.RealmRoles, platform.RealmRole)
		}
		if !reflect.DeepEqual(sortedRoles(group.SystemRoles), sortedRoles(platform.ClientRoles)) {
			t.Errorf("%s client roles = %v, want %v", platform.Path, group.SystemRoles, platform.ClientRoles)
		}
	}
}

// The seed's manager realm role carries the manager tier's roles, as the compiled
// policy does.
func TestConfiguredManagerDefaultsMatchCompiledTier(t *testing.T) {
	seed, err := LoadSeedFile("../../../config/system-rbac.seed.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range seed.RealmRoles {
		if role.Name == authz.RoleManager {
			if !reflect.DeepEqual(sortedRoles(role.SystemRoles), sortedRoles(authz.DefaultManagerClientRoles())) {
				t.Fatalf("manager defaults = %v, want %v", role.SystemRoles, authz.DefaultManagerClientRoles())
			}
			return
		}
	}
	t.Fatal("seed does not define the manager realm role")
}

// The manager tier only adds to the standard baseline: no role in both.
func TestManagerTierDoesNotRepeatTheBaseline(t *testing.T) {
	baseline := authz.DefaultUserClientRoles()
	for client, roles := range authz.DefaultManagerClientRoles() {
		for _, role := range roles {
			for _, base := range baseline[client] {
				if role == base {
					t.Errorf("manager tier repeats baseline role %s/%s", client, role)
				}
			}
		}
	}
}

// The realm export Keycloak imports for a new realm has the same three groups.
func TestRealmExportGroupsMatchPlatformGroups(t *testing.T) {
	raw, err := os.ReadFile("../../../../infra/keycloak/realm-export.json")
	if err != nil {
		t.Fatal(err)
	}
	type group struct {
		Name        string              `json:"name"`
		RealmRoles  []string            `json:"realmRoles"`
		ClientRoles map[string][]string `json:"clientRoles"`
		SubGroups   []group             `json:"subGroups"`
	}
	var realm struct {
		Groups []group `json:"groups"`
	}
	if err := json.Unmarshal(raw, &realm); err != nil {
		t.Fatal(err)
	}
	byPath := map[string]group{}
	for _, root := range realm.Groups {
		for _, child := range root.SubGroups {
			byPath["/"+root.Name+"/"+child.Name] = child
		}
	}
	for _, platform := range PlatformGroups() {
		got, ok := byPath[platform.Path]
		if !ok {
			t.Fatalf("realm export is missing %s", platform.Path)
		}
		if !reflect.DeepEqual(got.RealmRoles, []string{platform.RealmRole}) ||
			!reflect.DeepEqual(sortedRoles(got.ClientRoles), sortedRoles(platform.ClientRoles)) {
			t.Errorf("realm export %s = %v %v, want [%s] %v", platform.Path, got.RealmRoles, got.ClientRoles, platform.RealmRole, platform.ClientRoles)
		}
	}
}
