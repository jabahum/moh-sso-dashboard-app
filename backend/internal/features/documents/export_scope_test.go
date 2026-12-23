package documents

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	db "github.com/moh-sso-dashboard/internal/db/sqlc"
)

// outOfAreaRepository finds no document in any health context.
type outOfAreaRepository struct {
	Repository
	asked []HealthContextScope
}

func (r *outOfAreaRepository) GetDocumentInHealthContext(_ context.Context, _ uuid.UUID, scope HealthContextScope) (db.Document, error) {
	r.asked = append(r.asked, scope)
	return db.Document{}, sql.ErrNoRows
}

// A document outside the caller's district is not found by the export, the
// same as by the preview, so its rows cannot be downloaded.
func TestExportDataPreviewChecksTheHealthContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &outOfAreaRepository{}
	handler := &Handler{documentService: &Service{repo: repo}}
	district := uuid.New()

	router := gin.New()
	router.POST("/documents/:id/data-preview/export", func(c *gin.Context) {
		c.Set("health_context_id", district)
		c.Next()
	}, handler.ExportDataPreview)

	body := `{"sheet_code":"S1","columns":["district"]}`
	request := httptest.NewRequest(http.MethodPost, "/documents/"+uuid.NewString()+"/data-preview/export", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404: %s", recorder.Code, recorder.Body.String())
	}
	if len(repo.asked) != 1 || repo.asked[0].ID != district {
		t.Fatalf("health context not checked: %+v", repo.asked)
	}
}
