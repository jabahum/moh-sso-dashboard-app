package bootstrap

import (
	"context"
	"errors"
	"time"

	platformfeature "github.com/moh-sso-dashboard/internal/features/platform"
	rbacfeature "github.com/moh-sso-dashboard/internal/features/rbac"
)

// platformAccessRequests files connected applications' access requests
// through the portal's own access requests, so reviewers decide them in one
// place and approving gives the role.
type platformAccessRequests struct{ rbac *rbacfeature.Service }

func platformAccessRequestService(rbac *rbacfeature.Service) platformfeature.AccessRequestService {
	if rbac == nil {
		return nil
	}
	return platformAccessRequests{rbac: rbac}
}

func (p platformAccessRequests) FileAccessRequest(ctx context.Context, applicationID string, input platformfeature.AccessRequestInput) (platformfeature.AccessRequestStatus, error) {
	request, err := p.rbac.RequestAccessForApplication(ctx, rbacfeature.ApplicationAccessRequestInput{
		ApplicationClientID: applicationID, RequestID: input.ID, UserID: input.UserID, Role: input.Role, Reason: input.Reason,
	})
	if err != nil {
		return platformfeature.AccessRequestStatus{}, platformAccessRequestError(err)
	}
	return platformAccessRequestStatus(request), nil
}

func (p platformAccessRequests) GetAccessRequest(ctx context.Context, applicationID string, id string) (platformfeature.AccessRequestStatus, error) {
	request, err := p.rbac.GetApplicationAccessRequest(ctx, applicationID, id)
	if err != nil {
		return platformfeature.AccessRequestStatus{}, platformAccessRequestError(err)
	}
	return platformAccessRequestStatus(request), nil
}

func platformAccessRequestStatus(request rbacfeature.ApplicationAccessRequest) platformfeature.AccessRequestStatus {
	return platformfeature.AccessRequestStatus{
		ID: request.SourceRequestID, UserID: request.UserID, Role: request.RequestedRole, Status: request.Status,
		CreatedAt: rfc3339(request.CreatedAt), DecidedAt: rfc3339(request.ReviewedAt), PortalURL: request.PortalURL, Created: request.Created,
	}
}

func platformAccessRequestError(err error) error {
	switch {
	case errors.Is(err, rbacfeature.ErrRoleNotRequestable):
		return platformfeature.ErrRoleNotRequestable
	case errors.Is(err, rbacfeature.ErrRoleAlreadyHeld):
		return platformfeature.ErrRoleAlreadyHeld
	case errors.Is(err, rbacfeature.ErrAccessRequestPending):
		return platformfeature.ErrAccessRequestPending
	case errors.Is(err, rbacfeature.ErrRequestUserNotFound):
		return platformfeature.ErrRequestUserNotFound
	case errors.Is(err, rbacfeature.ErrAccessRequestQuota):
		return platformfeature.ErrAccessRequestQuota
	case errors.Is(err, rbacfeature.ErrAccessRequestConflict):
		return platformfeature.ErrIdempotencyConflict
	case errors.Is(err, rbacfeature.ErrInvalidInput):
		return platformfeature.ErrInvalid
	}
	return err
}

// rfc3339 turns PostgreSQL's text form of a timestamptz into RFC 3339 (UTC).
func rfc3339(value string) string {
	if value == "" {
		return ""
	}
	for _, layout := range []string{"2006-01-02 15:04:05.999999-07", "2006-01-02 15:04:05.999999-07:00", time.RFC3339Nano} {
		if t, err := time.Parse(layout, value); err == nil {
			return t.UTC().Format(time.RFC3339Nano)
		}
	}
	return value
}
