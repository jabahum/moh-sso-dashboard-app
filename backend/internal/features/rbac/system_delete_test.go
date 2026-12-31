package rbac

import (
	"context"
	"errors"
	"testing"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/keycloak"
)

type deleteTestRepository struct {
	testRBACRepository
	deleted []string
	err     error
}

func (r *deleteTestRepository) DeleteSystem(_ context.Context, clientID, _, _ string, _ bool) error {
	if r.err != nil {
		return r.err
	}
	r.deleted = append(r.deleted, clientID)
	return nil
}

type fakeClientRemover struct {
	clients map[string]string // clientId -> internal UUID
	deleted []string
	fail    error
}

func (f *fakeClientRemover) GetClientByClientID(clientID string) (*keycloak.ClientInfo, error) {
	id, ok := f.clients[clientID]
	if !ok {
		return nil, nil
	}
	return &keycloak.ClientInfo{ID: id, ClientID: clientID}, nil
}

func (f *fakeClientRemover) DeleteClient(id string) error {
	if f.fail != nil {
		return f.fail
	}
	f.deleted = append(f.deleted, id)
	return nil
}

func TestDeleteSystemRules(t *testing.T) {
	ctx := context.Background()
	admin := authz.Context{UserID: "admin", Permissions: []authz.Permission{authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite, authz.PermissionClientsWrite}}
	registryAdmin := authz.Context{UserID: "admin", Permissions: []authz.Permission{authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite}}
	valid := DeleteSystemInput{ConfirmClientID: "old-app", Reason: "replaced"}

	cases := map[string]struct {
		input DeleteSystemInput
		actor authz.Context
		want  error
	}{
		"wrong confirmation":           {DeleteSystemInput{ConfirmClientID: "old", Reason: "replaced"}, admin, ErrInvalidInput},
		"no reason":                    {DeleteSystemInput{ConfirmClientID: "old-app"}, admin, ErrInvalidInput},
		"configure only":               {valid, authz.Context{UserID: "a", Permissions: []authz.Permission{authz.PermissionRBACWrite}}, ErrLifecycleForbidden},
		"approve only":                 {valid, authz.Context{UserID: "a", Permissions: []authz.Permission{authz.PermissionRBACRolesWrite}}, ErrLifecycleForbidden},
		"keycloak unset":               {DeleteSystemInput{ConfirmClientID: "old-app", Reason: "replaced", DeleteKeycloakClient: true}, admin, ErrInvalidInput},
		"client without clients:write": {DeleteSystemInput{ConfirmClientID: "old-app", Reason: "replaced", DeleteKeycloakClient: true}, registryAdmin, ErrKeycloakClientForbidden},
	}
	for name, tc := range cases {
		repo := &deleteTestRepository{}
		service := NewService(repo, &testUserLookup{})
		if _, err := service.DeleteSystem(ctx, "old-app", tc.input, tc.actor); !errors.Is(err, tc.want) {
			t.Fatalf("%s: want %v, got %v", name, tc.want, err)
		}
		if len(repo.deleted) != 0 {
			t.Fatalf("%s: system was deleted", name)
		}
	}

	// Registry only: Keycloak is not touched.
	repo := &deleteTestRepository{}
	remover := &fakeClientRemover{clients: map[string]string{"old-app": "kc-uuid-1"}}
	service := NewService(repo, &testUserLookup{})
	service.SetKeycloakClientRemover(remover)
	result, err := service.DeleteSystem(ctx, "old-app", valid, admin)
	if err != nil || result.KeycloakClientDeleted || len(remover.deleted) != 0 || len(repo.deleted) != 1 {
		t.Fatalf("registry-only delete: result %+v err %v keycloak %v", result, err, remover.deleted)
	}

	// With the Keycloak client: deleted by its internal UUID.
	withClient := valid
	withClient.DeleteKeycloakClient = true
	result, err = service.DeleteSystem(ctx, "old-app", withClient, admin)
	if err != nil || !result.KeycloakClientDeleted || len(remover.deleted) != 1 || remover.deleted[0] != "kc-uuid-1" {
		t.Fatalf("keycloak delete: result %+v err %v deleted %v", result, err, remover.deleted)
	}

	// A Keycloak failure keeps the registry delete and says what is left.
	remover.fail = errors.New("keycloak down")
	result, err = service.DeleteSystem(ctx, "old-app", withClient, admin)
	if err != nil || result.KeycloakClientDeleted || result.KeycloakClientError == "" {
		t.Fatalf("keycloak failure: result %+v err %v", result, err)
	}

	// A refused registry delete never reaches Keycloak.
	remover.fail, remover.deleted = nil, nil
	refused := NewService(&deleteTestRepository{err: ErrSystemNotRetired}, &testUserLookup{})
	refused.SetKeycloakClientRemover(remover)
	if _, err := refused.DeleteSystem(ctx, "old-app", withClient, admin); !errors.Is(err, ErrSystemNotRetired) || len(remover.deleted) != 0 {
		t.Fatalf("refused delete: err %v keycloak %v", err, remover.deleted)
	}
}
