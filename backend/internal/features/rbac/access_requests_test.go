package rbac

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
)

// requestRepository keeps access requests in memory, as the database would.
type requestRepository struct {
	*testRBACRepository
	requests []AccessRequest
}

// The person belongs to no group, so they hold only what is given directly.
func (r *requestRepository) ListGroupsForUser(context.Context, string, string, string) ([]Group, error) {
	return nil, nil
}

func (r *requestRepository) CreateAccessRequest(_ context.Context, input AccessRequestInput) (AccessRequest, error) {
	request := AccessRequest{
		ID: uuid.NewString(), UserID: input.UserID, Username: input.Username, Email: input.Email,
		SystemClientID: input.SystemClientID, RequestedRole: input.RequestedRole, Reason: input.Reason,
		Status: "pending", RequestedBy: input.UserID, SourceClientID: input.SourceClientID, SourceRequestID: input.SourceRequestID,
	}
	r.requests = append(r.requests, request)
	return request, nil
}
func (r *requestRepository) GetAccessRequest(_ context.Context, id string) (AccessRequest, error) {
	for _, request := range r.requests {
		if request.ID == id {
			return request, nil
		}
	}
	return AccessRequest{}, sql.ErrNoRows
}
func (r *requestRepository) ListAccessRequestsForUser(_ context.Context, userID string) ([]AccessRequest, error) {
	out := []AccessRequest{}
	for _, request := range r.requests {
		if request.UserID == userID {
			out = append(out, request)
		}
	}
	return out, nil
}
func (r *requestRepository) GetAccessRequestBySource(_ context.Context, source, id string) (AccessRequest, error) {
	for _, request := range r.requests {
		if request.SourceClientID == source && request.SourceRequestID == id {
			return request, nil
		}
	}
	return AccessRequest{}, sql.ErrNoRows
}
func (r *requestRepository) CountRecentSourceAccessRequests(_ context.Context, source string) (int, error) {
	count := 0
	for _, request := range r.requests {
		if request.SourceClientID == source {
			count++
		}
	}
	return count, nil
}
func (r *requestRepository) UpdateAccessRequestStatus(_ context.Context, id, status, note, reviewer string) (AccessRequest, error) {
	for i, request := range r.requests {
		if request.ID == id && request.Status == "pending" {
			r.requests[i].Status, r.requests[i].DecisionNote, r.requests[i].ReviewedBy = status, note, reviewer
			return r.requests[i], nil
		}
	}
	return AccessRequest{}, sql.ErrNoRows
}

type recordingNotifier struct{ sent []model.Notification }

func (n *recordingNotifier) Notify(_ context.Context, notification model.Notification) (*model.Notification, error) {
	n.sent = append(n.sent, notification)
	return &notification, nil
}

// failingGrantLookup refuses role changes, as Keycloak might.
type failingGrantLookup struct{ savingUserLookup }

func (l *failingGrantLookup) UpdateUserClientRoles(context.Context, uuid.UUID, string, string, []string, uuid.UUID) error {
	return errors.New("keycloak unavailable")
}

func requestFixture(t *testing.T) (*Service, *requestRepository, *savingUserLookup, AccessRequester, *recordingNotifier) {
	t.Helper()
	id := uuid.New()
	users := &savingUserLookup{testUserLookup: testUserLookup{user: &model.User{
		ID: id.String(), Username: "grace", Email: "grace@example.org",
		RealmRoles: []string{"user"}, ClientRoles: map[string][]string{},
	}}}
	repo := &requestRepository{testRBACRepository: newTestRBACRepository()}
	service := NewService(repo, users)
	notifier := &recordingNotifier{}
	service.SetAccessNotifier(notifier)
	return service, repo, users, AccessRequester{UserID: id.String(), Username: "grace", Email: "grace@example.org"}, notifier
}

