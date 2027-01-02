package audit_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	audit "github.com/mohuganda/moh-sso-dashboard/backend/modules/audit"
)

type failingDetail struct {
	consumerRepository
	err error
}

func (r *failingDetail) GetAuditLog(context.Context, uuid.UUID) (audit.AuditLogResponse, error) {
	return audit.AuditLogResponse{}, r.err
}

func TestDetailSaysNotFoundOnlyForAMissingRow(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
	}{{sql.ErrNoRows, 404}, {errors.New("connection refused"), 500}} {
		m, err := audit.NewModule(moduleDeps(&failingDetail{err: tc.err}))
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest("GET", "/admin/audit-logs/11111111-1111-1111-1111-111111111111", nil))
		if w.Code != tc.code || strings.Contains(w.Body.String(), "connection refused") {
			t.Fatalf("%v: %d %s", tc.err, w.Code, w.Body.String())
		}
	}
}
