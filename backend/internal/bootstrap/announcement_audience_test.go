package bootstrap

import (
	"context"
	"testing"
	"time"

	"github.com/moh-sso-dashboard/internal/keycloak"
	models "github.com/moh-sso-dashboard/internal/model"
)

// Resolving an audience reuses one realm-wide lookup for every user it asks
// about, and looks again once the window has passed.
func TestAnnouncementAudienceReusesOneLookup(t *testing.T) {
	var lists, indexes int
	audience := newAnnouncementAudience(
		func(context.Context) ([]models.User, error) {
			lists++
			return []models.User{{ID: "u1", Email: "a@example.org"}, {ID: "u2"}}, nil
		},
		func(context.Context) (map[string][]keycloak.ClientAccess, error) {
			indexes++
			return map[string][]keycloak.ClientAccess{"u1": {{ID: "c1", ClientID: "clims"}}}, nil
		},
	)
	now := time.Unix(1_000, 0)
	audience.now = func() time.Time { return now }
	ctx := context.Background()

	for range 50 {
		if _, err := audience.ClientAccess(ctx, "u2"); err != nil {
			t.Fatal(err)
		}
	}
	held, err := audience.ClientAccess(ctx, "u1")
	if err != nil || len(held) != 1 || held[0].ClientID != "clims" {
		t.Fatalf("u1 access %v, err %v", held, err)
	}
	if user, ok, err := audience.User(ctx, "u1"); err != nil || !ok || user.Email != "a@example.org" {
		t.Fatalf("user %+v ok %v err %v", user, ok, err)
	}
	if _, ok, _ := audience.User(ctx, "missing"); ok {
		t.Fatal("an unknown user must fall through to Keycloak")
	}
	if all, _ := audience.Users(ctx); len(all) != 2 {
		t.Fatalf("users %v", all)
	}
	if lists != 1 || indexes != 1 {
		t.Fatalf("lists=%d indexes=%d, want one each", lists, indexes)
	}

	now = now.Add(announcementAudienceTTL)
	_, _ = audience.ClientAccess(ctx, "u1")
	_, _, _ = audience.User(ctx, "u1")
	if lists != 2 || indexes != 2 {
		t.Fatalf("after the window: lists=%d indexes=%d, want two each", lists, indexes)
	}
}
