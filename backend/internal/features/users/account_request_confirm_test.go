package users

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/config"
	models "github.com/moh-sso-dashboard/internal/model"
)

type queuedMail struct{ sent []models.Message }

func (q *queuedMail) Queue(_ context.Context, msg models.Message) error {
	q.sent = append(q.sent, msg)
	return nil
}

// confirmingFixture: a portal that emails a link to confirm each request.
func confirmingFixture() (accountRequestFixture, *queuedMail) {
	f := newAccountRequestFixture()
	cfg := &config.Config{}
	cfg.FrontendBaseURL = "https://portal.example/"
	cfg.AccountRequestEmailConfirmation = true
	cfg.Notification.SystemAdminEmail = "alerts@health.example"
	f.service.cfg = cfg
	mail := &queuedMail{}
	f.service.SetAccountRequestMailer(mail)
	return f, mail
}

// tokenFrom reads the token out of the link in a confirmation email.
func tokenFrom(t *testing.T, msg models.Message) string {
	t.Helper()
	link, _ := msg.TemplateData["ActionURL"].(string)
	parsed, err := url.Parse(link)
	if err != nil || parsed.Path != "/request-account/confirm" || parsed.Query().Get("token") == "" {
		t.Fatalf("confirmation link %q", link)
	}
	return parsed.Query().Get("token")
}

func TestARequestReachesReviewersOnlyOnceItsAddressIsConfirmed(t *testing.T) {
	ctx := context.Background()
	f, mail := confirmingFixture()
	if err := f.service.SubmitAccountRequest(ctx, validAccountRequest()); err != nil {
		t.Fatal(err)
	}
	// Stored, unseen by reviewers, nobody told; the address gets the link.
	if len(f.store.requests) != 1 || f.store.requests[0].Status != AccountRequestUnconfirmed {
		t.Fatalf("stored %+v", f.store.requests)
	}
	if listed, _ := f.service.ListAccountRequests(ctx, ""); len(listed) != 0 {
		t.Fatalf("reviewers see an unconfirmed request: %+v", listed)
	}
	if len(f.notes.sent) != 0 {
		t.Fatalf("admins told before confirmation: %+v", f.notes.sent)
	}
	if len(mail.sent) != 1 || mail.sent[0].To[0].Email != "grace.akello@example.org" {
		t.Fatalf("confirmation email: %+v", mail.sent)
	}
	// Nothing the requester typed but the address goes into the email.
	for key, value := range mail.sent[0].TemplateData {
		if text, ok := value.(string); ok && (strings.Contains(text, "Grace") || strings.Contains(text, "Akello")) {
			t.Fatalf("email %s repeats the typed name: %q", key, text)
		}
	}
	token := tokenFrom(t, mail.sent[0])
	if strings.Contains(f.store.requests[0].ConfirmTokenHash, token) {
		t.Fatal("the token is stored as given, not hashed")
	}

	if err := f.service.ConfirmAccountRequest(ctx, token); err != nil {
		t.Fatal(err)
	}
	if f.store.requests[0].Status != AccountRequestPending || len(f.notes.sent) != 1 || !emailed(f.notes.sent[0]) {
		t.Fatalf("after confirming: %+v, %d notices", f.store.requests[0], len(f.notes.sent))
	}
	// The link works once.
	if err := f.service.ConfirmAccountRequest(ctx, token); !errors.Is(err, ErrAccountRequestLinkInvalid) {
		t.Fatalf("second use: %v", err)
	}
	if err := f.service.ConfirmAccountRequest(ctx, "made-up"); !errors.Is(err, ErrAccountRequestLinkInvalid) {
		t.Fatalf("made-up token: %v", err)
	}
}

func TestOnlyTheNewestConfirmationLinkWorks(t *testing.T) {
	ctx := context.Background()
	f, mail := confirmingFixture()
	for range 2 {
		if err := f.service.SubmitAccountRequest(ctx, validAccountRequest()); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.store.requests) != 1 || len(mail.sent) != 2 {
		t.Fatalf("%d stored, %d emails", len(f.store.requests), len(mail.sent))
	}
	if err := f.service.ConfirmAccountRequest(ctx, tokenFrom(t, mail.sent[0])); !errors.Is(err, ErrAccountRequestLinkInvalid) {
		t.Fatalf("older link: %v", err)
	}
	if err := f.service.ConfirmAccountRequest(ctx, tokenFrom(t, mail.sent[1])); err != nil {
		t.Fatalf("newest link: %v", err)
	}
}

