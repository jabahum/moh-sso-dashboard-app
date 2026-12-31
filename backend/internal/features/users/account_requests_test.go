package users

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/config"
	"github.com/moh-sso-dashboard/internal/keycloak"
	models "github.com/moh-sso-dashboard/internal/model"
	sharedservice "github.com/moh-sso-dashboard/internal/service"
)

type memoryAccountRequests struct {
	mu       sync.Mutex
	requests []*AccountRequest
	locked   map[string]bool
}

func (m *memoryAccountRequests) Lock(_ context.Context, id string) (func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.locked[id] {
		return nil, ErrAccountRequestBusy
	}
	if m.locked == nil {
		m.locked = map[string]bool{}
	}
	m.locked[id] = true
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.locked, id)
	}, nil
}

func (m *memoryAccountRequests) Create(_ context.Context, request *AccountRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if request.Status == "" {
		request.Status = AccountRequestPending
	}
	for _, existing := range m.requests {
		if request.Status == AccountRequestPending && existing.Status == AccountRequestPending && strings.EqualFold(existing.Email, request.Email) {
			return ErrAccountRequestPending
		}
	}
	copy := *request
	copy.ID = uuid.NewString()
	copy.CreatedAt = time.Now()
	m.requests = append(m.requests, &copy)
	*request = copy
	return nil
}

func (m *memoryAccountRequests) PendingSince(_ context.Context, since time.Time, exceptID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, request := range m.requests {
		if request.Status == AccountRequestPending && request.CreatedAt.After(since) && request.ID != exceptID {
			count++
		}
	}
	return count, nil
}

func (m *memoryAccountRequests) DeleteDecidedBefore(_ context.Context, before time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.requests[:0]
	for _, request := range m.requests {
		expired := request.Status == AccountRequestUnconfirmed && request.ConfirmExpiresAt != nil && request.ConfirmExpiresAt.Before(time.Now())
		decidedLongAgo := (request.Status == AccountRequestApproved || request.Status == AccountRequestRejected) &&
			request.ReviewedAt != nil && request.ReviewedAt.Before(before)
		if !expired && !decidedLongAgo {
			kept = append(kept, request)
		}
	}
	m.requests = kept
	return nil
}

func (m *memoryAccountRequests) DeleteUnconfirmed(_ context.Context, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.requests[:0]
	for _, request := range m.requests {
		if request.Status != AccountRequestUnconfirmed || !strings.EqualFold(request.Email, email) {
			kept = append(kept, request)
		}
	}
	m.requests = kept
	return nil
}

func (m *memoryAccountRequests) Confirm(_ context.Context, tokenHash string) (*AccountRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, request := range m.requests {
		if tokenHash == "" || request.Status != AccountRequestUnconfirmed || request.ConfirmTokenHash != tokenHash ||
			request.ConfirmExpiresAt == nil || !request.ConfirmExpiresAt.After(time.Now()) {
			continue
		}
		for _, other := range m.requests {
			if other.Status == AccountRequestPending && strings.EqualFold(other.Email, request.Email) {
				m.requests = append(m.requests[:i], m.requests[i+1:]...)
				return nil, ErrAccountRequestPending
			}
		}
		request.Status, request.ConfirmTokenHash, request.ConfirmExpiresAt, request.CreatedAt = AccountRequestPending, "", nil, time.Now()
		copy := *request
		return &copy, nil
	}
	return nil, ErrAccountRequestLinkInvalid
}

func (m *memoryAccountRequests) Get(_ context.Context, id string) (*AccountRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, request := range m.requests {
		if request.ID == id {
			copy := *request
			return &copy, nil
		}
	}
	return nil, ErrAccountRequestNotFound
}

func (m *memoryAccountRequests) List(_ context.Context, status string, _ int) ([]AccountRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []AccountRequest{}
	for i := len(m.requests) - 1; i >= 0; i-- {
		if m.requests[i].Status != AccountRequestUnconfirmed && (status == "" || m.requests[i].Status == status) {
			out = append(out, *m.requests[i])
		}
	}
	return out, nil
}

func (m *memoryAccountRequests) Decide(_ context.Context, id, status, note, reviewer, userID string) (*AccountRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, request := range m.requests {
		if request.ID != id {
			continue
		}
		if request.Status != AccountRequestPending {
			return nil, ErrAccountRequestDecided
		}
		now := time.Now()
		request.Status, request.DecisionNote, request.ReviewedBy, request.UserID, request.ReviewedAt = status, note, reviewer, userID, &now
		copy := *request
		return &copy, nil
	}
	return nil, ErrAccountRequestNotFound
}

