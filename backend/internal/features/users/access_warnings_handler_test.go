package users

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/keycloak"
)

// The client-role endpoints keep their success status (204 with nothing to
// report) and return 200 with a "warnings" array when access removal or a
// restore did not fully succeed.
func TestClientRoleHandlersReturnWarnings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	user := uuid.New()
	body := `{"clientId":"clims","clientUuid":"` + climsUUID + `","roles":["clims_access"]}`
	emptyRoles := `{"clientId":"clims","clientUuid":"` + climsUUID + `","roles":[]}`
	for _, tc := range []struct {
		name, method, path, body string
		hookErr                  error
		status                   int
	}{
		{"update with incomplete revocation", http.MethodPut, "/users/" + user.String() + "/client-roles", emptyRoles, errors.New("incomplete"), http.StatusOK},
		{"update without problems", http.MethodPut, "/users/" + user.String() + "/client-roles", emptyRoles, nil, http.StatusNoContent},
		{"remove with incomplete revocation", http.MethodDelete, "/users/" + user.String() + "/client-roles", body, errors.New("incomplete"), http.StatusOK},
		{"remove without problems", http.MethodDelete, "/users/" + user.String() + "/client-roles", body, nil, http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &clientRoleRepository{current: []keycloak.ClientRoleRep{{Name: "clims_access"}}}
			service := NewService(repo, nil)
			service.SetAccessRoleRemovalHook(&recordingRemovalHook{err: tc.hookErr})
			handler := NewHandler(service, nil, nil)
			router := gin.New()
			router.PUT("/users/:id/client-roles", handler.UpdateUserClientRoles)
			router.DELETE("/users/:id/client-roles", handler.RemoveUserClientRoles)
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			if recorder.Code != tc.status {
				t.Fatalf("status = %d, want %d; body %s", recorder.Code, tc.status, recorder.Body.String())
			}
			if tc.status == http.StatusNoContent {
				return
			}
			var envelope struct {
				Data struct {
					Warnings []struct{ Code, ClientID string } `json:"warnings"`
				} `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("body %s: %v", recorder.Body.String(), err)
			}
			if len(envelope.Data.Warnings) != 1 || envelope.Data.Warnings[0].ClientID != "clims" || envelope.Data.Warnings[0].Code == "" {
				t.Fatalf("body = %s", recorder.Body.String())
			}
		})
	}
}

// clims's name with another client's internal ID is a 400 on every client-role
// endpoint, and nothing is changed.
func TestClientRoleHandlersRefuseAClientUUIDOfAnotherClient(t *testing.T) {
	gin.SetMode(gin.TestMode)
	user := uuid.New()
	body := `{"clientId":"clims","clientUuid":"` + platformUUID + `","roles":["identity_sync"]}`
	repo := &clientRoleRepository{}
	handler := NewHandler(NewService(repo, nil), nil, nil)
	router := gin.New()
	router.PUT("/users/:id/client-roles", handler.UpdateUserClientRoles)
	router.POST("/users/:id/client-roles", handler.AddUserClientRoles)
	router.DELETE("/users/:id/client-roles", handler.RemoveUserClientRoles)
	router.GET("/users/:id/client-roles/:clientID", handler.GetUserClientRolesForClient)
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPut, "/users/" + user.String() + "/client-roles", body},
		{http.MethodPost, "/users/" + user.String() + "/client-roles", body},
		{http.MethodDelete, "/users/" + user.String() + "/client-roles", body},
		{http.MethodGet, "/users/" + user.String() + "/client-roles/clims?clientUuid=" + platformUUID, ""},
	} {
		request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "CLIENT_MISMATCH") {
			t.Fatalf("%s %s = %d %s, want 400 CLIENT_MISMATCH", tc.method, tc.path, recorder.Code, recorder.Body.String())
		}
	}
	if len(repo.targets) != 0 || len(repo.added) != 0 {
		t.Fatalf("a mismatched request reached Keycloak: targets %v, added %v", repo.targets, repo.added)
	}
}
