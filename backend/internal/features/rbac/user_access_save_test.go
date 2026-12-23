package rbac

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/model"
)

type savingUserLookup struct {
	testUserLookup
	writes       int
	clientWrites []string
}

func (l *savingUserLookup) UpdateUserRealmRoles(_ context.Context, _ uuid.UUID, roles []string, _ uuid.UUID) error {
	l.writes++
	l.user.RealmRoles = roles
	return nil
}

func (l *savingUserLookup) UpdateUserClientRoles(_ context.Context, _ uuid.UUID, clientID, _ string, roles []string, _ uuid.UUID) error {
	l.writes++
	l.clientWrites = append(l.clientWrites, clientID)
	l.user.ClientRoles[clientID] = roles
	return nil
}

func TestSaveUserAccessPreservesUnmanagedRoles(t *testing.T) {
	for _, echoUnmanaged := range []bool{true, false} {
		name := "omitted unmanaged roles"
		if echoUnmanaged {
			name = "echoed unmanaged roles"
		}
		t.Run(name, func(t *testing.T) {
			id := uuid.New()
			users := &savingUserLookup{testUserLookup: testUserLookup{user: &model.User{
				ID: id.String(), Username: "person", RealmRoles: []string{"default-roles-moh", "offline_access"},
				ClientRoles: map[string][]string{"account": {"manage-account"}, "data-statistics": {"legacy_role"}},
			}}}
			service := NewService(newTestRBACRepository(), users)
			input := UpdateUserAccessRequest{
				RealmRoles:  []string{"data_officer"},
				ClientRoles: map[string][]string{"data-statistics": {"document_viewer"}},
			}
			if echoUnmanaged {
				input.RealmRoles = append(input.RealmRoles, "default-roles-moh", "offline_access")
				input.ClientRoles["account"] = []string{"manage-account"}
				input.ClientRoles["data-statistics"] = append(input.ClientRoles["data-statistics"], "legacy_role")
			}
			result, err := service.UpdateUserAccess(context.Background(), id.String(), input, uuid.New())
			if err != nil {
				t.Fatal(err)
			}
			wantRealm := []string{"data_officer", "default-roles-moh", "offline_access"}
			wantClient := map[string][]string{"account": {"manage-account"}, "data-statistics": {"document_viewer", "legacy_role"}}
			if !reflect.DeepEqual(users.user.RealmRoles, wantRealm) || !reflect.DeepEqual(users.user.ClientRoles, wantClient) {
				t.Fatalf("roles after save: realm=%v, client=%v", users.user.RealmRoles, users.user.ClientRoles)
			}
			if !reflect.DeepEqual(result.DirectAccess.RealmRoles, wantRealm) || !reflect.DeepEqual(result.DirectAccess.ClientRoles, wantClient) {
				t.Fatalf("response does not reflect preserved roles: %+v", result.DirectAccess)
			}
			// Removing editable grants must still work without revoking unmanaged roles.
			_, err = service.UpdateUserAccess(context.Background(), id.String(), UpdateUserAccessRequest{}, uuid.New())
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(users.user.RealmRoles, []string{"default-roles-moh", "offline_access"}) ||
				!reflect.DeepEqual(users.user.ClientRoles["data-statistics"], []string{"legacy_role"}) ||
				!reflect.DeepEqual(users.user.ClientRoles["account"], []string{"manage-account"}) {
				t.Fatalf("roles after removal: realm=%v, client=%v", users.user.RealmRoles, users.user.ClientRoles)
			}
		})
	}
}

func TestSaveUserAccessRejectsNewUnassignableGrants(t *testing.T) {
	for _, input := range []UpdateUserAccessRequest{
		{RealmRoles: []string{"default-roles-moh"}},
		{RealmRoles: []string{"unconfigured-admin"}},
		{ClientRoles: map[string][]string{"account": {"manage-account"}}},
		{ClientRoles: map[string][]string{"data-statistics": {"legacy_role"}}},
		{Permissions: []string{"documents:read"}},
	} {
		id := uuid.New()
		users := &savingUserLookup{testUserLookup: testUserLookup{user: &model.User{
			ID: id.String(), Username: "person", ClientRoles: map[string][]string{},
		}}}
		service := NewService(newTestRBACRepository(), users)
		_, err := service.UpdateUserAccess(context.Background(), id.String(), input, uuid.New())
		if !errors.Is(err, ErrInvalidInput) || users.writes != 0 {
			t.Fatalf("unassignable grant must fail before writes: input=%+v, err=%v, writes=%d", input, err, users.writes)
		}
	}
}

// A save touches only the systems whose roles changed, so its cost does not
// grow with the number of registered systems.
func TestSaveUserAccessWritesOnlyChangedSystems(t *testing.T) {
	id := uuid.New()
	users := &savingUserLookup{testUserLookup: testUserLookup{user: &model.User{
		ID: id.String(), Username: "person", ClientRoles: map[string][]string{},
	}}}
	service := NewService(newTestRBACRepository(), users)
	input := UpdateUserAccessRequest{ClientRoles: map[string][]string{"data-statistics": {"document_viewer"}}}
	if _, err := service.UpdateUserAccess(context.Background(), id.String(), input, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(users.clientWrites, []string{"data-statistics"}) {
		t.Fatalf("first save wrote %v", users.clientWrites)
	}
	users.clientWrites = nil
	if _, err := service.UpdateUserAccess(context.Background(), id.String(), input, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if len(users.clientWrites) != 0 {
		t.Fatalf("saving the same access again wrote %v", users.clientWrites)
	}
}
