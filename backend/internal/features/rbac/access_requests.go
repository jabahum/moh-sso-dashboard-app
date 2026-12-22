package rbac

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/moh-sso-dashboard/internal/authz"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/model"
	"github.com/moh-sso-dashboard/internal/utils"
)

var (
	// ErrAccessRequestDecided: the request was approved, rejected or cancelled already.
	ErrAccessRequestDecided = errors.New("this access request has already been decided")
	// ErrAccessRequestPending: the same person already asked for the same role.
	ErrAccessRequestPending = errors.New("you already asked for this role; the request is waiting for review")
)

const maxAccessRequestReason = 500

// AccessRequester is the signed-in person a request is filed for. It comes from
// their session, never from the request body.
type AccessRequester struct {
	UserID   string
	Username string
	Email    string
}

// AccessNotifier tells admins about new requests (the portal's notifications).
type AccessNotifier interface {
	Notify(ctx context.Context, notification model.Notification) (*model.Notification, error)
}

func (s *Service) SetAccessNotifier(notifier AccessNotifier) {
	s.accessNotifier = notifier
}

// RequestableRole is a role a person may ask for; Held marks one they have.
type RequestableRole struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	Description string `json:"description,omitempty"`
	Held        bool   `json:"held"`
}

type RequestableSystem struct {
	ClientID    string            `json:"clientId"`
	DisplayName string            `json:"displayName"`
	Roles       []RequestableRole `json:"roles"`
}

// AccessRequestOptions lists the applications and roles the person can ask for:
// the enabled roles an admin could give them, marking those they already have.
func (s *Service) AccessRequestOptions(ctx context.Context, userID string) ([]RequestableSystem, error) {
	assignable, err := s.ListAssignableUserAccess(ctx)
	if err != nil {
		return nil, err
	}
	held, err := s.heldClientRoles(ctx, userID)
	if err != nil {
		return nil, err
	}
	systems := make([]RequestableSystem, 0, len(assignable.Systems))
	for _, system := range assignable.Systems {
		roles := make([]RequestableRole, 0, len(system.Roles))
		for _, role := range system.Roles {
			roles = append(roles, RequestableRole{
				Name:        role.Name,
				DisplayName: role.DisplayName,
				Description: role.Description,
				Held:        slices.Contains(held[system.ClientID], role.Name),
			})
		}
		if len(roles) == 0 {
			continue
		}
		systems = append(systems, RequestableSystem{ClientID: system.ClientID, DisplayName: system.DisplayName, Roles: roles})
	}
	slices.SortFunc(systems, func(a, b RequestableSystem) int {
		return strings.Compare(strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName))
	})
	return systems, nil
}

// heldClientRoles: the person's application roles, given directly or through a group.
func (s *Service) heldClientRoles(ctx context.Context, userID string) (map[string][]string, error) {
	access, err := s.GetEffectiveAccess(ctx, userID, "", "")
	if err != nil {
		return nil, err
	}
	held := map[string][]string{}
	for clientID, roles := range access.ClientRoles {
		for _, role := range roles {
			held[clientID] = append(held[clientID], normalize(role))
		}
	}
	return held, nil
}

// RequestAccess files a request, in the signed-in person's name, for one role
// they can be given and do not have, unless they are already waiting for it.
func (s *Service) RequestAccess(ctx context.Context, requester AccessRequester, input AccessRequestInput) (AccessRequest, error) {
	if strings.TrimSpace(requester.UserID) == "" {
		return AccessRequest{}, fmt.Errorf("%w: sign in to request access", ErrInvalidInput)
	}
	input.SystemClientID = strings.TrimSpace(input.SystemClientID)
	input.RequestedRole = normalize(input.RequestedRole)
	input.Reason = strings.TrimSpace(input.Reason)
	if input.SystemClientID == "" || input.RequestedRole == "" {
		return AccessRequest{}, fmt.Errorf("%w: systemClientId and requestedRole are required", ErrInvalidInput)
	}
	if utf8.RuneCountInString(input.Reason) > maxAccessRequestReason {
		return AccessRequest{}, fmt.Errorf("%w: keep the reason to %d characters", ErrInvalidInput, maxAccessRequestReason)
	}

	options, err := s.AccessRequestOptions(ctx, requester.UserID)
	if err != nil {
		return AccessRequest{}, err
	}
	var role *RequestableRole
	for _, system := range options {
		if system.ClientID != input.SystemClientID {
			continue
		}
		for i := range system.Roles {
			if system.Roles[i].Name == input.RequestedRole {
				role = &system.Roles[i]
			}
		}
	}
	if role == nil {
		return AccessRequest{}, fmt.Errorf("%w: this role cannot be requested", ErrInvalidInput)
	}
	if role.Held {
		return AccessRequest{}, fmt.Errorf("%w: you already have this role", ErrInvalidInput)
	}

	existing, err := s.repository.ListAccessRequestsForUser(ctx, requester.UserID)
	if err != nil {
		return AccessRequest{}, err
	}
	for _, request := range existing {
		if request.Status == "pending" && request.SystemClientID == input.SystemClientID && request.RequestedRole == input.RequestedRole {
			return AccessRequest{}, ErrAccessRequestPending
		}
	}

	input.UserID, input.Username, input.Email = requester.UserID, requester.Username, requester.Email
	request, err := s.repository.CreateAccessRequest(ctx, input)
	if err != nil {
		return AccessRequest{}, err
	}
	if err := s.recordAudit(ctx, "access_request.created", "access-request", request.ID, request.SystemClientID, request.RequestedRole, "", map[string]any{"user_id": requester.UserID, "username": requester.Username}); err != nil {
		return AccessRequest{}, err
	}
	s.notifyAccessRequest(ctx, request)
	return request, nil
}