func TestARequestIsFiledInTheSignedInPersonsName(t *testing.T) {
	service, repo, _, me, notifier := requestFixture(t)
	request, err := service.RequestAccess(context.Background(), me, AccessRequestInput{
		// A body naming someone else is ignored.
		UserID: uuid.NewString(), Username: "someone-else", Email: "boss@example.org",
		SystemClientID: "data-statistics", RequestedRole: "Document_Viewer", Reason: "  I compile the monthly reports  ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if request.UserID != me.UserID || request.Username != "grace" || request.Email != "grace@example.org" ||
		request.RequestedRole != "document_viewer" || request.Reason != "I compile the monthly reports" || request.Status != "pending" {
		t.Fatalf("request: %+v", request)
	}
	if len(notifier.sent) != 1 || notifier.sent[0].Audience != "permission:rbac:roles:write" || !strings.Contains(notifier.sent[0].Message, "grace asked for document_viewer") {
		t.Fatalf("the people who can decide were not told: %+v", notifier.sent)
	}

	_, err = service.RequestAccess(context.Background(), me, AccessRequestInput{SystemClientID: "data-statistics", RequestedRole: "document_viewer"})
	if !errors.Is(err, ErrAccessRequestPending) || len(repo.requests) != 1 {
		t.Fatalf("a second request for the same role: %v (%d requests)", err, len(repo.requests))
	}
}

func TestOnlyRolesThePersonCouldBeGivenAndLacksCanBeRequested(t *testing.T) {
	service, repo, users, me, _ := requestFixture(t)
	for _, tc := range []struct {
		name  string
		input AccessRequestInput
		want  string
	}{
		{"unknown application", AccessRequestInput{SystemClientID: "payroll", RequestedRole: "document_viewer"}, "cannot be requested"},
		{"unknown role", AccessRequestInput{SystemClientID: "data-statistics", RequestedRole: "superuser"}, "cannot be requested"},
		{"missing role", AccessRequestInput{SystemClientID: "data-statistics"}, "required"},
		{"long reason", AccessRequestInput{SystemClientID: "data-statistics", RequestedRole: "document_viewer", Reason: strings.Repeat("x", 501)}, "500 characters"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := service.RequestAccess(context.Background(), me, tc.input)
			if !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
	if _, err := service.RequestAccess(context.Background(), AccessRequester{}, AccessRequestInput{SystemClientID: "data-statistics", RequestedRole: "document_viewer"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a request without a signed-in person: %v", err)
	}

	users.user.ClientRoles["data-statistics"] = []string{"document_viewer"}
	options, err := service.AccessRequestOptions(context.Background(), me.UserID)
	if err != nil || len(options) != 1 || !options[0].Roles[0].Held {
		t.Fatalf("options should mark the held role: %+v %v", options, err)
	}
	if _, err := service.RequestAccess(context.Background(), me, AccessRequestInput{SystemClientID: "data-statistics", RequestedRole: "document_viewer"}); err == nil || !strings.Contains(err.Error(), "already have") {
		t.Fatalf("a held role: %v", err)
	}
	if len(repo.requests) != 0 {
		t.Fatal("a refused request was stored")
	}
}

func TestApprovingGivesTheRoleAndRecordsTheReviewer(t *testing.T) {
	service, repo, users, me, _ := requestFixture(t)
	users.user.ClientRoles["account"] = []string{"manage-account"}
	request, err := service.RequestAccess(context.Background(), me, AccessRequestInput{SystemClientID: "data-statistics", RequestedRole: "document_viewer"})
	if err != nil {
		t.Fatal(err)
	}
	reviewer := uuid.New()
	decided, err := service.DecideAccessRequest(context.Background(), request.ID, "approved", AccessRequestDecisionInput{Note: " ok "}, reviewer)
	if err != nil {
		t.Fatal(err)
	}
	if decided.Status != "approved" || decided.ReviewedBy != reviewer.String() || decided.DecisionNote != "ok" {
		t.Fatalf("decision: %+v", decided)
	}
	if !slices.Contains(users.user.ClientRoles["data-statistics"], "document_viewer") || !slices.Equal(users.user.ClientRoles["account"], []string{"manage-account"}) {
		t.Fatalf("roles after approval: %v", users.user.ClientRoles)
	}
	if !slices.Equal(users.user.RealmRoles, []string{"user"}) {
		t.Fatalf("approval changed portal roles: %v", users.user.RealmRoles)
	}

	for _, decision := range []string{"approved", "rejected", "cancelled"} {
		if _, err := service.DecideAccessRequest(context.Background(), request.ID, decision, AccessRequestDecisionInput{}, reviewer); !errors.Is(err, ErrAccessRequestDecided) {
			t.Fatalf("deciding again (%s): %v", decision, err)
		}
	}
	if repo.requests[0].Status != "approved" {
		t.Fatal("a second decision changed the first")
	}
}

func TestAFailedGrantLeavesTheRequestPending(t *testing.T) {
	service, repo, users, me, _ := requestFixture(t)
	request, _ := service.RequestAccess(context.Background(), me, AccessRequestInput{SystemClientID: "data-statistics", RequestedRole: "document_viewer"})
	service.users = &failingGrantLookup{savingUserLookup: *users}
	if _, err := service.DecideAccessRequest(context.Background(), request.ID, "approved", AccessRequestDecisionInput{}, uuid.New()); err == nil {
		t.Fatal("approval reported success without the role")
	}
	if repo.requests[0].Status != "pending" {
		t.Fatalf("status after a failed grant: %s", repo.requests[0].Status)
	}
	// Rejecting needs no grant.
	if decided, err := service.DecideAccessRequest(context.Background(), request.ID, "rejected", AccessRequestDecisionInput{Note: "Ask your supervisor"}, uuid.New()); err != nil || decided.Status != "rejected" {
		t.Fatalf("reject: %+v %v", decided, err)
	}
}

func TestPeopleSeeAndWithdrawOnlyTheirOwnRequests(t *testing.T) {
	service, repo, _, me, _ := requestFixture(t)
	mine, _ := service.RequestAccess(context.Background(), me, AccessRequestInput{SystemClientID: "data-statistics", RequestedRole: "document_viewer"})
	repo.requests = append(repo.requests, AccessRequest{ID: uuid.NewString(), UserID: uuid.NewString(), SystemClientID: "data-statistics", RequestedRole: "document_viewer", Status: "pending"})
	other := repo.requests[1]

	list, err := service.ListMyAccessRequests(context.Background(), me.UserID)
	if err != nil || len(list) != 1 || list[0].ID != mine.ID {
		t.Fatalf("my requests: %+v %v", list, err)
	}
	if _, err := service.CancelMyAccessRequest(context.Background(), me.UserID, other.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("withdrawing someone else's request: %v", err)
	}
	cancelled, err := service.CancelMyAccessRequest(context.Background(), me.UserID, mine.ID)
	if err != nil || cancelled.Status != "cancelled" || cancelled.ReviewedBy != me.UserID {
		t.Fatalf("withdraw: %+v %v", cancelled, err)
	}
	if _, err := service.CancelMyAccessRequest(context.Background(), me.UserID, mine.ID); !errors.Is(err, ErrAccessRequestDecided) {
		t.Fatalf("withdrawing twice: %v", err)
	}
}

func TestRequestRoutesUseTheSessionAndReportConflicts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service, _, _, me, _ := requestFixture(t)
	handler := NewHandler(service)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", me.UserID)
		c.Set("user", &keycloak.AuthUser{ID: me.UserID, Username: me.Username, Email: me.Email})
	})
	router.POST("/access-requests", handler.CreateAccessRequest)
	router.GET("/access-requests/mine", handler.ListMyAccessRequests)
	post := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		body := fmt.Sprintf(`{"userId":%q,"systemClientId":"data-statistics","requestedRole":"document_viewer"}`, uuid.NewString())
		req := httptest.NewRequest(http.MethodPost, "/access-requests", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		return w
	}
	if w := post(); w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), me.UserID) {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	if w := post(); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "ACCESS_REQUEST_PENDING") {
		t.Fatalf("duplicate: %d %s", w.Code, w.Body.String())
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/access-requests/mine", nil))
	if w.Code != http.StatusOK || strings.Count(w.Body.String(), `"status":"pending"`) != 1 {
		t.Fatalf("mine: %d %s", w.Code, w.Body.String())
	}
}

func TestTheRequesterIsToldWhatWasDecided(t *testing.T) {
	for _, tc := range []struct {
		decision, note, title, message string
		emailed                        bool
	}{
		{"approved", "", "Access approved", "You now have document_viewer in Data & Statistics.", true},
		{"rejected", "Ask your supervisor", "Access request not approved", "Your request for document_viewer in Data & Statistics was not approved. Note from the reviewer: Ask your supervisor", true},
	} {
		t.Run(tc.decision, func(t *testing.T) {
			service, _, _, me, notifier := requestFixture(t)
			request, err := service.RequestAccess(context.Background(), me, AccessRequestInput{SystemClientID: "data-statistics", RequestedRole: "document_viewer"})
			if err != nil {
				t.Fatal(err)
			}
			notifier.sent = nil
			if _, err := service.DecideAccessRequest(context.Background(), request.ID, tc.decision, AccessRequestDecisionInput{Note: tc.note}, uuid.New()); err != nil {
				t.Fatal(err)
			}
			if len(notifier.sent) != 1 {
				t.Fatalf("notifications: %+v", notifier.sent)
			}
			got := notifier.sent[0]
			if got.Audience != "user:"+me.UserID || got.Title != tc.title || got.Message != tc.message {
				t.Fatalf("notification: audience=%q title=%q message=%q", got.Audience, got.Title, got.Message)
			}
			channels := []string{}
			for _, delivery := range got.Deliveries {
				channels = append(channels, string(delivery.Channel))
				if delivery.Channel == model.NotificationChannelEmail && delivery.Recipient["email"] != "grace@example.org" {
					t.Fatalf("emailed %v", delivery.Recipient)
				}
			}
			if !slices.Contains(channels, string(model.NotificationChannelEmail)) {
				t.Fatalf("channels: %v", channels)
			}
		})
	}
}

func TestAWithdrawnRequestIsNotAnnounced(t *testing.T) {
	service, _, _, me, notifier := requestFixture(t)
	request, _ := service.RequestAccess(context.Background(), me, AccessRequestInput{SystemClientID: "data-statistics", RequestedRole: "document_viewer"})
	notifier.sent = nil
	if _, err := service.CancelMyAccessRequest(context.Background(), me.UserID, request.ID); err != nil {
		t.Fatal(err)
	}
	if len(notifier.sent) != 0 {
		t.Fatalf("a withdrawal was announced: %+v", notifier.sent)
	}
}
