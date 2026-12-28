package rbac

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
)

type missingUserLookup struct{ savingUserLookup }

func (l *missingUserLookup) GetUser(uuid.UUID) (*model.User, error) {
	return nil, fmt.Errorf("get user: keycloak user not found: %w", keycloak.ErrUserNotFound)
}

func TestAnApplicationFilesARequestForAPerson(t *testing.T) {
	service, repo, _, me, notifier := requestFixture(t)
	service.SetFrontendBaseURL("https://portals.example.org/")
	ctx := context.Background()
	in := ApplicationAccessRequestInput{ApplicationClientID: "data-statistics", RequestID: "req-42", UserID: strings.ToUpper(me.UserID), Role: "Document_Viewer", Reason: " Monthly reports "}

	got, err := service.RequestAccessForApplication(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Created || got.UserID != me.UserID || got.Username != "grace" || got.Email != "grace@example.org" || got.RequestedRole != "document_viewer" ||
		got.Reason != "Monthly reports" || got.SourceClientID != "data-statistics" || got.SourceRequestID != "req-42" ||
		got.PortalURL != "https://portals.example.org/apps/settings/access-requests" {
		t.Fatalf("request: %+v", got)
	}
	if len(notifier.sent) != 1 || notifier.sent[0].Audience != "permission:rbac:roles:write" {
		t.Fatalf("reviewers not told: %+v", notifier.sent)
	}

	// Filed again with the same ID and content: the first request, nothing new.
	again, err := service.RequestAccessForApplication(ctx, in)
	if err != nil || again.Created || again.ID != got.ID || len(repo.requests) != 1 || len(notifier.sent) != 1 {
		t.Fatalf("replay: %+v %v (%d requests)", again, err, len(repo.requests))
	}
	// The same ID for something else is refused.
	changed := in
	changed.Reason = "Something else"
	if _, err := service.RequestAccessForApplication(ctx, changed); !errors.Is(err, ErrAccessRequestConflict) {
		t.Fatalf("reused ID: %v", err)
	}
	// Another ID for the same pending role is refused as pending.
	other := in
	other.RequestID = "req-43"
	if _, err := service.RequestAccessForApplication(ctx, other); !errors.Is(err, ErrAccessRequestPending) {
		t.Fatalf("second pending request: %v", err)
	}

	status, err := service.GetApplicationAccessRequest(ctx, "data-statistics", "req-42")
	if err != nil || status.ID != got.ID || status.Status != "pending" {
		t.Fatalf("status: %+v %v", status, err)
	}
	// Another application can't see it.
	if _, err := service.GetApplicationAccessRequest(ctx, "clims", "req-42"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("another application read it: %v", err)
	}
}

func TestAnApplicationAsksOnlyForItsOwnRolesForRealPeople(t *testing.T) {
	service, _, users, me, _ := requestFixture(t)
	ctx := context.Background()
	base := ApplicationAccessRequestInput{ApplicationClientID: "data-statistics", RequestID: "r1", UserID: me.UserID, Role: "document_viewer"}
	for name, tc := range map[string]struct {
		mutate func(*ApplicationAccessRequestInput)
		want   error
	}{
		"bad request ID":         {func(in *ApplicationAccessRequestInput) { in.RequestID = "has space" }, ErrInvalidInput},
		"user is not an ID":      {func(in *ApplicationAccessRequestInput) { in.UserID = "grace" }, ErrInvalidInput},
		"no role":                {func(in *ApplicationAccessRequestInput) { in.Role = " " }, ErrInvalidInput},
		"long reason":            {func(in *ApplicationAccessRequestInput) { in.Reason = strings.Repeat("r", 501) }, ErrInvalidInput},
		"unknown role":           {func(in *ApplicationAccessRequestInput) { in.Role = "superuser" }, ErrRoleNotRequestable},
		"another system's roles": {func(in *ApplicationAccessRequestInput) { in.ApplicationClientID = "clims" }, ErrRoleNotRequestable},
	} {
		in := base
		tc.mutate(&in)
		if _, err := service.RequestAccessForApplication(ctx, in); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}

	users.user.ClientRoles = map[string][]string{"data-statistics": {"document_viewer"}}
	if _, err := service.RequestAccessForApplication(ctx, base); !errors.Is(err, ErrRoleAlreadyHeld) {
		t.Fatalf("held role: %v", err)
	}

	missing := NewService(&requestRepository{testRBACRepository: newTestRBACRepository()}, &missingUserLookup{})
	if _, err := missing.RequestAccessForApplication(ctx, base); !errors.Is(err, ErrRequestUserNotFound) {
		t.Fatalf("unknown person: %v", err)
	}
}

func TestAnApplicationsRequestsAreLimited(t *testing.T) {
	service, repo, _, me, _ := requestFixture(t)
	for i := 0; i < ApplicationAccessRequestsPerMinute; i++ {
		repo.requests = append(repo.requests, AccessRequest{ID: uuid.NewString(), SourceClientID: "data-statistics", SourceRequestID: fmt.Sprint("old-", i), Status: "rejected"})
	}
	_, err := service.RequestAccessForApplication(context.Background(), ApplicationAccessRequestInput{ApplicationClientID: "data-statistics", RequestID: "new", UserID: me.UserID, Role: "document_viewer"})
	if !errors.Is(err, ErrAccessRequestQuota) {
		t.Fatalf("over the quota: %v", err)
	}
}
