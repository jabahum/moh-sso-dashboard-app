package users

import (
	"context"
	"errors"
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
