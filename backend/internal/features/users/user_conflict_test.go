package users

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestWorkerReportsIdentityConflictAsExisting(t *testing.T) {
	repo := &importRepository{conflict: "jane"}
	store := newMemoryImportJobs()
	service, job, _ := queueTestImport(t, repo, store, validImport)
	if _, err := (&ImportWorker{Service: service}).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	result, _ := store.Get(context.Background(), job.ActorID, job.ID, 0, 50)
	if result.Status != "completed" || result.Created != 1 || result.Skipped != 1 || result.Failed != 0 {
		t.Fatalf("worker result: %+v", result)
	}
}

func TestCreateUserAnswersConflictWhenAccountExists(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHandler(NewService(&importRepository{conflict: "jane"}, nil), nil, nil)
	router := gin.New()
	router.POST("/users", handler.CreateUser)
	r := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(`{"username":"jane","email":"jane@example.org","first_name":"Jane","last_name":"Doe"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != http.StatusConflict {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "USER_EXISTS") {
		t.Fatalf("body: %s", w.Body.String())
	}
}
