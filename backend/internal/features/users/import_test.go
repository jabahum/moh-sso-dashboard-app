package users

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/http/apierror"
	"github.com/moh-sso-dashboard/internal/keycloak"
	models "github.com/moh-sso-dashboard/internal/model"
)

type importRepository struct {
	listCalls int
	Repository
	users  []models.User
	writes []models.User
	fail   string
	// conflict is a username the identity service rejects as already taken
	// although the portal's user list does not show it yet.
	conflict string
	listErr  error
	cancel   context.CancelFunc
	// invites lists the accounts emailed an onboarding link; inviteErr fails them.
	invites   []string
	inviteErr error
}

func (r *importRepository) SendUserOnboardingEmail(_ context.Context, userID string) error {
	r.invites = append(r.invites, userID)
	return r.inviteErr
}

func (r *importRepository) ListUsers() ([]models.User, error) {
	r.listCalls++
	return r.users, r.listErr
}
func (r *importRepository) CreateUser(user *models.User) (string, error) {
	r.writes = append(r.writes, *user)
	if user.Username == r.fail {
		return "", errors.New("Keycloak unavailable")
	}
	if user.Username == r.conflict {
		return "", fmt.Errorf("keycloak user creation failed: %w", keycloak.ErrUserConflict)
	}
	id := uuid.NewString()
	saved := *user
	saved.ID = id
	r.users = append(r.users, saved)
	if r.cancel != nil {
		r.cancel()
	}
	return id, nil
}

const validImport = "username,email,first_name,last_name\njane,jane@example.org,Jane,Doe\njohn,john@example.org,John,Doe\n"

func TestImportPreviewValidatesBeforeWriting(t *testing.T) {
	repo := &importRepository{users: []models.User{{Username: "existing", Email: "existing@example.org"}}}
	service := NewService(repo, nil)
	csv := "\uFEFFemail,last_name,username,first_name\r\njane@example.org,\"Doe, Jr\",jane,Jane\r\nEXISTING@example.org,Doe,another,Jane\r\nbad,Doe,bad,Jane\r\ndup@example.org,Doe,dup,Jane\r\nDUP@example.org,Doe,dup2,Jane\r\n"
	result, err := service.PreviewUserImport(context.Background(), ImportUsersRequest{CSV: csv})
	if err != nil {
		t.Fatal(err)
	}
	if result.Ready != 1 || result.Skipped != 4 || result.ReviewToken == "" {
		t.Fatalf("unexpected preview: %+v", result)
	}
	want := []string{"ready", "exists", "invalid", "duplicate", "duplicate"}
	for i, status := range want {
		if result.Rows[i].Status != status {
			t.Fatalf("row %d: %+v", i, result.Rows[i])
		}
	}
	if result.Rows[0].LastName != "Doe, Jr" || result.Rows[0].Row != 2 || len(repo.writes) != 0 {
		t.Fatal("preview mutated users or parsed CSV incorrectly")
	}
}

func TestImportRejectsMalformedOrUnboundedFiles(t *testing.T) {
	for _, csv := range []string{"", "username,email\na,a@example.org\n", "username,email,first_name,last_name,roles\na,a@example.org,A,B,admin\n", "username,email,first_name,last_name,password\na,a@example.org,A,B,password\n", "username,email,first_name,first_name\na,a@example.org,A,B\n", "username,email,first_name,last_name\n\"unclosed\n", strings.Repeat("a", maxImportBytes+1), "username,email,first_name,last_name\n" + strings.Repeat("a,a@example.org,A,B\n", maxImportRows+1), "username,email,first_name,last_name\n"} {
		if _, err := parseImportCSV(csv); err == nil {
			t.Fatalf("accepted invalid CSV length=%d", len(csv))
		}
	}
	rows, err := parseImportCSV("username,email,first_name,last_name\na,a@example.org,A\n")
	if err != nil || len(rows) != 1 || rows[0].Status != "invalid" {
		t.Fatalf("column count: %+v %v", rows, err)
	}
}

