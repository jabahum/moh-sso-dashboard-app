package keycloak

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestEmailedLinksLastLongerForInvitesThanResets(t *testing.T) {
	var mu sync.Mutex
	lifespans := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/realms/test/protocol/openid-connect/token" {
			json.NewEncoder(w).Encode(map[string]any{"access_token": "fixture", "expires_in": 300})
			return
		}
		var actions []string
		_ = json.NewDecoder(r.Body).Decode(&actions)
		key := r.URL.Path
		if len(actions) > 0 {
			key = actions[len(actions)-1]
			if len(actions) == 2 {
				key = "onboarding"
			}
		}
		mu.Lock()
		lifespans[key] = r.URL.Query().Get("lifespan")
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	send := func(client *KeyAdminClient) map[string]string {
		lifespans = map[string]string{}
		ctx := context.Background()
		for _, err := range []error{
			client.SendUserOnboardingEmail(ctx, "u1"),
			client.SendUserVerificationEmail(ctx, "u1"),
			client.SendUserPasswordResetEmail(ctx, "u1"),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
		return lifespans
	}

	got := send(NewAdminClient(server.URL, "test", "fixture-admin", "fixture-secret"))
	want := map[string]string{"onboarding": "259200", "VERIFY_EMAIL": "259200", "UPDATE_PASSWORD": "43200"}
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("default %s link lifespan = %q, want %q (all: %v)", key, got[key], value, got)
		}
	}

	got = send(NewAdminClient(server.URL, "test", "fixture-admin", "fixture-secret").WithInviteLinkLifespan(7 * 24 * time.Hour))
	if got["onboarding"] != "604800" || got["VERIFY_EMAIL"] != "604800" || got["UPDATE_PASSWORD"] != "43200" {
		t.Fatalf("configured lifespans: %v", got)
	}
}
