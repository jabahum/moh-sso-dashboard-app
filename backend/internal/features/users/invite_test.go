package users

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	models "github.com/moh-sso-dashboard/internal/model"
)

func TestCreateUserSendsOneInviteUnlessAskedNotTo(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		name      string
		send      *bool
		inviteErr error
		want      string
		emails    int
	}{
		{"left out (imports, older clients)", nil, nil, InviteSent, 1},
		{"asked for", &yes, nil, InviteSent, 1},
		{"declined", &no, nil, InviteNotRequested, 0},
		{"email fails", &yes, errors.New("SMTP down"), InviteFailed, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &importRepository{inviteErr: tc.inviteErr}
			user, invite, err := NewService(repo, nil).CreateUserAndInvite(context.Background(), CreateUserRequest{
				Username: "jane", Email: "jane@example.org", SendInvite: tc.send,
			}, uuid.New())
			if err != nil || user == nil || user.ID == "" {
				t.Fatalf("the account must exist whatever the email does: %+v %v", user, err)
			}
			if invite != tc.want || len(repo.invites) != tc.emails {
				t.Fatalf("invite=%q emails=%d, want %q and %d", invite, len(repo.invites), tc.want, tc.emails)
			}
			if tc.emails == 1 && repo.invites[0] != user.ID {
				t.Fatalf("emailed %q, created %q", repo.invites[0], user.ID)
			}
		})
	}
}

func TestImportsEmailEachNewAccountOnce(t *testing.T) {
	t.Run("background job", func(t *testing.T) {
		repo := &importRepository{users: []models.User{{ID: uuid.NewString(), Username: "existing", Email: "existing@example.org"}}}
		store := newMemoryImportJobs()
		service, job, _ := queueTestImport(t, repo, store, validImport+"existing,existing@example.org,Old,Account\n")
		if _, err := (&ImportWorker{Service: service}).RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		result, _ := store.Get(context.Background(), job.ActorID, job.ID, 0, 50)
		if result.Created != 2 || result.Skipped != 1 || len(repo.invites) != 2 {
			t.Fatalf("created %d, emailed %d", result.Created, len(repo.invites))
		}
		for _, row := range result.Rows {
			switch row.Username {
			case "existing":
				if row.Status != "exists" {
					t.Fatalf("existing account: %+v", row)
				}
			default:
				if row.Message != "Account created; emailed a link to set a password" {
					t.Fatalf("row message: %+v", row)
				}
			}
		}
	})
	t.Run("background job, email fails", func(t *testing.T) {
		repo := &importRepository{inviteErr: errors.New("SMTP down")}
		store := newMemoryImportJobs()
		service, job, _ := queueTestImport(t, repo, store, validImport)
		if _, err := (&ImportWorker{Service: service}).RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		result, _ := store.Get(context.Background(), job.ActorID, job.ID, 0, 50)
		if result.Created != 2 || result.Failed != 0 || result.Status != "completed" {
			t.Fatalf("an email failure must not fail the account: %+v", result)
		}
		if result.Rows[0].Message != "Account created, but the email to set a password could not be sent; resend it from the Users page" {
			t.Fatalf("row message: %q", result.Rows[0].Message)
		}
	})
	t.Run("batch API", func(t *testing.T) {
		repo := &importRepository{}
		service := NewService(repo, nil)
		req := ImportUsersRequest{CSV: validImport}
		preview, err := service.PreviewUserImport(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		req.ReviewToken = preview.ReviewToken
		for !preview.Done {
			preview, err = service.ImportUsers(context.Background(), req, uuid.New())
			if err != nil {
				t.Fatal(err)
			}
			req.Offset = preview.NextOffset
		}
		if len(repo.writes) != 2 || len(repo.invites) != 2 {
			t.Fatalf("created %d, emailed %d", len(repo.writes), len(repo.invites))
		}
	})
}

// enableRepository is an account that can be enabled and emailed.
type enableRepository struct {
	statusRepository
	invites   []string
	inviteErr error
}

func (r *enableRepository) SendUserOnboardingEmail(_ context.Context, userID string) error {
	r.invites = append(r.invites, userID)
	return r.inviteErr
}

func TestADisabledNewAccountIsInvitedWhenEnabled(t *testing.T) {
	repo := &importRepository{}
	no := false
	_, invite, err := NewService(repo, nil).CreateUserAndInvite(context.Background(), CreateUserRequest{
		Username: "jane", Email: "jane@example.org", Enabled: &no,
	}, uuid.New())
	if err != nil || invite != InviteDeferred || len(repo.invites) != 0 {
		t.Fatalf("Keycloak refuses to email a disabled account, so the invite waits: %q %d %v", invite, len(repo.invites), err)
	}

	waiting := func() models.User {
		return models.User{ID: uuid.NewString(), Email: "jane@example.org", Enabled: false, RequirePwdChange: true}
	}
	for _, tc := range []struct {
		name      string
		user      models.User
		enable    bool
		inviteErr error
		want      string
		emails    int
	}{
		{"never set a password", waiting(), true, nil, InviteSent, 1},
		{"email fails", waiting(), true, errors.New("SMTP down"), InviteFailed, 1},
		{"already set a password", models.User{ID: uuid.NewString(), Email: "a@example.org", RequirePwdChange: false}, true, nil, "", 0},
		{"no email address", models.User{ID: uuid.NewString(), RequirePwdChange: true}, true, nil, "", 0},
		{"disabling", models.User{ID: uuid.NewString(), Email: "a@example.org", Enabled: true, RequirePwdChange: true}, false, nil, "", 0},
	} {
		for _, path := range []string{"enable switch", "edit form"} {
			t.Run(tc.name+" via "+path, func(t *testing.T) {
				repo := &enableRepository{statusRepository: statusRepository{user: tc.user}, inviteErr: tc.inviteErr}
				service := NewService(repo, nil)
				id := uuid.MustParse(tc.user.ID)
				var invite string
				var err error
				if path == "enable switch" {
					invite, err = service.SetUserEnabledAndInvite(context.Background(), id, tc.enable, uuid.New())
				} else {
					enable := tc.enable
					_, invite, err = service.UpdateUserAndInvite(context.Background(), UpdateUserRequest{ID: tc.user.ID, Enabled: &enable}, uuid.New())
				}
				if err != nil || invite != tc.want || len(repo.invites) != tc.emails {
					t.Fatalf("invite=%q emails=%d err=%v, want %q and %d", invite, len(repo.invites), err, tc.want, tc.emails)
				}
			})
		}
	}

	t.Run("import rows say the email waits", func(t *testing.T) {
		if got := createdImportMessage(InviteDeferred); !strings.Contains(got, "when it is enabled") {
			t.Fatal(got)
		}
	})
}
