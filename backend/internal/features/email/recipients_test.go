package email

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"

	"github.com/gin-gonic/gin"

	rbacfeature "github.com/moh-sso-dashboard/internal/features/rbac"
	userRepository "github.com/moh-sso-dashboard/internal/features/users"
	"github.com/moh-sso-dashboard/internal/model"
)

type requestKey struct{}

// countingUsers lists users once per call and records the context it got.
// Any per-user lookup would hit the embedded nil interface and panic.
type countingUsers struct {
	userRepository.UserRepository
	users    []model.User
	err      error
	listings int
	contexts []context.Context
}

func (u *countingUsers) ListUsersWithContext(ctx context.Context) ([]model.User, error) {
	u.listings++
	u.contexts = append(u.contexts, ctx)
	return u.users, u.err
}

const doctors = "4b8e2d71-1c5a-4f0e-8a3b-9d6c2e1f7a40"

func groupRecipientService(users *countingUsers) *Service {
	service := NewService(&recordingEmail{}, nil)
	service.SetRBACRepository(groupMembers{members: map[string][]rbacfeature.GroupMember{
		nurses: {
			{UserID: "u-amina", Username: "amina", Email: "Amina@Health.example"},
			{UserID: "u-bosco", Username: "bosco", Email: "bosco@health.example"},
			{UserID: "u-chris", Username: "chris"},
		},
		doctors: {
			{UserID: "u-amina", Username: "amina", Email: "amina@health.example"},
			{UserID: "u-dora", Email: "dora@health.example"},
		},
	}})
	if users != nil {
		service.SetUserRepository(users)
	}
	return service
}

// Group members are emailed at the address stored with their membership; the
// user directory is listed once, with the request's context, to leave out
// disabled users and fill in a missing address.
func TestGroupRecipientsUseStoredEmailsAndOneUserListing(t *testing.T) {
	users := &countingUsers{users: []model.User{
		{ID: "u-amina", Username: "amina", FullName: "Amina Nakato", Email: "amina.new@health.example", Enabled: true},
		{ID: "u-bosco", Username: "bosco", Email: "bosco@health.example", Enabled: false},
		{ID: "u-chris", Username: "chris", FirstName: "Chris", LastName: "Okello", Email: "chris@health.example", Enabled: true},
	}}
	service := groupRecipientService(users)
	ctx := context.WithValue(context.Background(), requestKey{}, "request-1")

	got, err := service.ResolveGroupEmailRecipients(ctx, []string{nurses, doctors}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(got, func(i, j int) bool { return got[i].Email < got[j].Email })
	want := []model.Address{
		{Name: "Amina Nakato", Email: "amina@health.example"},
		{Name: "Chris Okello", Email: "chris@health.example"},
		{Name: "dora@health.example", Email: "dora@health.example"},
	}
	if len(got) != len(want) {
		t.Fatalf("recipients = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("recipients = %+v, want %+v", got, want)
		}
	}
	if users.listings != 1 {
		t.Fatalf("listed users %d times, want once", users.listings)
	}
	if users.contexts[0].Value(requestKey{}) != "request-1" {
		t.Fatal("the user listing did not get the request's context")
	}
}

// Without a user directory the stored addresses are used as they are; when the
// directory cannot be listed, nothing is sent rather than risk emailing
// disabled users.
func TestGroupRecipientsWithoutOrFailingUserDirectory(t *testing.T) {
	got, err := groupRecipientService(nil).ResolveGroupEmailRecipients(context.Background(), []string{nurses}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("recipients = %+v, want the two members with stored addresses", got)
	}

	failing := &countingUsers{err: errors.New("keycloak unavailable")}
	if _, err := groupRecipientService(failing).ResolveGroupEmailRecipients(context.Background(), []string{nurses}, nil); err == nil {
		t.Fatal("resolved recipients although users could not be listed")
	}
}

// One outbox list request returns at most 100 emails.
func TestOutboxListLimitIsCapped(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for query, want := range map[string]int32{"": 20, "limit=50": 50, "limit=500": 100, "limit=-1": 20} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/emails?"+query, nil)
		if limit, _ := parsePagination(c); limit != want {
			t.Fatalf("%q: limit = %d, want %d", query, limit, want)
		}
	}
}