type fixedCatalog []AccountApplication

func (c fixedCatalog) AccountApplications(context.Context) ([]AccountApplication, error) {
	return c, nil
}

var testCatalog = fixedCatalog{
	{ClientID: "clims", DisplayName: "CLIMS", AccessRoles: []string{"clims_access"},
		Roles: []AccountApplicationRole{{Name: "clims_access"}, {Name: "clims_lab", DisplayName: "Lab technician"}}},
	{ClientID: "poesgo", DisplayName: "POES", AccessRoles: []string{"poesgo_access"}, Roles: []AccountApplicationRole{{Name: "poesgo_access"}}},
}

type assignment struct {
	userID, actorID, contextID string
	includeBelow               bool
}

type fakeWorkAreas struct {
	nodes    []WorkAreaNode
	assigned []assignment
	err      error
}

func (f *fakeWorkAreas) Districts(context.Context) ([]WorkAreaNode, error) { return f.nodes, nil }

func (f *fakeWorkAreas) Assign(_ context.Context, userID, actorID, contextID string, includeBelow bool) error {
	f.assigned = append(f.assigned, assignment{userID, actorID, contextID, includeBelow})
	return f.err
}

type grantRecord struct {
	userID, clientID string
	roles            []string
}

// accountRepository is the import fake, recording role grants.
type accountRepository struct {
	importRepository
	grants   []grantRecord
	grantErr error
}

func (r *accountRepository) GetUserByID(id uuid.UUID) (*models.User, error) {
	for i := range r.users {
		if r.users[i].ID == id.String() {
			return &r.users[i], nil
		}
	}
	return nil, errors.New("no such user")
}

func (r *accountRepository) ClientUUID(clientID string) (string, error) {
	return "uuid-" + clientID, nil
}

func (r *accountRepository) AddUserClientRoles(_ context.Context, userID, clientID, _ string, roles []string) error {
	r.grants = append(r.grants, grantRecord{userID, clientID, roles})
	return r.grantErr
}

type countingNotifications struct {
	sharedservice.NotificationsService
	sent []models.Notification
}

// GetNotificationPreferences: a new account has no SMS settings; the phone
// number is copied there best effort.
func (n *countingNotifications) GetNotificationPreferences(context.Context, string) (sharedservice.NotificationPreferences, error) {
	return sharedservice.NotificationPreferences{}, errors.New("no settings in tests")
}

func (n *countingNotifications) Notify(_ context.Context, notification models.Notification) (*models.Notification, error) {
	n.sent = append(n.sent, notification)
	return &notification, nil
}

type accountRequestFixture struct {
	service *Service
	repo    *accountRepository
	store   *memoryAccountRequests
	areas   *fakeWorkAreas
	notes   *countingNotifications
}

func newAccountRequestFixture() accountRequestFixture {
	f := accountRequestFixture{
		repo:  &accountRepository{},
		store: &memoryAccountRequests{},
		areas: &fakeWorkAreas{nodes: []WorkAreaNode{
			{ID: "gulu-city", Name: "Gulu City"},
			{ID: "gulu-district", Name: "Gulu District"},
			{ID: "kampala", Name: "Kampala"},
		}},
		notes: &countingNotifications{},
	}
	f.service = NewService(f.repo, f.notes)
	f.service.SetAccountRequests(f.store, testCatalog, f.areas)
	return f
}

func validAccountRequest() AccountRequestInput {
	return AccountRequestInput{
		FirstName:            "  Grace ",
		LastName:             "Akello",
		Email:                " Grace.Akello@Example.org ",
		PhoneNumber:          "+256 772 123456",
		JobTitle:             "Data officer",
		District:             "Gulu City",
		OrganisationCategory: OrganisationImplementingPartner,
		Organisation:         "Baylor Foundation Uganda (including LPHS-East & Karamoja)",
		Applications:         []string{"clims", "clims", "poesgo"},
	}
}

