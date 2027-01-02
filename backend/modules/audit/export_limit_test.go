package audit_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	audit "github.com/mohuganda/moh-sso-dashboard/backend/modules/audit"
)

// manyRows returns one row more than it was asked to cap at, as a table with
// too many matching events would.
type manyRows struct {
	consumerRepository
	export audit.ExportAuditLogsInput
}

func (r *manyRows) ExportAuditLogs(_ context.Context, input audit.ExportAuditLogsInput) ([]audit.AuditLogResponse, error) {
	r.export = input
	return make([]audit.AuditLogResponse, input.Limit), nil
}

func TestExportRefusesMoreRowsThanItsCap(t *testing.T) {
	repo := &manyRows{}
	m, err := audit.NewModule(moduleDeps(repo))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("GET", "/admin/audit-logs/export"+auditWindow+"&actor=jdoe&module=auth", nil))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "EXPORT_TOO_LARGE") {
		t.Fatalf("export over the cap: %d %s", w.Code, w.Body.String())
	}
	if repo.export.Limit != audit.ExportMaxRows+1 || repo.export.Actor != "jdoe" || repo.export.Module != "auth" {
		t.Fatalf("export input: %+v", repo.export)
	}
}

func TestListPassesActorAndModuleAndRejectsLongText(t *testing.T) {
	repo := &consumerRepository{}
	m, err := audit.NewModule(moduleDeps(repo))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("GET", "/admin/audit-logs"+auditWindow+"&actor=%20jdoe%20&module=auth", nil))
	if w.Code != 200 || repo.input.Actor != "jdoe" || repo.input.Module != "auth" {
		t.Fatalf("list filters: %d %+v", w.Code, repo.input)
	}
	w = httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("GET", "/admin/audit-logs"+auditWindow+"&actor="+strings.Repeat("a", 201), nil))
	if w.Code != 400 {
		t.Fatalf("long actor: %d", w.Code)
	}
}

type windowedActions struct {
	consumerRepository
	window audit.AuditWindowInput
}

func (r *windowedActions) ListAuditActions(_ context.Context, window audit.AuditWindowInput) (audit.AuditActionsResponse, error) {
	r.window = window
	return audit.AuditActionsResponse{Actions: []string{}}, nil
}

func TestActionsUseTheWindowWhenGiven(t *testing.T) {
	repo := &windowedActions{}
	m, err := audit.NewModule(moduleDeps(repo))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("GET", "/admin/audit-logs/actions"+auditWindow, nil))
	if w.Code != 200 || repo.window.StartTime.Year() != 2026 || repo.window.EndTime.Year() != 2027 {
		t.Fatalf("windowed actions: %d %+v", w.Code, repo.window)
	}
	w = httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("GET", "/admin/audit-logs/actions", nil))
	if w.Code != 200 || !repo.window.StartTime.IsZero() {
		t.Fatalf("actions without a window: %d %+v", w.Code, repo.window)
	}
	w = httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("GET", "/admin/audit-logs/actions?from=2026-01-01T00:00:00Z", nil))
	if w.Code != 400 {
		t.Fatalf("half a window: %d", w.Code)
	}
}
