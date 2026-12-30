package users

import (
	"context"
	"testing"
	"time"

	"github.com/moh-sso-dashboard/internal/config"
	models "github.com/moh-sso-dashboard/internal/model"
	"github.com/moh-sso-dashboard/internal/ratelimit"
)

func emailed(notification models.Notification) bool {
	for _, delivery := range notification.Deliveries {
		if delivery.Channel == models.NotificationChannelEmail {
			return true
		}
	}
	return false
}

// A burst of requests sends admins one email; each request still gets its
// in-app notification. After a quiet hour the next request is emailed again.
func TestAccountRequestEmailsAreSentOncePerHour(t *testing.T) {
	ctx := context.Background()
	f := newAccountRequestFixture()
	cfg := &config.Config{}
	cfg.Notification.SystemAdminEmail = "alerts@health.example"
	f.service.cfg = cfg
	for _, email := range []string{"first@example.org", "second@example.org", "third@example.org"} {
		request := validAccountRequest()
		request.Email = email
		if err := f.service.SubmitAccountRequest(ctx, request); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.notes.sent) != 3 {
		t.Fatalf("%d notifications, want one per request", len(f.notes.sent))
	}
	if !emailed(f.notes.sent[0]) || emailed(f.notes.sent[1]) || emailed(f.notes.sent[2]) {
		t.Fatal("only the first request of the hour is emailed")
	}

	for _, request := range f.store.requests {
		request.CreatedAt = time.Now().Add(-2 * time.Hour)
	}
	later := validAccountRequest()
	later.Email = "later@example.org"
	if err := f.service.SubmitAccountRequest(ctx, later); err != nil {
		t.Fatal(err)
	}
	if !emailed(f.notes.sent[3]) {
		t.Fatal("a request after a quiet hour was not emailed")
	}
}

// Decided requests are deleted after the retention period; pending ones stay
// however old they are.
func TestOldDecidedAccountRequestsAreDeleted(t *testing.T) {
	ctx := context.Background()
	f := newAccountRequestFixture()
	longAgo, recently := time.Now().Add(-200*24*time.Hour), time.Now().Add(-10*24*time.Hour)
	f.store.requests = []*AccountRequest{
		{ID: "old-rejected", Status: AccountRequestRejected, ReviewedAt: &longAgo, CreatedAt: longAgo},
		{ID: "recent-approved", Status: AccountRequestApproved, ReviewedAt: &recently, CreatedAt: recently},
		{ID: "old-pending", Email: "waiting@example.org", Status: AccountRequestPending, CreatedAt: longAgo},
	}
	if err := f.service.SubmitAccountRequest(ctx, validAccountRequest()); err != nil {
		t.Fatal(err)
	}
	kept := map[string]bool{}
	for _, request := range f.store.requests {
		kept[request.ID] = true
	}
	if kept["old-rejected"] || !kept["recent-approved"] || !kept["old-pending"] || len(kept) != 3 {
		t.Fatalf("kept %v", kept)
	}
}

func TestAccountRequestsAreLimitedPerDay(t *testing.T) {
	policy := ratelimit.AccountRequestDailyPolicy()
	if policy.Window != 24*time.Hour || policy.Limit != 10 || policy.Name == "account-request-submit" {
		t.Fatalf("daily policy %+v", policy)
	}
}
