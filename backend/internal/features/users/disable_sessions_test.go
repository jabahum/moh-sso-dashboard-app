package users

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	models "github.com/moh-sso-dashboard/internal/model"
)

type sessionEndingRepository struct {
	statusRepository
	ended chan string
}

func (r *sessionEndingRepository) EndUserSessions(_ context.Context, userID string) error {
	r.ended <- userID
	return nil
}

// Disabling a person, by either service path, ends every session they hold,
// offline sessions included; enabling ends none.
func TestDisablingAUserEndsTheirSessions(t *testing.T) {
	actor := uuid.New()
	disabled, enabled := false, true
	for _, path := range []string{"status", "profile", "enable"} {
		t.Run(path, func(t *testing.T) {
			target := uuid.New()
			repo := &sessionEndingRepository{statusRepository: statusRepository{user: models.User{ID: target.String(), Enabled: path != "enable"}}, ended: make(chan string, 1)}
			service := NewService(repo, nil)
			var err error
			switch path {
			case "status":
				_, err = service.SetUserEnabledAndInvite(context.Background(), target, false, actor)
			case "profile":
				_, _, err = service.UpdateUserAndInvite(context.Background(), UpdateUserRequest{ID: target.String(), Enabled: &disabled}, actor)
			case "enable":
				_, _, err = service.UpdateUserAndInvite(context.Background(), UpdateUserRequest{ID: target.String(), Enabled: &enabled}, actor)
			}
			if err != nil {
				t.Fatal(err)
			}
			select {
			case id := <-repo.ended:
				if path == "enable" || id != target.String() {
					t.Fatalf("ended sessions of %q on %s", id, path)
				}
			case <-time.After(2 * time.Second):
				if path != "enable" {
					t.Fatal("disabled user's sessions were not ended")
				}
			}
		})
	}
}
