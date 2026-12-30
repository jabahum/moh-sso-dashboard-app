package clients

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	db "github.com/moh-sso-dashboard/internal/db/sqlc"
	"github.com/moh-sso-dashboard/internal/keycloak"
	logger "github.com/moh-sso-dashboard/internal/log"
	"github.com/moh-sso-dashboard/internal/model"
)

type deleteRepo struct {
	Repository
	client  *model.Client
	deleted []uuid.UUID
}

func (r *deleteRepo) GetClientByID(uuid.UUID) (*model.Client, error) { return r.client, nil }
func (r *deleteRepo) DeleteClient(id uuid.UUID) error {
	r.deleted = append(r.deleted, id)
	return nil
}

type registry map[string]bool

func (r registry) IsSystemRegistered(_ context.Context, clientID string) (bool, error) {
	return r[clientID], nil
}

// A client the portal still registers as a system is not deleted.
func TestDeleteClientRefusesRegisteredSystems(t *testing.T) {
	id := uuid.New()
	repo := &deleteRepo{client: &model.Client{ID: id.String(), ClientID: "clims"}}
	service := &Service{repo: repo}
	service.SetSystemRegistry(registry{"clims": true})
	if err := service.DeleteClient(context.Background(), id, uuid.New()); !errors.Is(err, ErrClientRegisteredAsSystem) {
		t.Fatalf("want ErrClientRegisteredAsSystem, got %v", err)
	}
	if len(repo.deleted) != 0 {
		t.Fatal("registered client was deleted")
	}

	service.SetSystemRegistry(registry{})
	if err := service.DeleteClient(context.Background(), id, uuid.New()); err != nil {
		t.Fatalf("unregistered client: %v", err)
	}
	if len(repo.deleted) != 1 || repo.deleted[0] != id {
		t.Fatalf("unregistered client not deleted: %v", repo.deleted)
	}
}

type deleteStore struct {
	db.Store
	deleted []uuid.UUID
	err     error
}

func (s *deleteStore) DeleteClient(_ context.Context, id uuid.UUID) error {
	s.deleted = append(s.deleted, id)
	return s.err
}

// Keycloak's DELETE /clients/{id} takes the internal UUID. The repository
// used to send the readable client ID, and skipped Keycloak when the client
// had no local row.
func TestDeleteClientRemovesTheKeycloakClientByItsUUID(t *testing.T) {
	id := uuid.New()
	var mu sync.Mutex
	var deletes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/realms/test/protocol/openid-connect/token" {
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fixture", "expires_in": 300})
			return
		}
		if r.Method == http.MethodDelete && r.URL.Path == "/admin/realms/test/clients/"+id.String() {
			mu.Lock()
			deletes = append(deletes, r.URL.Path)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	store := &deleteStore{}
	repo := &sqlcClientRepository{keycloakClient: keycloak.NewAdminClient(server.URL, "test", "fixture-admin", "fixture-secret"), db: store}
	if err := repo.DeleteClient(id); err != nil {
		t.Fatalf("DeleteClient: %v", err)
	}
	if len(deletes) != 1 {
		t.Fatalf("expected one Keycloak delete by UUID, got %v", deletes)
	}
	if len(store.deleted) != 1 || store.deleted[0] != id {
		t.Fatalf("local row not removed: %v", store.deleted)
	}
}

// Once Keycloak has deleted the client the delete is done, even if removing
// the portal's own row fails: reporting failure would skip the audit entry,
// and a retry could never succeed because the Keycloak client is gone.
func TestDeleteClientIsDoneOnceKeycloakHasDeletedIt(t *testing.T) {
	id := uuid.New()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/realms/test/protocol/openid-connect/token" {
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fixture", "expires_in": 300})
			return
		}
		if r.Method == http.MethodDelete && r.URL.Path == "/admin/realms/test/clients/"+id.String() {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	store := &deleteStore{err: errors.New("database unavailable")}
	repo := NewClientRepository(keycloak.NewAdminClient(server.URL, "test", "fixture-admin", "fixture-secret"), nil, store, logger.Logger{})
	if err := repo.DeleteClient(id); err != nil {
		t.Fatalf("DeleteClient reported failure after Keycloak deleted the client: %v", err)
	}
	if len(store.deleted) != 1 {
		t.Fatalf("local row removal not attempted: %v", store.deleted)
	}
}