func TestAccountRequestIsStoredForReviewWithoutCreatingAnAccount(t *testing.T) {
	f := newAccountRequestFixture()
	ctx := context.Background()
	if err := f.service.SubmitAccountRequest(ctx, validAccountRequest()); err != nil {
		t.Fatal(err)
	}
	if len(f.repo.writes) != 0 || len(f.repo.invites) != 0 {
		t.Fatalf("a request must create nothing in Keycloak: %+v", f.repo.writes)
	}
	stored := f.store.requests[0]
	if stored.FirstName != "Grace" || stored.Email != "grace.akello@example.org" || stored.Status != AccountRequestPending {
		t.Fatalf("stored %+v", stored)
	}
	if strings.Join(stored.Applications, ",") != "clims,poesgo" {
		t.Fatalf("applications %v", stored.Applications)
	}
	if len(f.notes.sent) != 1 || f.notes.sent[0].Type != string(models.AccountRequested) || f.notes.sent[0].TargetRole != "admin" {
		t.Fatalf("administrators must be told once: %+v", f.notes.sent)
	}

	// With an admin address configured, the notice is also emailed there.
	cfg := &config.Config{}
	cfg.Notification.SystemAdminEmail = "alerts@health.example"
	emailed := newAccountRequestFixture()
	emailed.service.cfg = cfg
	second := validAccountRequest()
	if err := emailed.service.SubmitAccountRequest(ctx, second); err != nil {
		t.Fatal(err)
	}
	var email *models.NotificationDeliveryRequest
	for i, d := range emailed.notes.sent[0].Deliveries {
		if d.Channel == models.NotificationChannelEmail {
			email = &emailed.notes.sent[0].Deliveries[i]
		}
	}
	if email == nil || email.Recipient["email"] != "alerts@health.example" ||
		!strings.Contains(email.TemplateData["Details"].(string), "grace.akello@example.org") {
		t.Fatalf("account request email: %+v", emailed.notes.sent[0].Deliveries)
	}

	// Asking again while waiting is accepted without a second request or notice,
	// so the form never says whether an address already asked.
	if err := f.service.SubmitAccountRequest(ctx, validAccountRequest()); err != nil {
		t.Fatal(err)
	}
	if len(f.store.requests) != 1 || len(f.notes.sent) != 1 {
		t.Fatalf("duplicate stored: %d requests, %d notices", len(f.store.requests), len(f.notes.sent))
	}

	// A bot that fills the hidden field is accepted and dropped.
	bot := validAccountRequest()
	bot.Email, bot.Website = "bot@example.org", "http://spam.example"
	if err := f.service.SubmitAccountRequest(ctx, bot); err != nil || len(f.store.requests) != 1 {
		t.Fatalf("bot request: %v, %d stored", err, len(f.store.requests))
	}
}

func TestAccountRequestAnswersAreChecked(t *testing.T) {
	cases := map[string]struct {
		change func(*AccountRequestInput)
		want   string
	}{
		"no first name":         {func(in *AccountRequestInput) { in.FirstName = " " }, "first name is required"},
		"bad email":             {func(in *AccountRequestInput) { in.Email = "grace@localhost" }, "valid email"},
		"two addresses":         {func(in *AccountRequestInput) { in.Email = "Grace <grace@example.org>" }, "valid email"},
		"short phone":           {func(in *AccountRequestInput) { in.PhoneNumber = "0772" }, "phone number"},
		"letters in phone":      {func(in *AccountRequestInput) { in.PhoneNumber = "0772 abc 456" }, "phone number"},
		"unknown district":      {func(in *AccountRequestInput) { in.District = "Atlantis" }, "district from the list"},
		"unknown category":      {func(in *AccountRequestInput) { in.OrganisationCategory = "Other" }, "organisation category"},
		"no organisation":       {func(in *AccountRequestInput) { in.Organisation = "" }, "organisation is required"},
		"no application":        {func(in *AccountRequestInput) { in.Applications = nil }, "at least one application"},
		"unknown app":           {func(in *AccountRequestInput) { in.Applications = []string{"rbac-admin"} }, "applications from the list"},
		"overlong job":          {func(in *AccountRequestInput) { in.JobTitle = strings.Repeat("x", 101) }, "job title is too long"},
		"overlong organisation": {func(in *AccountRequestInput) { in.Organisation = strings.Repeat("x", 101) }, "organisation is too long"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newAccountRequestFixture()
			input := validAccountRequest()
			tc.change(&input)
			err := f.service.SubmitAccountRequest(context.Background(), input)
			if !errors.Is(err, ErrAccountRequestInvalid) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
			if len(f.store.requests) != 0 {
				t.Fatal("an invalid request must not be stored")
			}
		})
	}
	// A partner missing from the list can be typed in.
	f := newAccountRequestFixture()
	input := validAccountRequest()
	input.Organisation = "Reach Out Mbuya"
	if err := f.service.SubmitAccountRequest(context.Background(), input); err != nil {
		t.Fatal(err)
	}
}