func (s *Service) notifyAccessRequest(ctx context.Context, request AccessRequest) {
	if s.accessNotifier == nil {
		return
	}
	who := request.Username
	if who == "" {
		who = request.Email
	}
	t := model.AccessRequested
	_, _ = s.accessNotifier.Notify(ctx, model.Notification{
		Type:       string(t),
		Title:      t.Title(),
		Severity:   t.Severity(),
		Message:    fmt.Sprintf("%s asked for %s on %s", who, request.RequestedRole, request.SystemClientID),
		TargetRole: "admin",
		// The people who can decide it, not every admin.
		Audience: model.PermissionAudience(string(authz.PermissionRBACRolesWrite)),
		UserID:   request.UserID,
		Metadata: utils.MustJSON(map[string]any{
			"access_request_id": request.ID,
			"system_client_id":  request.SystemClientID,
			"requested_role":    request.RequestedRole,
		}),
	})
}

func (s *Service) ListMyAccessRequests(ctx context.Context, userID string) ([]AccessRequest, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, fmt.Errorf("%w: sign in to see your requests", ErrInvalidInput)
	}
	return s.repository.ListAccessRequestsForUser(ctx, userID)
}

// CancelMyAccessRequest withdraws one of the person's own pending requests.
func (s *Service) CancelMyAccessRequest(ctx context.Context, userID string, id string) (AccessRequest, error) {
	request, err := s.repository.GetAccessRequest(ctx, id)
	if err != nil {
		return AccessRequest{}, err
	}
	if strings.TrimSpace(userID) == "" || request.UserID != userID {
		// Someone else's request is reported as missing.
		return AccessRequest{}, sql.ErrNoRows
	}
	if request.Status != "pending" {
		return AccessRequest{}, ErrAccessRequestDecided
	}
	cancelled, err := s.repository.UpdateAccessRequestStatus(ctx, id, "cancelled", "Withdrawn by the requester", userID)
	if errors.Is(err, sql.ErrNoRows) {
		return AccessRequest{}, ErrAccessRequestDecided
	}
	if err != nil {
		return AccessRequest{}, err
	}
	if err := s.recordAudit(ctx, "access_request.cancelled", "access-request", cancelled.ID, cancelled.SystemClientID, cancelled.RequestedRole, "", map[string]any{"by": "requester"}); err != nil {
		return AccessRequest{}, err
	}
	return cancelled, nil
}

// DecideAccessRequest approves, rejects or cancels a pending request. Approving
// gives the person the role first, through the same checks as Roles and access;
// if that fails the request stays pending.
func (s *Service) DecideAccessRequest(ctx context.Context, id string, status string, input AccessRequestDecisionInput, actorID uuid.UUID) (AccessRequest, error) {
	status = normalize(status)
	if status != "approved" && status != "rejected" && status != "cancelled" {
		return AccessRequest{}, fmt.Errorf("%w: invalid access request status", ErrInvalidInput)
	}
	input.Note = strings.TrimSpace(input.Note)
	request, err := s.repository.GetAccessRequest(ctx, id)
	if err != nil {
		return AccessRequest{}, err
	}
	if request.Status != "pending" {
		return AccessRequest{}, ErrAccessRequestDecided
	}
	if status == "approved" {
		if err := s.grantRequestedRole(ctx, request, actorID); err != nil {
			return AccessRequest{}, err
		}
	}
	reviewer := ""
	if actorID != uuid.Nil {
		reviewer = actorID.String()
	}
	decided, err := s.repository.UpdateAccessRequestStatus(ctx, id, status, input.Note, reviewer)
	if errors.Is(err, sql.ErrNoRows) {
		// Decided by someone else meanwhile; an approval's grant is harmless:
		// the person holds the role they were approved for either way.
		return AccessRequest{}, ErrAccessRequestDecided
	}
	if err != nil {
		return AccessRequest{}, err
	}
	if err := s.recordAudit(ctx, "access_request."+status, "access-request", decided.ID, decided.SystemClientID, decided.RequestedRole, "", map[string]any{"note": input.Note, "actor_id": reviewer, "user_id": decided.UserID}); err != nil {
		return AccessRequest{}, err
	}
	s.notifyAccessDecision(ctx, decided)
	return decided, nil
}

