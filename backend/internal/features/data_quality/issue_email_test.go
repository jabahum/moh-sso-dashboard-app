package data_quality

import (
	"context"
	"testing"

	"github.com/moh-sso-dashboard/internal/config"
	"github.com/moh-sso-dashboard/internal/model"
)

type recordingEmailService struct {
	sent   []model.Message
	queued []model.Message
}

func (r *recordingEmailService) Send(_ context.Context, msg model.Message) error {
	r.sent = append(r.sent, msg)
	return nil
}

func (r *recordingEmailService) Queue(_ context.Context, msg model.Message) error {
	r.queued = append(r.queued, msg)
	return nil
}

func TestIssueEmailsAreQueuedPerRecipientWhenDirectSendIsOff(t *testing.T) {
	emails := &recordingEmailService{}
	cfg := &config.Config{}
	cfg.Email.IssueTrackerDirect = false
	s := &service{cfg: cfg, emailService: emails}

	s.sendIssueEmail(context.Background(), model.Message{
		To:      []model.Address{{Email: "a@example.org"}, {Email: "b@example.org"}},
		Subject: "Issue resolved",
	})

	if len(emails.sent) != 0 {
		t.Fatalf("sent %d emails directly, want none", len(emails.sent))
	}
	if len(emails.queued) != 2 {
		t.Fatalf("queued %d emails, want one per recipient (2)", len(emails.queued))
	}
	for i, want := range []string{"a@example.org", "b@example.org"} {
		if got := emails.queued[i].To; len(got) != 1 || got[0].Email != want {
			t.Fatalf("queued email %d went to %v, want only %s", i, got, want)
		}
	}
}
