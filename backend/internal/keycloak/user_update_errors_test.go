package keycloak

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/moh-sso-dashboard/internal/model"
)

// Keycloak's 409 (email taken) and 404 (no such user) on update and delete
// come back as the errors the portal answers 409 and 404 for.
func TestUserUpdateAndDeleteReportConflictAndNotFound(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		want   error
	}{
		{"email taken", http.StatusConflict, ErrUserConflict},
		{"no such user", http.StatusNotFound, ErrUserNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/realms/test/protocol/openid-connect/token":
					_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fixture-token", "expires_in": 300})
				case r.URL.Path == "/admin/realms/test/users/u1" && r.Method == http.MethodGet:
					_ = json.NewEncoder(w).Encode(map[string]any{"id": "u1", "username": "ada"})
				case r.URL.Path == "/admin/realms/test/users/u1":
					w.WriteHeader(c.status)
					_, _ = w.Write([]byte(`{"errorMessage":"fixture"}`))
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusTeapot)
				}
			}))
			defer server.Close()
			client := NewAdminClient(server.URL, "test", "fixture-admin", "fixture-secret")
			if err := client.UpdateUser(&model.User{ID: "u1", Email: "taken@example.invalid"}); !errors.Is(err, c.want) {
				t.Fatalf("update: %v, want %v", err, c.want)
			}
			if c.status == http.StatusNotFound {
				if err := client.DeleteUser("u1"); !errors.Is(err, ErrUserNotFound) {
					t.Fatalf("delete: %v", err)
				}
			}
		})
	}
}