func TestReviewersSeeASuggestedUsernameAndWorkArea(t *testing.T) {
	nodes := []WorkAreaNode{{ID: "gulu-city", Name: "Gulu City"}, {ID: "gulu-district", Name: "Gulu District"}, {ID: "kampala", Name: "Kampala"}, {ID: "kasese", Name: "KASESE DISTRICT"}}
	for district, want := range map[string]string{
		"Gulu City":        "gulu-city",
		"Gulu District":    "gulu-district",
		"Kampala District": "kampala",
		"Kasese District":  "kasese",
		"Lira City":        "",
		"Abim District":    "",
	} {
		got := matchDistrict(nodes, district)
		if (got == nil && want != "") || (got != nil && got.ID != want) {
			t.Fatalf("%s matched %+v, want %q", district, got, want)
		}
	}

	f := newAccountRequestFixture()
	input := validAccountRequest()
	input.Email = "o'neil+work@example.org"
	if err := f.service.SubmitAccountRequest(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	reviews, err := f.service.ListAccountRequests(context.Background(), AccountRequestPending)
	if err != nil || len(reviews) != 1 {
		t.Fatalf("%v %v", reviews, err)
	}
	if reviews[0].SuggestedUsername != "oneilwork" || reviews[0].SuggestedWorkArea == nil || reviews[0].SuggestedWorkArea.ID != "gulu-city" {
		t.Fatalf("review %+v %+v", reviews[0].SuggestedUsername, reviews[0].SuggestedWorkArea)
	}
	if _, err := f.service.ListAccountRequests(context.Background(), "everything"); !errors.Is(err, ErrAccountRequestInvalid) {
		t.Fatalf("unknown status: %v", err)
	}
}

func submitted(t *testing.T, f accountRequestFixture) *AccountRequest {
	t.Helper()
	if err := f.service.SubmitAccountRequest(context.Background(), validAccountRequest()); err != nil {
		t.Fatal(err)
	}
	return f.store.requests[len(f.store.requests)-1]
}

func approval() ApproveAccountRequestInput {
	input := ApproveAccountRequestInput{
		Username:     " Grace.Akello ",
		Applications: map[string][]string{"clims": {"clims_access", "clims_lab"}, "poesgo": {"poesgo_access"}},
		Note:         "Welcome",
	}
	input.WorkArea = &struct {
		ContextID    string `json:"contextId"`
		IncludeBelow bool   `json:"includeBelow"`
	}{ContextID: "gulu-city", IncludeBelow: true}
	return input
}

func TestApprovingCreatesTheAccountWithItsApplicationsAndEmailsTheLink(t *testing.T) {
	f := newAccountRequestFixture()
	request := submitted(t, f)
	reviewer := uuid.New()

	result, err := f.service.ApproveAccountRequest(context.Background(), request.ID, approval(), reviewer)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.repo.writes) != 1 {
		t.Fatalf("one account must be created, got %d", len(f.repo.writes))
	}
	user := f.repo.writes[0]
	if user.Username != "grace.akello" || user.Email != "grace.akello@example.org" || !user.Enabled ||
		user.FirstName != "Grace" || user.PhoneNumber == "" || user.JobTitle != "Data officer" || user.Organisation == "" {
		t.Fatalf("account %+v", user)
	}
	if len(f.repo.invites) != 1 || result.OnboardingEmail != InviteSent {
		t.Fatalf("the person must be emailed the link once: %v %q", f.repo.invites, result.OnboardingEmail)
	}
	if len(f.repo.grants) != 2 || f.repo.grants[0].clientID != "clims" || strings.Join(f.repo.grants[0].roles, ",") != "clims_access,clims_lab" ||
		f.repo.grants[1].clientID != "poesgo" || f.repo.grants[0].userID != result.UserID {
		t.Fatalf("grants %+v", f.repo.grants)
	}
	if len(f.areas.assigned) != 1 || f.areas.assigned[0] != (assignment{result.UserID, reviewer.String(), "gulu-city", true}) {
		t.Fatalf("work area %+v", f.areas.assigned)
	}
	if result.Request.Status != AccountRequestApproved || result.Request.ReviewedBy != reviewer.String() ||
		result.Request.UserID != result.UserID || result.Request.DecisionNote != "Welcome" || len(result.Unfinished) != 0 {
		t.Fatalf("result %+v", result)
	}

	// A decided request cannot be decided again.
	if _, err := f.service.ApproveAccountRequest(context.Background(), request.ID, approval(), reviewer); !errors.Is(err, ErrAccountRequestDecided) {
		t.Fatalf("approve twice: %v", err)
	}
	if _, err := f.service.RejectAccountRequest(context.Background(), request.ID, "", true, reviewer); !errors.Is(err, ErrAccountRequestDecided) {
		t.Fatalf("reject after approval: %v", err)
	}
	if len(f.repo.writes) != 1 {
		t.Fatal("deciding again must not create a second account")
	}
}

