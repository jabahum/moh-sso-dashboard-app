package platform

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func validTask(now time.Time) TaskInput {
	return TaskInput{
		ID: "req-42:approve", Assignee: TaskAssigneeInput{UserID: "6F1C2A4E-8B3D-4C5E-9F7A-1B2C3D4E5F60"},
		Title: "Approve requisition REQ-42", URL: "https://clims.health.go.ug/requisitions/42",
		Status: TaskOpen, DueAt: now.Add(48 * time.Hour).Format(time.RFC3339), UpdatedAt: now.Format(time.RFC3339),
	}
}

func TestTaskValidation(t *testing.T) {
	now := time.Now()
	for name, mutate := range map[string]func(*TaskInput){
		"bad id":                 func(task *TaskInput) { task.ID = "has space" },
		"assignee not a UUID":    func(task *TaskInput) { task.Assignee.UserID = "jdoe" },
		"no title":               func(task *TaskInput) { task.Title = " " },
		"long title":             func(task *TaskInput) { task.Title = strings.Repeat("t", 201) },
		"title line break":       func(task *TaskInput) { task.Title = "a\nb" },
		"long description":       func(task *TaskInput) { task.Description = strings.Repeat("d", 1001) },
		"unknown priority":       func(task *TaskInput) { task.Priority = "urgent" },
		"unknown status":         func(task *TaskInput) { task.Status = "closed" },
		"bad due date":           func(task *TaskInput) { task.DueAt = "tomorrow" },
		"no updatedAt":           func(task *TaskInput) { task.UpdatedAt = "" },
		"updatedAt in future":    func(task *TaskInput) { task.UpdatedAt = now.Add(time.Hour).Format(time.RFC3339) },
		"plain HTTP link":        func(task *TaskInput) { task.URL = "http://clims.health.go.ug/r/42" },
		"relative link":          func(task *TaskInput) { task.URL = "/requisitions/42" },
		"javascript link":        func(task *TaskInput) { task.URL = "javascript:alert(1)" },
		"link with credentials":  func(task *TaskInput) { task.URL = "https://user:pass@clims.health.go.ug/r/42" },
		"link with line break":   func(task *TaskInput) { task.URL = "https://clims.health.go.ug/r/4\n2" },
		"link to look-alike IP":  func(task *TaskInput) { task.URL = "http://10.0.0.1/r/42" },
		"very long link":         func(task *TaskInput) { task.URL = "https://clims.health.go.ug/" + strings.Repeat("x", 2000) },
		"empty assignee user ID": func(task *TaskInput) { task.Assignee.UserID = "" },
	} {
		task := validTask(now)
		mutate(&task)
		if !errors.Is(normalizeTask(&task, now), ErrInvalid) {
			t.Errorf("%s: accepted", name)
		}
	}
	task := validTask(now)
	task.Description, task.DueAt = "", ""
	if err := normalizeTask(&task, now); err != nil || task.Priority != TaskNormal || task.Assignee.UserID != strings.ToLower(validTask(now).Assignee.UserID) {
		t.Fatalf("minimal task: %+v, %v", task, err)
	}
	local := validTask(now)
	local.URL = "http://localhost:8080/r/42"
	if err := normalizeTask(&local, now); err != nil {
		t.Fatalf("a loopback HTTP link for development: %v", err)
	}
}

func TestTaskLinksStayOnTheApplicationsAddress(t *testing.T) {
	for _, tc := range []struct {
		link, launch string
		want         bool
	}{
		{"https://clims.health.go.ug/r/42", "https://clims.health.go.ug/", true},
		{"https://CLIMS.health.go.ug/r/42", "https://clims.health.go.ug/app", true},
		{"https://evil.example/r/42", "https://clims.health.go.ug/", false},
		{"https://clims.health.go.ug.evil.example/r", "https://clims.health.go.ug/", false},
		{"https://clims.health.go.ug:8443/r/42", "https://clims.health.go.ug/", false},
		{"https://anything.example/r", "", true},
	} {
		if got := taskURLAllowed(tc.link, tc.launch); got != tc.want {
			t.Errorf("%s on %q: %v", tc.link, tc.launch, got)
		}
	}
}

