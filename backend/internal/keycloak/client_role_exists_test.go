package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/model"
)

// Keycloak answers 409 when the client already has the role; that is
// reported as ErrClientRoleExists, not as a role created.
func TestCreateClientRoleReportsARoleThatAlreadyExists(t *testing.T) {
	id := uuid.NewString()
	for _, tc := range []struct {
		status int
		want   error
	}{
		{http.StatusCreated, nil},
		{http.StatusConflict, ErrClientRoleExists},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/realms/test/protocol/openid-connect/token" {
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fixture", "expires_in": 300})
				return
			}
			if r.Method == http.MethodPost && r.URL.Path == "/admin/realms/test/clients/"+id+"/roles" {
				w.WriteHeader(tc.status)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		err := NewAdminClient(server.URL, "test", "admin", "fixture").
			CreateClientRole(context.Background(), id, &model.CreateClientRoleRequest{Role: "clims_access"})
		server.Close()
		if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("Keycloak %d: got %v, want %v", tc.status, err, tc.want)
		}
	}
}
