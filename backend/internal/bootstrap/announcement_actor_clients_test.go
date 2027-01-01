package bootstrap

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/moh-sso-dashboard/internal/keycloak"
)

func TestActorClientsAreReusedForAMinute(t *testing.T) {
	calls, fail := 0, false
	cache := newActorClientCache(func(context.Context, string) ([]keycloak.UserClientRoleAssignment, error) {
		calls++
		if fail {
			return nil, errors.New("keycloak down")
		}
		return []keycloak.UserClientRoleAssignment{
			{Id: "uuid-1", ClientID: "clims", Roles: []string{"viewer"}},
			{Id: "uuid-2", ClientID: "poes"},
		}, nil
	})
	now := time.Now()
	cache.now = func() time.Time { return now }
	for range 3 {
		ids, err := cache.clientIDs(context.Background(), "u-1")
		if err != nil || len(ids) != 2 || ids[0] != "uuid-1" || ids[1] != "clims" {
			t.Fatalf("ids = %v, %v", ids, err)
		}
	}
	if calls != 1 {
		t.Fatalf("asked Keycloak %d times in a minute", calls)
	}
	now = now.Add(actorClientTTL)
	fail = true
	if _, err := cache.clientIDs(context.Background(), "u-1"); err == nil || calls != 2 {
		t.Fatalf("stale entry reused or error hidden: calls=%d err=%v", calls, err)
	}
	if _, ok := cache.entries["u-1"]; !ok {
		t.Fatal("entry dropped")
	}
}