// notifyAccessDecision tells the person who asked what was decided: in their
// bell, and by email unless they turned email off. Cancelled requests and
// requests without a portal account are not announced.
func (s *Service) notifyAccessDecision(ctx context.Context, request AccessRequest) {
	if s.accessNotifier == nil || strings.TrimSpace(request.UserID) == "" {
		return
	}
	var t model.NotificationType
	switch request.Status {
	case "approved":
		t = model.AccessRequestApproved
	case "rejected":
		t = model.AccessRequestRejected
	default:
		return
	}

	application, role := request.SystemClientID, request.RequestedRole
	if system, err := s.repository.GetSystem(ctx, request.SystemClientID); err == nil {
		application = firstNonEmpty(system.DisplayName, application)
		for _, candidate := range system.Roles {
			if candidate.Name == request.RequestedRole {
				role = firstNonEmpty(candidate.DisplayName, role)
			}
		}
	}

	var message string
	if t == model.AccessRequestApproved {
		message = fmt.Sprintf("You now have %s in %s.", role, application)
	} else {
		message = fmt.Sprintf("Your request for %s in %s was not approved.", role, application)
	}
	if note := strings.TrimSpace(request.DecisionNote); note != "" {
		message += " Note from the reviewer: " + note
	}

	notification := model.Notification{
		Type:       string(t),
		Title:      t.Title(),
		Severity:   t.Severity(),
		Message:    message,
		TargetRole: "user",
		Audience:   model.UserAudience(request.UserID),
		UserID:     request.UserID,
		Metadata: utils.MustJSON(map[string]any{
			"access_request_id": request.ID,
			"system_client_id":  request.SystemClientID,
			"requested_role":    request.RequestedRole,
			"status":            request.Status,
		}),
		Deliveries: []model.NotificationDeliveryRequest{{
			Channel:     model.NotificationChannelInApp,
			Recipient:   map[string]any{"user_id": request.UserID},
			Payload:     map[string]any{"title": t.Title(), "message": message, "type": string(t), "severity": t.Severity()},
			MaxAttempts: 1,
		}},
	}
	if email := strings.TrimSpace(request.Email); email != "" {
		portal := strings.TrimSpace(s.frontendBaseURL)
		notification.Deliveries = append(notification.Deliveries, model.NotificationDeliveryRequest{
			Channel:      model.NotificationChannelEmail,
			Recipient:    map[string]any{"name": request.Username, "email": email},
			TemplateName: "notification",
			TemplateData: map[string]any{
				"Name":        request.Username,
				"Subject":     t.Title(),
				"Heading":     t.Title(),
				"Message":     message,
				"ActionLabel": "Open the portal",
				"ActionURL":   portal,
			},
			Payload:     map[string]any{"subject": t.Title(), "text_body": message},
			MaxAttempts: 5,
		})
	}
	_, _ = s.accessNotifier.Notify(ctx, notification)
}

func (s *Service) grantRequestedRole(ctx context.Context, request AccessRequest, actorID uuid.UUID) error {
	if strings.TrimSpace(request.UserID) == "" {
		return fmt.Errorf("%w: the request does not name a portal account; give the role from Roles and access", ErrInvalidInput)
	}
	user, err := s.lookupUser(request.UserID, "", "")
	if err != nil {
		return err
	}
	current := directUserAccess(user)
	clientRoles := map[string][]string{}
	for clientID, roles := range current.ClientRoles {
		clientRoles[clientID] = append([]string{}, roles...)
	}
	if !slices.Contains(clientRoles[request.SystemClientID], request.RequestedRole) {
		clientRoles[request.SystemClientID] = append(clientRoles[request.SystemClientID], request.RequestedRole)
	}
	_, err = s.UpdateUserAccess(ctx, request.UserID, UpdateUserAccessRequest{
		RealmRoles:  current.RealmRoles,
		ClientRoles: clientRoles,
	}, actorID)
	return err
}
