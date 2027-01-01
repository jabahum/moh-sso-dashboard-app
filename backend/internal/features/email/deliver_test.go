package email

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	rbacfeature "github.com/moh-sso-dashboard/internal/features/rbac"
	"github.com/moh-sso-dashboard/internal/model"
	repository "github.com/moh-sso-dashboard/internal/repository/email"
	sharedservice "github.com/moh-sso-dashboard/internal/service"
)

type recordingEmail struct {
	sharedservice.EmailService
	sent, queued []model.Message
}

func (r *recordingEmail) Send(_ context.Context, msg model.Message) error {
	r.sent = append(r.sent, msg)
	return nil
}
func (r *recordingEmail) Queue(_ context.Context, msg model.Message) error {
	r.queued = append(r.queued, msg)
	return nil
}

type groupMembers struct {
	rbacfeature.Repository
	members map[string][]rbacfeature.GroupMember
}

func (g groupMembers) ListGroupMembers(_ context.Context, id string) ([]rbacfeature.GroupMember, error) {
	return g.members[id], nil
}

const nurses = "7d3f1a52-6f1c-4c63-9a0a-2b1b6f3c9e10"

func postEmail(t *testing.T, path, body string) (*recordingEmail, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	email := &recordingEmail{}
	service := NewService(email, nil)
	service.SetRBACRepository(groupMembers{members: map[string][]rbacfeature.GroupMember{nurses: {
		{UserID: "a", Email: "amina@health.example"}, {UserID: "b", Email: "bosco@health.example"}, {UserID: "c", Email: "AMINA@health.example"},
	}}})
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", "admin-1"); c.Next() })
	handler := NewHandler(service)
	router.POST("/send", handler.Send)
	router.POST("/queue", handler.Queue)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	return email, recorder
}

// The sender, reply-to, headers and metadata are the portal's, whatever the
// request says.
func TestAdminEmailIgnoresCallerChosenSenderAndHeaders(t *testing.T) {
	email, recorder := postEmail(t, "/queue", `{"to":[{"email":"one@health.example"}],"subject":"Hi","text_body":"b",
		"from":{"email":"ps@health.example","name":"Permanent Secretary"},"reply_to":[{"email":"x@evil.example"}],
		"headers":{"X-Injected":"1"},"metadata":{"delivery_id":"11111111-1111-1111-1111-111111111111"},"id":"chosen"}`)
	if recorder.Code != http.StatusAccepted || len(email.queued) != 1 {
		t.Fatalf("status %d, queued %d", recorder.Code, len(email.queued))
	}
	msg := email.queued[0]
	if msg.From != nil || len(msg.ReplyTo) != 0 || len(msg.Headers) != 0 || msg.ID != "" {
		t.Fatalf("caller-chosen fields reached the message: %+v", msg)
	}
	if msg.Metadata["delivery_id"] != "" || msg.Metadata["source"] != "admin-email" || msg.Metadata["sent_by"] != "admin-1" {
		t.Fatalf("metadata = %v", msg.Metadata)
	}
}

// An email to a group goes to each person on their own, queued even when
// "send now" was chosen, with anyone in To, Cc and Bcc getting their own copy
// too and nobody listed twice.
func TestGroupEmailGoesToEachPersonAlone(t *testing.T) {
	email, recorder := postEmail(t, "/send", `{"to":[{"email":"lead@health.example"}],"cc":[{"email":"bosco@health.example"}],
		"bcc":[{"email":"audit@health.example"}],"to_groups":["`+nurses+`"],"subject":"Rota","text_body":"b"}`)
	if recorder.Code != http.StatusAccepted || len(email.sent) != 0 {
		t.Fatalf("status %d, sent %d: a group email must be queued", recorder.Code, len(email.sent))
	}
	if !strings.Contains(recorder.Body.String(), `"recipient_count":4`) {
		t.Fatalf("response %s, want 4 recipients", recorder.Body.String())
	}
	seen := map[string]bool{}
	for _, msg := range email.queued {
		if len(msg.To) != 1 || len(msg.Cc) != 0 || len(msg.Bcc) != 0 {
			t.Fatalf("a copy is addressed to several people: %+v", msg)
		}
		seen[strings.ToLower(msg.To[0].Email)] = true
	}
	for _, want := range []string{"lead@health.example", "bosco@health.example", "audit@health.example", "amina@health.example"} {
		if !seen[want] {
			t.Fatalf("%s got no copy (copies: %v)", want, seen)
		}
	}
}

// The outbox does not show the content of an email carrying a private link.
func TestOutboxHidesPrivateEmailContent(t *testing.T) {
	private := toOutboxMessageResponse(repository.OutboxMessage{Message: model.Message{
		TextBody: "confirm: https://portal/request-account/confirm?token=secret", HTMLBody: "<a>secret</a>",
		TemplateData: model.TemplateData{"ActionURL": "secret"}, Metadata: map[string]string{model.MessagePrivateKey: "true"},
	}})
	if !private.Message.ContentHidden || private.Message.TextBody != "" || private.Message.HTMLBody != "" || private.Message.TemplateData != nil {
		t.Fatalf("private content returned: %+v", private.Message)
	}
	plain := toOutboxMessageResponse(repository.OutboxMessage{Message: model.Message{TextBody: "hello"}})
	if plain.Message.ContentHidden || plain.Message.TextBody != "hello" {
		t.Fatalf("ordinary email changed: %+v", plain.Message)
	}
}
