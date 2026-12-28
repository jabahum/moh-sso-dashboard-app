package bootstrap

import (
	"errors"
	"fmt"
	"testing"

	platformfeature "github.com/moh-sso-dashboard/internal/features/platform"
	rbacfeature "github.com/moh-sso-dashboard/internal/features/rbac"
)

func TestPlatformAccessRequestErrors(t *testing.T) {
	for from, want := range map[error]error{
		rbacfeature.ErrRoleNotRequestable:                               platformfeature.ErrRoleNotRequestable,
		rbacfeature.ErrRoleAlreadyHeld:                                  platformfeature.ErrRoleAlreadyHeld,
		rbacfeature.ErrAccessRequestPending:                             platformfeature.ErrAccessRequestPending,
		rbacfeature.ErrRequestUserNotFound:                              platformfeature.ErrRequestUserNotFound,
		rbacfeature.ErrAccessRequestQuota:                               platformfeature.ErrAccessRequestQuota,
		rbacfeature.ErrAccessRequestConflict:                            platformfeature.ErrIdempotencyConflict,
		fmt.Errorf("%w: role is required", rbacfeature.ErrInvalidInput): platformfeature.ErrInvalid,
	} {
		if got := platformAccessRequestError(from); !errors.Is(got, want) {
			t.Errorf("%v became %v", from, got)
		}
	}
}

func TestPlatformAccessRequestStatus(t *testing.T) {
	got := platformAccessRequestStatus(rbacfeature.ApplicationAccessRequest{
		AccessRequest: rbacfeature.AccessRequest{ID: "portal-uuid", SourceRequestID: "req-42", UserID: "u", RequestedRole: "clims_lab", Status: "approved",
			CreatedAt: "2026-12-28 09:30:00.123456+00", ReviewedAt: "2026-12-28 12:30:00+03"},
		PortalURL: "https://portal/apps/settings/access-requests", Created: true,
	})
	if got.ID != "req-42" || got.Role != "clims_lab" || got.CreatedAt != "2026-12-28T09:30:00.123456Z" || got.DecidedAt != "2026-12-28T09:30:00Z" || !got.Created {
		t.Fatalf("%+v", got)
	}
	if platformAccessRequestService(nil) != nil {
		t.Fatal("no RBAC service must leave the endpoint unavailable")
	}
}