func TestAnExpiredConfirmationLinkFailsAndIsCleanedUp(t *testing.T) {
	ctx := context.Background()
	f, mail := confirmingFixture()
	if err := f.service.SubmitAccountRequest(ctx, validAccountRequest()); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Minute)
	f.store.requests[0].ConfirmExpiresAt = &past
	if err := f.service.ConfirmAccountRequest(ctx, tokenFrom(t, mail.sent[0])); !errors.Is(err, ErrAccountRequestLinkInvalid) {
		t.Fatalf("expired link: %v", err)
	}
	other := validAccountRequest()
	other.Email = "someone.else@example.org"
	if err := f.service.SubmitAccountRequest(ctx, other); err != nil {
		t.Fatal(err)
	}
	for _, request := range f.store.requests {
		if request.Email == "grace.akello@example.org" {
			t.Fatal("the expired request was kept")
		}
	}
}

// Confirming while a request for the same address already waits confirms
// nothing new, says nothing different, and tells nobody again.
func TestConfirmingWhileARequestWaitsChangesNothing(t *testing.T) {
	ctx := context.Background()
	f, mail := confirmingFixture()
	for range 2 {
		if err := f.service.SubmitAccountRequest(ctx, validAccountRequest()); err != nil {
			t.Fatal(err)
		}
		if err := f.service.ConfirmAccountRequest(ctx, tokenFrom(t, mail.sent[len(mail.sent)-1])); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.store.requests) != 1 || len(f.notes.sent) != 1 {
		t.Fatalf("%d stored, %d notices; want one each", len(f.store.requests), len(f.notes.sent))
	}
}

func TestTheFormIsToldToAskForConfirmation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name    string
		confirm bool
	}{{"with a mailer", true}, {"without one", false}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAccountRequestFixture()
			if tc.confirm {
				f, _ = confirmingFixture()
			}
			router := gin.New()
			handler := NewHandler(f.service, nil, nil)
			router.POST("/account-requests", handler.SubmitAccountRequest)
			router.POST("/account-requests/confirm", handler.ConfirmAccountRequest)
			body, _ := json.Marshal(validAccountRequest())
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/account-requests", strings.NewReader(string(body))))
			var reply struct {
				Data struct {
					ConfirmEmail bool `json:"confirmEmail"`
				} `json:"data"`
			}
			_ = json.Unmarshal(recorder.Body.Bytes(), &reply)
			if recorder.Code != http.StatusAccepted || reply.Data.ConfirmEmail != tc.confirm {
				t.Fatalf("%d %s", recorder.Code, recorder.Body.String())
			}
			recorder = httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/account-requests/confirm", strings.NewReader(`{"token":"made-up"}`)))
			if recorder.Code != http.StatusGone || !strings.Contains(recorder.Body.String(), "ACCOUNT_REQUEST_LINK_INVALID") {
				t.Fatalf("bad link: %d %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

// ACCOUNT_REQUEST_EMAIL_CONFIRMATION=false sends requests straight to review,
// with no confirmation email, even when email is set up.
func TestEmailConfirmationCanBeTurnedOff(t *testing.T) {
	ctx := context.Background()
	f, mail := confirmingFixture()
	f.service.cfg.AccountRequestEmailConfirmation = false
	if err := f.service.SubmitAccountRequest(ctx, validAccountRequest()); err != nil {
		t.Fatal(err)
	}
	if len(mail.sent) != 0 || len(f.store.requests) != 1 || f.store.requests[0].Status != AccountRequestPending || len(f.notes.sent) != 1 {
		t.Fatalf("%d emails, stored %+v, %d notices", len(mail.sent), f.store.requests, len(f.notes.sent))
	}
}
