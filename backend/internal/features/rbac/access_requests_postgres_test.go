package rbac

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

// Uses only an isolated, randomly named schema in an explicitly supplied test database.
func TestAccessRequestsPostgres(t *testing.T) {
	db := registryTestDatabase(t)
	ctx := context.Background()
	for _, name := range []string{"000026_create_system_rbac_schema.up.sql", "000027_extend_rbac_governance.up.sql", "000080_application_access_requests.up.sql"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	repo := NewRepository(db)
	grace, other := uuid.NewString(), uuid.NewString()
	first, err := repo.CreateAccessRequest(ctx, AccessRequestInput{UserID: grace, Username: "grace", SystemClientID: "clims", RequestedRole: "clims_lab", Reason: "Lab results"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateAccessRequest(ctx, AccessRequestInput{UserID: other, SystemClientID: "clims", RequestedRole: "clims_lab"}); err != nil {
		t.Fatal(err)
	}

	got, err := repo.GetAccessRequest(ctx, first.ID)
	if err != nil || got.UserID != grace || got.Reason != "Lab results" || got.Status != "pending" || got.RequestedBy != grace {
		t.Fatalf("get: %+v %v", got, err)
	}
	if _, err := repo.GetAccessRequest(ctx, "not-a-uuid"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("a malformed id: %v", err)
	}
	if _, err := repo.GetAccessRequest(ctx, uuid.NewString()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("a missing id: %v", err)
	}
	mine, err := repo.ListAccessRequestsForUser(ctx, grace)
	if err != nil || len(mine) != 1 || mine[0].ID != first.ID {
		t.Fatalf("grace's requests: %+v %v", mine, err)
	}

	reviewer := uuid.NewString()
	decided, err := repo.UpdateAccessRequestStatus(ctx, first.ID, "approved", "ok", reviewer)
	if err != nil || decided.Status != "approved" || decided.ReviewedBy != reviewer || decided.ReviewedAt == "" {
		t.Fatalf("decide: %+v %v", decided, err)
	}
	// Only a pending request can be decided.
	if _, err := repo.UpdateAccessRequestStatus(ctx, first.ID, "rejected", "", reviewer); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("deciding again: %v", err)
	}
	if again, _ := repo.GetAccessRequest(ctx, first.ID); again.Status != "approved" {
		t.Fatalf("status after a second decision: %s", again.Status)
	}

	// A request an application filed, found by the application's own ID.
	filed, err := repo.CreateAccessRequest(ctx, AccessRequestInput{UserID: other, SystemClientID: "clims", RequestedRole: "clims_admin", SourceClientID: "clims", SourceRequestID: "req-42"})
	if err != nil || filed.SourceClientID != "clims" || filed.SourceRequestID != "req-42" {
		t.Fatalf("application request: %+v %v", filed, err)
	}
	if got, err := repo.GetAccessRequestBySource(ctx, "clims", "req-42"); err != nil || got.ID != filed.ID {
		t.Fatalf("by source: %+v %v", got, err)
	}
	if _, err := repo.GetAccessRequestBySource(ctx, "poes", "req-42"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("another application's ID: %v", err)
	}
	// The same application can't use one ID twice; another application can.
	if _, err := repo.CreateAccessRequest(ctx, AccessRequestInput{UserID: other, SystemClientID: "clims", RequestedRole: "clims_lab", SourceClientID: "clims", SourceRequestID: "req-42"}); err == nil {
		t.Fatal("a reused request ID was stored")
	}
	if _, err := repo.CreateAccessRequest(ctx, AccessRequestInput{UserID: other, SystemClientID: "poes", RequestedRole: "poes_user", SourceClientID: "poes", SourceRequestID: "req-42"}); err != nil {
		t.Fatal(err)
	}
	if count, err := repo.CountRecentSourceAccessRequests(ctx, "clims"); err != nil || count != 1 {
		t.Fatalf("recent clims requests: %d %v", count, err)
	}
	decidedFiled, err := repo.UpdateAccessRequestStatus(ctx, filed.ID, "rejected", "", reviewer)
	if err != nil || decidedFiled.SourceRequestID != "req-42" {
		t.Fatalf("deciding an application request: %+v %v", decidedFiled, err)
	}
}