type taskTestRepository struct {
	testRepository
	upserts int
	task    TaskInput
	status  TaskStatus
	err     error
	listed  string
	items   []UserTask
}

func (r *taskTestRepository) UpsertTask(_ context.Context, p Principal, task TaskInput) (TaskStatus, error) {
	r.upserts++
	r.task = task
	return r.status, r.err
}

func (r *taskTestRepository) ListUserTasks(_ context.Context, userID, status string) ([]UserTask, error) {
	r.listed = userID + " " + status
	return r.items, r.err
}

func TestTaskEndpoint(t *testing.T) {
	repo := &taskTestRepository{testRepository: testRepository{principal: Principal{ApplicationID: "clims", Scopes: []string{TasksWrite}}}}
	h := &Handler{Repository: repo, Verifier: testVerifier{token: validToken()}}
	router := gin.New()
	RegisterRoutes(router.Group("/api/v1"), router.Group("/api/v1"), h, nil)
	put := func(id, body string) int {
		req := httptest.NewRequest("PUT", "/api/v1/platform/tasks/"+id, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer token")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code
	}
	body := `{"assignee":{"userId":"6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60"},"title":"Approve REQ-42","url":"https://clims.health.go.ug/r/42","status":"open","updatedAt":"` + time.Now().UTC().Format(time.RFC3339) + `"}`

	repo.status = TaskStatus{ID: "req-42", Created: true}
	if code := put("req-42", body); code != 201 || repo.task.ID != "req-42" || repo.task.Priority != TaskNormal {
		t.Fatalf("create: %d %+v", code, repo.task)
	}
	repo.status = TaskStatus{ID: "req-42"}
	if code := put("req-42", body); code != 200 {
		t.Fatalf("update: %d", code)
	}
	before := repo.upserts
	if code := put("bad%20id", body); code != 400 {
		t.Fatalf("bad id: %d", code)
	}
	if code := put("req-42", `{"title":"no assignee"}`); code != 400 || repo.upserts != before {
		t.Fatalf("invalid body: %d", code)
	}
	repo.err = ErrTaskURL
	if code := put("req-42", body); code != 400 {
		t.Fatalf("link off the application's address: %d", code)
	}
	repo.err = ErrTaskQuota
	if code := put("req-42", body); code != 429 {
		t.Fatalf("quota: %d", code)
	}
	repo.err = nil
	repo.principal.Scopes = []string{AuditWrite}
	before = repo.upserts
	if code := put("req-42", body); code != 403 || repo.upserts != before {
		t.Fatalf("without tasks:write: %d", code)
	}
}

func TestMyTasks(t *testing.T) {
	repo := &taskTestRepository{items: []UserTask{{ID: "req-42", Title: "Approve REQ-42"}}}
	h := &Handler{Repository: repo}
	router := gin.New()
	protected := router.Group("/api/v1")
	signedIn := ""
	protected.Use(func(c *gin.Context) {
		if signedIn != "" {
			c.Set("user_id", signedIn)
		}
	})
	RegisterRoutes(router.Group("/api/v1"), protected, h, nil)
	get := func(query string) (int, string) {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/tasks/me"+query, nil))
		return w.Code, w.Body.String()
	}
	if code, _ := get(""); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
	signedIn = "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60"
	if code, body := get(""); code != 200 || repo.listed != signedIn+" open" || !strings.Contains(body, `"title":"Approve REQ-42"`) {
		t.Fatalf("open tasks: %d %s (%s)", code, body, repo.listed)
	}
	if code, _ := get("?status=done"); code != 200 || repo.listed != signedIn+" done" {
		t.Fatalf("done tasks: %d (%s)", code, repo.listed)
	}
	if code, _ := get("?status=cancelled"); code != 400 {
		t.Fatalf("unknown status: %d", code)
	}
}
