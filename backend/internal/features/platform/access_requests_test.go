package platform

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type fakeAccessRequests struct {
	calls  int
	app    string
	input  AccessRequestInput
	status AccessRequestStatus
	err    error
}

func (f *fakeAccessRequests) FileAccessRequest(_ context.Context, app string, input AccessRequestInput) (AccessRequestStatus, error) {
	f.calls++
	f.app, f.input = app, input
	return f.status, f.err
}

func (f *fakeAccessRequests) GetAccessRequest(_ context.Context, app, id string) (AccessRequestStatus, error) {
	f.app = app
	if id != "req-42" {
		return AccessRequestStatus{}, sql.ErrNoRows
	}
	return f.status, f.err
}

func TestAccessRequestEndpoints(t *testing.T) {
	repo := &testRepository{principal: Principal{ApplicationID: "clims", Scopes: []string{AccessRequestsWrite}}}
	service := &fakeAccessRequests{}
	h := &Handler{Repository: repo, Verifier: testVerifier{token: validToken()}, AccessRequests: service}
	router := gin.New()
	RegisterRoutes(router.Group("/api/v1"), router.Group("/api/v1"), h, nil)
	call := func(method, id, body string) (int, string) {
		req := httptest.NewRequest(method, "/api/v1/platform/access-requests/"+id, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer token")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	body := `{"userId":"6F1C2A4E-8B3D-4C5E-9F7A-1B2C3D4E5F60","role":"clims_lab","reason":"  Runs the lab bench  "}`

	service.status = AccessRequestStatus{ID: "req-42", Status: "pending", Created: true}
	if code, _ := call("PUT", "req-42", body); code != 201 || service.app != "clims" || service.input.ID != "req-42" ||
		service.input.UserID != "6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60" || service.input.Reason != "Runs the lab bench" {
		t.Fatalf("file: %d %s %+v", code, service.app, service.input)
	}
	service.status.Created = false
	if code, _ := call("PUT", "req-42", body); code != 200 {
		t.Fatalf("replay: %d", code)
	}
	before := service.calls
	for name, tc := range map[string]struct{ id, body string }{
		"bad id":      {"bad%20id", body},
		"no user":     {"req-42", `{"role":"clims_lab"}`},
		"user name":   {"req-42", `{"userId":"grace","role":"clims_lab"}`},
		"long reason": {"req-42", `{"userId":"6f1c2a4e-8b3d-4c5e-9f7a-1b2c3d4e5f60","role":"clims_lab","reason":"` + strings.Repeat("r", 501) + `"}`},
	} {
		if code, _ := call("PUT", tc.id, tc.body); code != 400 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if service.calls != before {
		t.Fatal("an invalid request reached the service")
	}
	for err, want := range map[error]int{
		ErrRoleNotRequestable: 400, ErrRequestUserNotFound: 404, ErrRoleAlreadyHeld: 409,
		ErrAccessRequestPending: 409, ErrIdempotencyConflict: 409, ErrAccessRequestQuota: 429,
	} {
		service.err = err
		if code, _ := call("PUT", "req-42", body); code != want {
			t.Errorf("%v: %d, want %d", err, code, want)
		}
	}
	service.err = nil

	service.status = AccessRequestStatus{ID: "req-42", Status: "approved"}
	if code, out := call("GET", "req-42", ""); code != 200 || !strings.Contains(out, `"status":"approved"`) || service.app != "clims" {
		t.Fatalf("get: %d %s", code, out)
	}
	if code, _ := call("GET", "other", ""); code != 404 {
		t.Fatalf("unknown request: %d", code)
	}

	repo.principal.Scopes = []string{TasksWrite}
	before = service.calls
	if code, _ := call("PUT", "req-42", body); code != 403 || service.calls != before {
		t.Fatalf("without access-requests:write: %d", code)
	}
	if code, _ := call("GET", "req-42", ""); code != 403 {
		t.Fatalf("read without access-requests:write: %d", code)
	}

	h.AccessRequests = nil
	repo.principal.Scopes = []string{AccessRequestsWrite}
	if code, _ := call("PUT", "req-42", body); code != 503 {
		t.Fatalf("not configured: %d", code)
	}
}