func TestApprovalLeavesTheRequestWaitingWhenNoAccountCanBeMade(t *testing.T) {
	t.Run("a role that cannot be given", func(t *testing.T) {
		f := newAccountRequestFixture()
		request := submitted(t, f)
		input := approval()
		input.Applications = map[string][]string{"clims": {"realm-admin"}}
		if _, err := f.service.ApproveAccountRequest(context.Background(), request.ID, input, uuid.New()); !errors.Is(err, ErrAccountRequestInvalid) {
			t.Fatalf("got %v", err)
		}
		input.Applications = map[string][]string{"rbac": {"rbac_access"}}
		if _, err := f.service.ApproveAccountRequest(context.Background(), request.ID, input, uuid.New()); !errors.Is(err, ErrAccountRequestInvalid) {
			t.Fatalf("an application not on offer: %v", err)
		}
		if len(f.repo.writes) != 0 || f.store.requests[0].Status != AccountRequestPending {
			t.Fatal("nothing may be created and the request must still wait")
		}
	})
	t.Run("the username or email is taken", func(t *testing.T) {
		f := newAccountRequestFixture()
		request := submitted(t, f)
		f.repo.conflict = "grace.akello"
		_, err := f.service.ApproveAccountRequest(context.Background(), request.ID, approval(), uuid.New())
		if !errors.Is(err, keycloak.ErrUserConflict) {
			t.Fatalf("got %v", err)
		}
		if f.store.requests[0].Status != AccountRequestPending || len(f.repo.grants) != 0 {
			t.Fatal("the request must still wait and nothing be granted")
		}
	})
}

