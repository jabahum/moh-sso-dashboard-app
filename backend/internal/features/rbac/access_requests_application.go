package rbac

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/moh-sso-dashboard/internal/keycloak"
)

// Errors for requests a connected application files for a person.
var (
	ErrRoleNotRequestable    = errors.New("this role cannot be requested")
	ErrRoleAlreadyHeld       = errors.New("the person already has this role")
	ErrRequestUserNotFound   = errors.New("no account with this user ID")
	ErrAccessRequestConflict = errors.New("this request ID was already used for a different request")
	ErrAccessRequestQuota    = errors.New("application access request quota exceeded")
)

// ApplicationAccessRequestsPerMinute is each application's quota of new requests.
const ApplicationAccessRequestsPerMinute = 60

var applicationRequestIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// ApplicationAccessRequestInput is a request a connected application files for
// a person, for one of its own roles. ApplicationClientID comes from the
// application's token, never from the request body.
type ApplicationAccessRequestInput struct {
	ApplicationClientID string
	RequestID           string
	UserID              string
	Role                string
	Reason              string
}

// ApplicationAccessRequest is the request as filed, with where the person can
// follow it in the portal. Created is false when the application filed the
// same request before.
type ApplicationAccessRequest struct {
	AccessRequest
	Created   bool
	PortalURL string
}

// RequestAccessForApplication files an access request for a person from inside
// a connected application. The person must have an account, the role must be
// one of the application's roles they could be given and don't have, and the
// same request ID filed again returns the first request.
func (s *Service) RequestAccessForApplication(ctx context.Context, input ApplicationAccessRequestInput) (ApplicationAccessRequest, error) {
	input.ApplicationClientID = strings.TrimSpace(input.ApplicationClientID)
	input.RequestID = strings.TrimSpace(input.RequestID)
	input.Role = normalize(input.Role)
	input.Reason = strings.TrimSpace(input.Reason)
	id, err := uuid.Parse(strings.TrimSpace(input.UserID))
	switch {
	case input.ApplicationClientID == "" || !applicationRequestIDPattern.MatchString(input.RequestID):
		return ApplicationAccessRequest{}, fmt.Errorf("%w: invalid request ID", ErrInvalidInput)
	case err != nil || id == uuid.Nil:
		return ApplicationAccessRequest{}, fmt.Errorf("%w: userId must be the person's user ID", ErrInvalidInput)
	case input.Role == "":
		return ApplicationAccessRequest{}, fmt.Errorf("%w: role is required", ErrInvalidInput)
	case utf8.RuneCountInString(input.Reason) > maxAccessRequestReason:
		return ApplicationAccessRequest{}, fmt.Errorf("%w: keep the reason to %d characters", ErrInvalidInput, maxAccessRequestReason)
	}
	input.UserID = id.String()

	if existing, err := s.repository.GetAccessRequestBySource(ctx, input.ApplicationClientID, input.RequestID); err == nil {
		return s.sameApplicationRequest(existing, input)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return ApplicationAccessRequest{}, err
	}

	recent, err := s.repository.CountRecentSourceAccessRequests(ctx, input.ApplicationClientID)
	if err != nil {
		return ApplicationAccessRequest{}, err
	}
	if recent >= ApplicationAccessRequestsPerMinute {
		return ApplicationAccessRequest{}, ErrAccessRequestQuota
	}

	user, err := s.lookupUser(input.UserID, "", "")
	if errors.Is(err, keycloak.ErrUserNotFound) || (err == nil && user == nil) {
		return ApplicationAccessRequest{}, ErrRequestUserNotFound
	}
	if err != nil {
		return ApplicationAccessRequest{}, err
	}
	options, err := s.AccessRequestOptions(ctx, input.UserID)
	if err != nil {
		return ApplicationAccessRequest{}, err
	}
	role := findRequestableRole(options, input.ApplicationClientID, input.Role)
	if role == nil {
		return ApplicationAccessRequest{}, ErrRoleNotRequestable
	}
	if role.Held {
		return ApplicationAccessRequest{}, ErrRoleAlreadyHeld
	}
	existing, err := s.repository.ListAccessRequestsForUser(ctx, input.UserID)
	if err != nil {
		return ApplicationAccessRequest{}, err
	}
	for _, request := range existing {
		if request.Status == "pending" && request.SystemClientID == input.ApplicationClientID && request.RequestedRole == input.Role {
			return ApplicationAccessRequest{}, ErrAccessRequestPending
		}
	}

	request, err := s.repository.CreateAccessRequest(ctx, AccessRequestInput{
		UserID: input.UserID, Username: user.Username, Email: user.Email,
		SystemClientID: input.ApplicationClientID, RequestedRole: input.Role, Reason: input.Reason,
		SourceClientID: input.ApplicationClientID, SourceRequestID: input.RequestID,
	})
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		// The same request filed twice at once: answer with the one stored.
		stored, getErr := s.repository.GetAccessRequestBySource(ctx, input.ApplicationClientID, input.RequestID)
		if getErr != nil {
			return ApplicationAccessRequest{}, getErr
		}
		return s.sameApplicationRequest(stored, input)
	}
	if err != nil {
		return ApplicationAccessRequest{}, err
	}
	if err := s.recordAudit(ctx, "access_request.created", "access-request", request.ID, request.SystemClientID, request.RequestedRole, "", map[string]any{
		"user_id": request.UserID, "username": request.Username, "source": "application", "source_request_id": input.RequestID,
	}); err != nil {
		return ApplicationAccessRequest{}, err
	}
	s.notifyAccessRequest(ctx, request)
	return ApplicationAccessRequest{AccessRequest: request, Created: true, PortalURL: s.accessRequestsURL()}, nil
}

// GetApplicationAccessRequest returns a request the application filed under its
// own ID; sql.ErrNoRows for any other.
func (s *Service) GetApplicationAccessRequest(ctx context.Context, applicationClientID string, requestID string) (ApplicationAccessRequest, error) {
	applicationClientID, requestID = strings.TrimSpace(applicationClientID), strings.TrimSpace(requestID)
	if applicationClientID == "" || !applicationRequestIDPattern.MatchString(requestID) {
		return ApplicationAccessRequest{}, sql.ErrNoRows
	}
	request, err := s.repository.GetAccessRequestBySource(ctx, applicationClientID, requestID)
	if err != nil {
		return ApplicationAccessRequest{}, err
	}
	return ApplicationAccessRequest{AccessRequest: request, PortalURL: s.accessRequestsURL()}, nil
}

func (s *Service) sameApplicationRequest(existing AccessRequest, input ApplicationAccessRequestInput) (ApplicationAccessRequest, error) {
	if existing.UserID != input.UserID || existing.RequestedRole != input.Role || existing.Reason != input.Reason {
		return ApplicationAccessRequest{}, ErrAccessRequestConflict
	}
	return ApplicationAccessRequest{AccessRequest: existing, PortalURL: s.accessRequestsURL()}, nil
}

// accessRequestsURL is where people follow their requests in the portal.
func (s *Service) accessRequestsURL() string {
	base := strings.TrimRight(strings.TrimSpace(s.frontendBaseURL), "/")
	if base == "" {
		return ""
	}
	return base + "/apps/settings/access-requests"
}

func findRequestableRole(options []RequestableSystem, clientID string, role string) *RequestableRole {
	for _, system := range options {
		if system.ClientID != clientID {
			continue
		}
		for i := range system.Roles {
			if system.Roles[i].Name == role {
				return &system.Roles[i]
			}
		}
	}
	return nil
}
