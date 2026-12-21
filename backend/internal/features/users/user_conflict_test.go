package users

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// An account created elsewhere after the preview is reported as existing, not
// as a failure, in both the batch import and the background worker.
func TestImportReportsIdentityConflictAsExisting(t *testing.T) {
	repo := &importRepository{conflict: "jane"}
	service := NewService(repo, nil)
	req := ImportUsersRequest{CSV: validImport}
	preview, err := service.PreviewUserImport(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.ReviewToken = preview.ReviewToken
	created, skipped, failed := 0, 0, 0
	for {
		result, err := service.ImportUsers(context.Background(), req, uuid.New())
		if err != nil {
			t.Fatal(err)
		}
		created, skipped, failed = created+result.Created, skipped+result.Skipped, failed+result.Failed
		for _, row := range result.Rows {
			if row.Username == "jane" && row.Status != "exists" {
				t.Fatalf("jane row = %+v", row)
			}
		}
		if result.Done {
			break
		}
		req.Offset = result.NextOffset
	}
	if created != 1 || skipped != 1 || failed != 0 {
		t.Fatalf("created %d, skipped %d, failed %d", created, skipped, failed)
	}
}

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