func TestApprovalReportsWhatWasLeftUndoneOnceTheAccountExists(t *testing.T) {
	f := newAccountRequestFixture()
	request := submitted(t, f)
	f.repo.grantErr = errors.New("keycloak unavailable")
	f.areas.err = errors.New("context disabled")
	f.repo.inviteErr = errors.New("SMTP down")

	result, err := f.service.ApproveAccountRequest(context.Background(), request.ID, approval(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if result.Request.Status != AccountRequestApproved || result.OnboardingEmail != InviteFailed {
		t.Fatalf("the account exists, so the request is approved: %+v", result)
	}
	joined := strings.Join(result.Unfinished, " | ")
	for _, want := range []string{"CLIMS was not given", "POES was not given", "work area was not set", "email to set a password was not sent"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("unfinished %q lacks %q", joined, want)
		}
	}
}

// A reviewer can reject a request that looks made up without emailing the
// address on it; the admins' record says so.
func TestRejectingWithoutEmailingTheAddress(t *testing.T) {
	f := newAccountRequestFixture()
	request := submitted(t, f)
	before := len(f.notes.sent)
	if _, err := f.service.RejectAccountRequest(context.Background(), request.ID, "", false, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if len(f.notes.sent) != before+1 {
		t.Fatalf("%d new notices, want the admins' one", len(f.notes.sent)-before)
	}
	last := f.notes.sent[len(f.notes.sent)-1]
	if len(last.Deliveries) != 0 || !strings.Contains(last.Message, "they were not emailed") {
		t.Fatalf("notice: %+v", last)
	}
}

func TestRejectingRecordsTheNoteAndCreatesNothing(t *testing.T) {
	f := newAccountRequestFixture()
	request := submitted(t, f)
	reviewer := uuid.New()
	rejected, err := f.service.RejectAccountRequest(context.Background(), request.ID, " Ask your supervisor first ", true, reviewer)
	if err != nil {
		t.Fatal(err)
	}
	if rejected.Status != AccountRequestRejected || rejected.DecisionNote != "Ask your supervisor first" || rejected.ReviewedBy != reviewer.String() {
		t.Fatalf("%+v", rejected)
	}
	if len(f.repo.writes) != 0 {
		t.Fatal("rejecting must not create an account")
	}
	// The person who asked is emailed the decision and the note; there is no
	// account, so nothing goes to an in-portal inbox of theirs.
	last := f.notes.sent[len(f.notes.sent)-1]
	if last.Type != string(models.AccountRequestRejected) || len(last.Deliveries) != 1 {
		t.Fatalf("rejection notice: %+v", last)
	}
	email := last.Deliveries[0]
	if email.Channel != models.NotificationChannelEmail || email.Recipient["email"] != "grace.akello@example.org" ||
		!strings.Contains(email.TemplateData["Message"].(string), "Ask your supervisor first") {
		t.Fatalf("rejection email: %+v", email)
	}
	// Anyone can type an address into the public form, so the email repeats
	// nothing the requester wrote but the address, and says what to do if the
	// reader never asked.
	request2 := validAccountRequest()
	for _, typed := range []string{strings.TrimSpace(request2.FirstName), strings.TrimSpace(request2.LastName)} {
		for key, value := range email.TemplateData {
			if text, ok := value.(string); ok && strings.Contains(text, typed) {
				t.Fatalf("email %s repeats the typed name: %q", key, text)
			}
		}
		if name, _ := email.Recipient["name"].(string); strings.Contains(name, typed) {
			t.Fatalf("recipient name repeats the typed name: %q", name)
		}
	}
	if !strings.Contains(email.TemplateData["Message"].(string), "If you did not, you can ignore this email") {
		t.Fatalf("no word for someone who never asked: %q", email.TemplateData["Message"])
	}
	// Once rejected, the same address can ask again.
	if err := f.service.SubmitAccountRequest(context.Background(), validAccountRequest()); err != nil || len(f.store.requests) != 2 {
		t.Fatalf("asking again: %v (%d)", err, len(f.store.requests))
	}
	if _, err := f.service.RejectAccountRequest(context.Background(), uuid.NewString(), "", true, reviewer); !errors.Is(err, ErrAccountRequestNotFound) {
		t.Fatalf("unknown request: %v", err)
	}
}

func TestAccountRequestRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newAccountRequestFixture()
	handler := NewHandler(f.service, nil, nil)
	router := gin.New()
	api := router.Group("/api/v1")
	RegisterPublicRoutes(api, handler, nil)

	do := func(method, path string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	form := do(http.MethodGet, "/api/v1/account-requests/form", nil)
	var formBody struct {
		Data AccountRequestForm `json:"data"`
	}
	if err := json.Unmarshal(form.Body.Bytes(), &formBody); err != nil || form.Code != http.StatusOK {
		t.Fatalf("form %d %s", form.Code, form.Body)
	}
	if len(formBody.Data.Districts) != 146 || len(formBody.Data.OrganisationCategories) != 4 || len(formBody.Data.Applications) != 2 {
		t.Fatalf("form choices %d %d %d", len(formBody.Data.Districts), len(formBody.Data.OrganisationCategories), len(formBody.Data.Applications))
	}
	if strings.Contains(form.Body.String(), "accessRoles") || strings.Contains(form.Body.String(), "clims_lab") {
		t.Fatal("the public form must not list role names")
	}

	if rec := do(http.MethodPost, "/api/v1/account-requests", validAccountRequest()); rec.Code != http.StatusAccepted {
		t.Fatalf("submit %d %s", rec.Code, rec.Body)
	}
	bad := validAccountRequest()
	bad.PhoneNumber = "12"
	rec := do(http.MethodPost, "/api/v1/account-requests", bad)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "enter a phone number of 8 to 15 digits") {
		t.Fatalf("invalid %d %s", rec.Code, rec.Body)
	}
	huge := fmt.Sprintf(`{"firstName":%q}`, strings.Repeat("x", maxAccountRequestBody))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/account-requests", strings.NewReader(huge))
	req.Header.Set("Content-Type", "application/json")
	big := httptest.NewRecorder()
	router.ServeHTTP(big, req)
	if big.Code != http.StatusBadRequest {
		t.Fatalf("oversized body %d", big.Code)
	}

	// The review routes need users:write (and users:roles:write to approve).
	admin := router.Group("/api/v1/admin")
	admin.Use(func(c *gin.Context) { c.Set("user_id", uuid.NewString()); c.Next() })
	RegisterAdminRoutes(admin, handler, nil)
	if rec := do(http.MethodGet, "/api/v1/admin/account-requests", nil); rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized {
		t.Fatalf("listing without permission: %d", rec.Code)
	}
}
