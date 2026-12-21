package users

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestImportJobHTTPAccessPagingExportAndRetry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &importRepository{}
	service := NewService(repo, nil)
	store := newMemoryImportJobs()
	service.SetImportJobStore(store)
	actor := uuid.NewString()
	job := &UserImportJob{ID: uuid.NewString(), ActorID: actor, RequestID: uuid.NewString(), Status: "failed", Total: 2, Failed: 1, Skipped: 1, Rows: []ImportUserRow{
		{Row: 2, Username: "=formula", Email: "bad", FirstName: "First", LastName: "Last", Status: "invalid"},
		{Row: 3, Username: "retry-user", Email: "retry@example.org", FirstName: "First", LastName: "Last", Status: "failed"},
	}}
	store.jobs[job.ID] = copyImportJob(job)
	h := NewHandler(service, nil, nil)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", c.GetHeader("X-Test-Actor")); c.Next() })
	router.GET("/import/:jobId", h.GetUserImportJob)
	router.GET("/import/:jobId/results.csv", h.DownloadUserImportResults)
	router.POST("/import/:jobId/retry", h.RetryUserImportJob)
	request := func(method, path, body, owner string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-Test-Actor", owner)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	base := "/import/" + job.ID
	for _, suffix := range []string{"", "/results.csv", "/retry"} {
		method := http.MethodGet
		if suffix == "/retry" {
			method = http.MethodPost
		}
		w := request(method, base+suffix, `{}`, uuid.NewString())
		if w.Code != 404 {
			t.Fatalf("ownership %s: %d %s", suffix, w.Code, w.Body.String())
		}
	}
	for _, query := range []string{"?limit=101", "?limit=0", "?offset=-1", "?offset=2001"} {
		if w := request(http.MethodGet, base+query, "", actor); w.Code != 400 {
			t.Fatalf("invalid paging %s: %d", query, w.Code)
		}
	}
	w := request(http.MethodGet, base+"?offset=1&limit=1", "", actor)
	var result struct {
		Data UserImportJob `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || len(result.Data.Rows) != 1 || result.Data.Rows[0].Row != 3 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("pagination %d %s", w.Code, w.Body.String())
	}
	w = request(http.MethodGet, base+"/results.csv", "", actor)
	rows, err := csv.NewReader(w.Body).ReadAll()
	if err != nil || w.Code != 200 || len(rows) != 3 || rows[1][1] != "'=formula" {
		t.Fatalf("CSV export %d %v %v", w.Code, rows, err)
	}
	body := `{"request_id":"` + uuid.NewString() + `"}`
	w = request(http.MethodPost, base+"/retry", body, actor)
	if w.Code != 202 {
		t.Fatalf("retry %d %s", w.Code, w.Body.String())
	}
	var retry struct {
		Data UserImportJob `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &retry)
	queued, _ := store.Get(context.Background(), actor, retry.Data.ID, 0, 2000)
	if queued == nil || len(queued.Rows) != 1 || queued.Rows[0].Username != "retry-user" || len(repo.writes) != 0 {
		t.Fatalf("retry did not queue only failed rows: %+v", queued)
	}
	w = request(http.MethodPost, base+"/retry", body, actor)
	var replay struct {
		Data UserImportJob `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &replay)
	if w.Code != 202 || replay.Data.ID != retry.Data.ID {
		t.Fatalf("retry replay %d %s", w.Code, w.Body.String())
	}
}

func TestLegacyImportExecuteHTTPContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &importRepository{}
	service := NewService(repo, nil)
	req := ImportUsersRequest{CSV: validImport}
	preview, err := service.PreviewUserImport(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.ReviewToken = preview.ReviewToken
	h := NewHandler(service, nil, nil)
	router := gin.New()
	router.POST("/execute", h.ImportUsers)
	body, _ := json.Marshal(req)
	r := httptest.NewRequest(http.MethodPost, "/execute", strings.NewReader(string(body)))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	var result struct {
		Data ImportUsersResult `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &result)
	if w.Code != 200 || result.Data.Created != 1 || len(repo.writes) != 1 {
		t.Fatalf("legacy execute %d %s", w.Code, w.Body.String())
	}
}
