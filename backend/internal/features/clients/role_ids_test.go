package clients

import (
	"context"
	"encoding/json"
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

// roleIDStore holds a client created without a name: its readable client ID
// is a UUID of its own, different from its internal one.
type roleIDStore struct {
	db.Store
	readable string
}

func (s *roleIDStore) GetClientByID(_ context.Context, id uuid.UUID) (db.Client, error) {
	return db.Client{ID: id, ClientID: s.readable}, nil
}

// Role calls go to the client's internal UUID, without a lookup through the
// local table or Keycloak, so a readable ID that looks like a UUID does not
// send them to a client that does not exist.
func TestClientRoleCallsUseTheInternalUUID(t *testing.T) {
	id := uuid.New()
	var mu sync.Mutex
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/realms/test/protocol/openid-connect/token" {
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fixture", "expires_in": 300})
			return
		}
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/admin/realms/test/clients/"+id.String()+"/roles":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"name": "workforce_access"}})
		case r.Method == http.MethodPost && r.URL.Path == "/admin/realms/test/clients/"+id.String()+"/roles":
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodDelete && r.URL.Path == "/admin/realms/test/clients/"+id.String()+"/roles/extra":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	store := &roleIDStore{readable: uuid.NewString()}
	repo := NewClientRepository(keycloak.NewAdminClient(server.URL, "test", "fixture-admin", "fixture-secret"), nil, store, logger.Logger{})
	ctx := context.Background()
	roles, err := repo.ListClientRoles(ctx, id)
	if err != nil || len(roles) != 1 {
		t.Fatalf("list: %v, %v", roles, err)
	}
	if err := repo.CreateClientRole(ctx, id, &model.CreateClientRoleRequest{Role: "extra"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.DeleteClientRole(ctx, id, "extra"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	for _, call := range calls {
		if call != "GET /admin/realms/test/clients/"+id.String()+"/roles" &&
			call != "POST /admin/realms/test/clients/"+id.String()+"/roles" &&
			call != "DELETE /admin/realms/test/clients/"+id.String()+"/roles/extra" {
			t.Errorf("unexpected Keycloak call %s", call)
		}
	}
}