func TestImportRequiresCurrentReview(t *testing.T) {
	repo := &importRepository{}
	service := NewService(repo, nil)
	service.SetImportJobStore(newMemoryImportJobs())
	req := ImportUsersRequest{CSV: validImport, RequestID: uuid.NewString()}
	preview, err := service.PreviewUserImport(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.QueueUserImport(context.Background(), req, uuid.New())
	var apiErr *apierror.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "REVIEW_REQUIRED" {
		t.Fatalf("missing review: %v", err)
	}
	req.ReviewToken = preview.ReviewToken
	changed := req
	changed.CSV += "\n"
	if _, err := service.QueueUserImport(context.Background(), changed, uuid.New()); err == nil {
		t.Fatal("changed file accepted without review")
	}
	disabled := false
	changed = req
	changed.Enabled = &disabled
	if _, err := service.QueueUserImport(context.Background(), changed, uuid.New()); err == nil {
		t.Fatal("changed options accepted without review")
	}
	if _, err := service.QueueUserImport(context.Background(), req, uuid.New()); err != nil || len(repo.writes) != 0 {
		t.Fatalf("reviewed import: %v, writes %d (queuing creates nothing)", err, len(repo.writes))
	}
}

func TestImportHTTPReviewContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &importRepository{}
	service := NewService(repo, nil)
	service.SetImportJobStore(newMemoryImportJobs())
	handler := NewHandler(service, nil, nil)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", "00000000-0000-0000-0000-000000000001"); c.Next() })
	router.POST("/preview", handler.PreviewUserImport)
	router.POST("/execute", handler.QueueUserImport)
	request := func(path string, req ImportUsersRequest) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(req)
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	req := ImportUsersRequest{CSV: validImport, RequestID: uuid.NewString()}
	w := request("/preview", req)
	if w.Code != 200 || len(repo.writes) != 0 {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	var envelope struct {
		Data ImportUsersResult `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if w = request("/execute", req); w.Code != 409 {
		t.Fatalf("expected review gate: %d %s", w.Code, w.Body.String())
	}
	req.ReviewToken = envelope.Data.ReviewToken
	w = request("/execute", req)
	if w.Code != http.StatusAccepted || len(repo.writes) != 0 {
		t.Fatalf("queue: %d %s", w.Code, w.Body.String())
	}
	var queued struct {
		Data UserImportJob `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &queued); err != nil {
		t.Fatal(err)
	}
	if queued.Data.ID == "" || queued.Data.Status != "queued" {
		t.Fatalf("invalid queue response: %s", w.Body.String())
	}
}

func TestImportRoutesRequireWritePermission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range []string{"/admin/users/import/jobs", "/admin/users/import/preview", "/admin/users/import/" + uuid.NewString() + "/retry"} {
		repo := &importRepository{}
		router := gin.New()
		router.Use(func(c *gin.Context) {
			c.Set(authz.ContextKey, authz.Context{Permissions: []authz.Permission{authz.PermissionUsersRead}})
			c.Next()
		})
		RegisterAdminRoutes(router.Group("/admin"), NewHandler(NewService(repo, nil), nil, nil), nil)
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != 403 || len(repo.writes) != 0 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
}

// The duplicate routes and the old synchronous import are gone: the portal
// uses /toggle, /password-reset and the background import jobs.
func TestRemovedUserRoutesAnswerNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(authz.ContextKey, authz.Context{Permissions: []authz.Permission{authz.PermissionUsersWrite}})
		c.Next()
	})
	RegisterAdminRoutes(router.Group("/admin"), NewHandler(NewService(&importRepository{}, nil), nil, nil), nil)
	id := uuid.NewString()
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/admin/users/import/execute"},
		{http.MethodPatch, "/admin/users/" + id + "/enabled"},
		{http.MethodPost, "/admin/users/" + id + "/reset-password"},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(route.method, route.path, strings.NewReader(`{}`)))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s %s: %d", route.method, route.path, w.Code)
		}
	}
}
