package users

import (
	"context"
	"errors"
	"fmt"
	"github.com/moh-sso-dashboard/internal/authz"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/accesswarnings"
	"github.com/moh-sso-dashboard/internal/config"
	"github.com/moh-sso-dashboard/internal/http/apierror"
	"github.com/moh-sso-dashboard/internal/keycloak"
	models "github.com/moh-sso-dashboard/internal/model"
	sharedservice "github.com/moh-sso-dashboard/internal/service"
	"github.com/moh-sso-dashboard/internal/utils"
)

var errSelfDisable = apierror.New(http.StatusForbidden, "SELF_DISABLE_FORBIDDEN", "You cannot disable your own account")
var errSelfDelete = apierror.New(http.StatusForbidden, "SELF_DELETE_FORBIDDEN", "You cannot delete your own account")

type CreateUserRequest struct {
	Username      string `json:"username"`
	Email         string `json:"email"`
	FirstName     string `json:"first_name,omitempty"`
	LastName      string `json:"last_name,omitempty"`
	FullName      string `json:"full_name,omitempty"`
	Enabled       *bool  `json:"enabled,omitempty"`
	EmailVerified *bool  `json:"email_verified,omitempty"`
	// SendInvite: nil (left out) or true emails the person a link to verify
	// their email and set a password; false sends nothing. There is no
	// password field: people set their own through that link. Roles are given
	// separately, through the user access endpoints.
	SendInvite   *bool  `json:"send_invite,omitempty"`
	PhoneNumber  string `json:"phone_number,omitempty"`
	JobTitle     string `json:"job_title,omitempty"`
	Organisation string `json:"organisation,omitempty"`
}

type UpdateUserRequest struct {
	ID            string `json:"id"`
	Username      string `json:"username,omitempty"`
	Email         string `json:"email,omitempty"`
	FirstName     string `json:"first_name,omitempty"`
	LastName      string `json:"last_name,omitempty"`
	Enabled       *bool  `json:"enabled,omitempty"`
	EmailVerified *bool  `json:"email_verified,omitempty"`
	// Omitted keeps the current value; an empty string clears it.
	PhoneNumber  *string `json:"phone_number,omitempty"`
	JobTitle     *string `json:"job_title,omitempty"`
	Organisation *string `json:"organisation,omitempty"`
}

type Service struct {
	importJobs       ImportJobStore
	importObserver   func(context.Context, *UserImportJob, *ImportUserRow)
	repo             Repository
	notifications    sharedservice.NotificationsService
	cfg              *config.Config
	serviceOnlyRoles ServiceOnlyRoleChecker
	accessRemoval    AccessRoleRemovalHook
	accountEvents    AccountEventHook

	accountRequests     AccountRequestStore
	accountApplications AccountApplicationCatalog
	accountWorkAreas    AccountWorkAreas
	// accountRequestMailer emails the link that confirms a request's address.
	accountRequestMailer AccountRequestMailer
}

// AccessRoleRemovalHook is told, after the fact, that client roles were removed
// from a person, so access to a registered identity-sync application can be ended
// fully (its sessions included). An error never undoes the role removal; the
// hook records the failure itself (audit and revocation status).
type AccessRoleRemovalHook interface {
	ClientRolesRemoved(ctx context.Context, userID, clientID string, roles []string, actorID string) error
}

// SetAccessRoleRemovalHook enables identity-sync revocation on client-role removal.
// A nil hook disables it.
func (s *Service) SetAccessRoleRemovalHook(hook AccessRoleRemovalHook) {
	s.accessRemoval = hook
}

// AccessRoleGrantHook is optionally implemented by the AccessRoleRemovalHook. It
// is told, after the fact, that client roles were granted to a person, so an
// active identity-sync revocation for that application can be restored
// explicitly by the granting admin. An error never undoes the grant.
type AccessRoleGrantHook interface {
	ClientRolesAdded(ctx context.Context, userID, clientID string, roles []string, actorID string) error
}

// warningCoder is implemented by hook errors that carry a stable warning code
// (identityreconcile.IncompleteRevocationError).
type warningCoder interface {
	WarningCode() string
}

func (s *Service) clientRolesRemoved(ctx context.Context, userID, clientID string, roles []string, adminID uuid.UUID) {
	s.clientAccessChanged(ctx, userID, clientID, nil, roles)
	if s == nil || s.accessRemoval == nil || len(roles) == 0 {
		return
	}
	err := s.accessRemoval.ClientRolesRemoved(ctx, userID, clientID, roles, adminID.String())
	if err == nil {
		return
	}
	log.Printf("WARN: client roles removed from user %s on %s, but access removal is incomplete: %v", userID, clientID, err)
	code := accesswarnings.CodeRevocationIncomplete
	var coded warningCoder
	if errors.As(err, &coded) && coded.WarningCode() != "" {
		code = coded.WarningCode()
	}
	// The role removal stands; the caller and the admins are told what is left.
	accesswarnings.Add(ctx, accesswarnings.Warning{Code: code, ClientID: clientID, UserID: userID, Message: err.Error()})
	nt := models.IdentitySyncRevocationIncomplete
	s.notify(ctx, models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    fmt.Sprintf("Access to %s was removed from user %s, but not every session was ended: %v", clientID, userID, err),
		TargetRole: "admin",
		UserID:     userID,
		ClientID:   clientID,
		Metadata: utils.MustJSON(map[string]any{
			"user_id":   userID,
			"client_id": clientID,
			"roles":     roles,
			"code":      code,
			"admin_id":  adminID.String(),
			"action":    "identity-sync revocations --resume --app " + clientID,
		}),
	})
}

func (s *Service) clientRolesAdded(ctx context.Context, userID, clientID string, roles []string, adminID uuid.UUID) {
	s.clientAccessChanged(ctx, userID, clientID, roles, nil)
	if s == nil || s.accessRemoval == nil || len(roles) == 0 {
		return
	}
	grants, ok := s.accessRemoval.(AccessRoleGrantHook)
	if !ok {
		return
	}
	if err := grants.ClientRolesAdded(ctx, userID, clientID, roles, adminID.String()); err != nil {
		log.Printf("WARN: client roles granted to user %s on %s, but the identity-sync restore was not recorded: %v", userID, clientID, err)
		accesswarnings.Add(ctx, accesswarnings.Warning{Code: accesswarnings.CodeRestoreFailed, ClientID: clientID, UserID: userID, Message: err.Error()})
	}
}

// ErrServiceOnlyRole is returned when an administrator tries to give a person a client
// role reserved for Keycloak service accounts.
var ErrServiceOnlyRole = errors.New("service-only system roles cannot be granted to people")

// ServiceOnlyRoleChecker reports whether a client role is reserved for service accounts.
type ServiceOnlyRoleChecker interface {
	IsServiceOnlyRole(ctx context.Context, clientID string, roleName string) (bool, error)
}

// SetServiceOnlyRoleChecker enables the service-only role guard on direct client-role grants.
func (s *Service) SetServiceOnlyRoleChecker(checker ServiceOnlyRoleChecker) {
	s.serviceOnlyRoles = checker
}

// ErrClientMismatch is returned when a request names a client by clientId and
// by internal ID, and the two are different clients.
var ErrClientMismatch = errors.New("clientUuid does not belong to clientId")

// targetClientUUID returns the internal ID of the client named clientID, from
// Keycloak. Role checks (service-only roles), audit and notifications all use
// clientID, so the grant must go to that same client: an internal ID sent with
// the request is only accepted when it is that client's.
func (s *Service) targetClientUUID(clientID, provided string) (string, error) {
	resolved, err := s.repo.ClientUUID(clientID)
	if err != nil {
		return "", fmt.Errorf("resolve client %q: %w", clientID, err)
	}
	if provided != "" && !strings.EqualFold(strings.TrimSpace(provided), resolved) {
		return "", fmt.Errorf("%w: %s", ErrClientMismatch, clientID)
	}
	return resolved, nil
}

func (s *Service) rejectServiceOnlyRoles(ctx context.Context, clientID string, roles []string) error {
	if s.serviceOnlyRoles == nil {
		return nil
	}
	for _, role := range roles {
		serviceOnly, err := s.serviceOnlyRoles.IsServiceOnlyRole(ctx, clientID, role)
		if err != nil {
			return fmt.Errorf("check service-only role: %w", err)
		}
		if serviceOnly {
			return fmt.Errorf("%w: %s/%s", ErrServiceOnlyRole, clientID, role)
		}
	}
	return nil
}

func NewService(
	repo Repository,
	notifications sharedservice.NotificationsService,
	cfg ...*config.Config,
) *Service {
	var appConfig *config.Config
	if len(cfg) > 0 {
		appConfig = cfg[0]
	}

	return &Service{
		repo:          repo,
		notifications: notifications,
		cfg:           appConfig,
	}
}

// ----------------------------------------------------
// USER LIFECYCLE
// ----------------------------------------------------

// Outcomes of the onboarding email for a newly created account.
const (
	InviteSent         = "sent"
	InviteFailed       = "failed"
	InviteNotRequested = "not_requested"
	// InviteDeferred: the account was created disabled. Keycloak refuses to
	// email a disabled account, so the link is sent when it is enabled.
	InviteDeferred = "deferred"
)

// inviteOnEnable emails the onboarding link to an account that has just been
// enabled and has not set a password yet: one created disabled, whose invite
// was deferred. It returns "" when no email was due.
func (s *Service) inviteOnEnable(ctx context.Context, before *models.User) string {
	if before == nil || before.Enabled || !before.RequirePwdChange || strings.TrimSpace(before.Email) == "" {
		return ""
	}
	return s.sendNewUserInvite(ctx, before.ID)
}

// sendNewUserInvite emails a new account its onboarding link. A failure never
// undoes the account: it is reported so the link can be sent again.
func (s *Service) sendNewUserInvite(ctx context.Context, userID string) string {
	if err := s.repo.SendUserOnboardingEmail(ctx, userID); err != nil {
		log.Printf("WARN: user %s was created but the onboarding email failed: %v", userID, err)
		return InviteFailed
	}
	return InviteSent
}

// CreateUserAndInvite creates the account and, unless the request says not to,
// emails the onboarding link once. It returns the email's outcome.
func (s *Service) CreateUserAndInvite(
	ctx context.Context,
	req CreateUserRequest,
	adminID uuid.UUID,
) (*models.User, string, error) {
	if s == nil {
		return nil, "", errors.New("user service is nil")
	}

	if s.repo == nil {
		return nil, "", errors.New("user repository is nil")
	}

	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(req.Email)
	req.FirstName = strings.TrimSpace(req.FirstName)
	req.LastName = strings.TrimSpace(req.LastName)
	req.FullName = strings.TrimSpace(req.FullName)

	if req.Username == "" {
		return nil, "", apierror.New(http.StatusBadRequest, "VALIDATION_FAILED", "Username is required")
	}

	if req.Email == "" {
		return nil, "", apierror.New(http.StatusBadRequest, "VALIDATION_FAILED", "Email is required")
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	emailVerified := false
	if req.EmailVerified != nil {
		emailVerified = *req.EmailVerified
	}

	if req.FirstName == "" && req.LastName == "" && req.FullName != "" {
		firstName, lastName := splitFullName(req.FullName)
		req.FirstName = firstName
		req.LastName = lastName
	}

	user := &models.User{
		Username:      req.Username,
		Email:         req.Email,
		FirstName:     req.FirstName,
		LastName:      req.LastName,
		FullName:      fullName(req.FirstName, req.LastName),
		Enabled:       enabled,
		EmailVerified: emailVerified,
	}
	if err := s.applyProfile(
		profileTarget{&user.PhoneNumber, &user.JobTitle, &user.Organisation},
		profileInput{&req.PhoneNumber, &req.JobTitle, &req.Organisation},
	); err != nil {
		return nil, "", err
	}

	kcID, err := s.repo.CreateUser(user)
	if err != nil {
		return nil, "", fmt.Errorf("create user: %w", err)
	}

	user.ID = kcID
	s.syncSMSPhone(ctx, user.ID, "", user.PhoneNumber)

	invite := InviteNotRequested
	if req.SendInvite == nil || *req.SendInvite {
		invite = InviteDeferred
		if user.Enabled {
			invite = s.sendNewUserInvite(ctx, user.ID)
		}
	}

	nt := models.UserCreated
	s.notify(ctx, models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    "New user account created",
		TargetRole: "admin",
		UserID:     user.ID,
		Metadata: utils.MustJSON(map[string]any{
			"user_id":          user.ID,
			"username":         user.Username,
			"email":            user.Email,
			"first_name":       user.FirstName,
			"last_name":        user.LastName,
			"enabled":          user.Enabled,
			"email_verified":   user.EmailVerified,
			"onboarding_email": invite,
			"admin_id":         adminID.String(),
		}),
	})

	return user, invite, nil
}

// UpdateUserAndInvite updates the account and, when it enables an account
// that never set a password, emails the onboarding link. It returns that
// email's outcome, or "" when none was due.
func (s *Service) UpdateUserAndInvite(
	ctx context.Context,
	req UpdateUserRequest,
	adminID uuid.UUID,
) (*models.User, string, error) {
	if s == nil {
		return nil, "", errors.New("user service is nil")
	}

	if s.repo == nil {
		return nil, "", errors.New("user repository is nil")
	}

	req.ID = strings.TrimSpace(req.ID)
	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(req.Email)
	req.FirstName = strings.TrimSpace(req.FirstName)
	req.LastName = strings.TrimSpace(req.LastName)

	if req.ID == "" {
		return nil, "", errors.New("user id is required")
	}

	userID, err := uuid.Parse(req.ID)
	if err != nil {
		return nil, "", fmt.Errorf("invalid user id: %w", err)
	}
	if req.Enabled != nil && !*req.Enabled && userID == adminID {
		return nil, "", errSelfDisable
	}

	current, err := s.repo.GetUserByID(userID)
	if err != nil {
		return nil, "", fmt.Errorf("get user before update: %w", err)
	}
	before := *current

	enabled := current.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	emailVerified := current.EmailVerified
	if req.EmailVerified != nil {
		emailVerified = *req.EmailVerified
	}
	// A new address is not verified until its owner verifies it: keeping the
	// old flag would let password and onboarding emails go to an address
	// nobody has confirmed.
	if req.Email != "" && !strings.EqualFold(req.Email, current.Email) {
		emailVerified = false
	}

	updated := &models.User{
		ID:            req.ID,
		Username:      firstNonEmpty(req.Username, current.Username),
		Email:         firstNonEmpty(req.Email, current.Email),
		FirstName:     firstNonEmpty(req.FirstName, current.FirstName),
		LastName:      firstNonEmpty(req.LastName, current.LastName),
		Enabled:       enabled,
		EmailVerified: emailVerified,
		PhoneNumber:   current.PhoneNumber,
		JobTitle:      current.JobTitle,
		Organisation:  current.Organisation,
	}
	if err := s.applyProfile(
		profileTarget{&updated.PhoneNumber, &updated.JobTitle, &updated.Organisation},
		profileInput{req.PhoneNumber, req.JobTitle, req.Organisation},
	); err != nil {
		return nil, "", err
	}

	updated.FullName = fullName(updated.FirstName, updated.LastName)

	if err := s.repo.UpdateUser(updated); err != nil {
		return nil, "", fmt.Errorf("update user: %w", err)
	}
	invite := ""
	if updated.Enabled {
		invite = s.inviteOnEnable(ctx, &before)
	}
	s.syncSMSPhone(ctx, updated.ID, current.PhoneNumber, updated.PhoneNumber)

	if updated.Enabled != before.Enabled {
		s.announceEnabledChange(ctx, before, updated.Enabled, adminID)
		if !profileChanged(before, *updated) {
			return updated, invite, nil
		}
	}

	nt := models.UserUpdated
	s.notify(ctx, models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    "User account updated",
		TargetRole: "admin",
		UserID:     updated.ID,
		Metadata: utils.MustJSON(map[string]any{
			"user_id":          updated.ID,
			"previous_email":   current.Email,
			"email":            updated.Email,
			"previous_enabled": current.Enabled,
			"enabled":          updated.Enabled,
			"email_verified":   updated.EmailVerified,
			"admin_id":         adminID.String(),
		}),
	})

	return updated, invite, nil
}

// profileChanged reports whether an edit changed anything but the enabled flag.
func profileChanged(before, after models.User) bool {
	return before.Username != after.Username || before.Email != after.Email ||
		before.FirstName != after.FirstName || before.LastName != after.LastName ||
		before.EmailVerified != after.EmailVerified || before.PhoneNumber != after.PhoneNumber ||
		before.JobTitle != after.JobTitle || before.Organisation != after.Organisation
}

// SetUserEnabledAndInvite enables or disables the account. Enabling an account
// that never set a password emails it the onboarding link; the email's outcome
// is returned, or "" when none was due.
func (s *Service) SetUserEnabledAndInvite(
	ctx context.Context,
	userID uuid.UUID,
	enabled bool,
	adminID uuid.UUID,
) (string, error) {
	if s == nil {
		return "", errors.New("user service is nil")
	}

	if s.repo == nil {
		return "", errors.New("user repository is nil")
	}

	if userID == uuid.Nil {
		return "", errors.New("user id is required")
	}
	if !enabled && userID == adminID {
		return "", errSelfDisable
	}

	user, err := s.repo.GetUserByID(userID)
	if err != nil {
		return "", fmt.Errorf("get user before toggle enabled: %w", err)
	}
	before := *user

	if user.Enabled == enabled {
		return "", nil
	}

	if err := s.repo.ToggleUserEnabled(ctx, userID.String(), enabled); err != nil {
		return "", fmt.Errorf("toggle user enabled: %w", err)
	}
	s.announceEnabledChange(ctx, before, enabled, adminID)
	invite := ""
	if enabled {
		invite = s.inviteOnEnable(ctx, &before)
	}

	return invite, nil
}

// UserSessionEnder ends every session of a user, offline sessions included.
// The Keycloak repository implements it.
type UserSessionEnder interface {
	EndUserSessions(ctx context.Context, userID string) error
}

// disabledSessionsTimeout bounds ending a disabled user's sessions, which runs
// after the response so the disable stays inside the write timeout.
const disabledSessionsTimeout = 30 * time.Second

// endDisabledUserSessions signs a disabled person out everywhere in the
// background. Keycloak already refuses a disabled user's refresh tokens, but an
// offline session (a phone app's) would work again after a re-enable, so it is
// revoked, not left to expire.
func (s *Service) endDisabledUserSessions(ctx context.Context, userID string) {
	ender, ok := s.repo.(UserSessionEnder)
	if !ok || strings.TrimSpace(userID) == "" {
		return
	}
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), disabledSessionsTimeout)
	go func() {
		defer cancel()
		if err := ender.EndUserSessions(work, userID); err != nil {
			log.Printf("WARN: user %s was disabled, but not all of their sessions could be ended: %v", userID, err)
		}
	}()
}

// announceEnabledChange tells the applications and administrators that an
// account was enabled or disabled, whichever route changed it: the account
// event, the notification and, for a disable, the administrators' email.
func (s *Service) announceEnabledChange(ctx context.Context, user models.User, enabled bool, adminID uuid.UUID) {
	if !enabled {
		s.endDisabledUserSessions(ctx, user.ID)
	}
	event := AccountEventDisabled
	if enabled {
		event = AccountEventEnabled
	}
	s.accountChanged(ctx, event, user.ID, s.eventApplications(ctx, user.ID))

	var nt models.NotificationType
	msg := "User account updated"

	if enabled {
		nt = models.UserEnabled
		msg = "User account enabled"
	} else {
		nt = models.UserDisabled
		msg = "User account disabled"
	}

	notification := models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    msg,
		TargetRole: "admin",
		UserID:     user.ID,
		Metadata: utils.MustJSON(map[string]any{
			"user_id":          user.ID,
			"username":         user.Username,
			"email":            user.Email,
			"previous_enabled": user.Enabled,
			"enabled":          enabled,
			"admin_id":         adminID.String(),
		}),
	}

	if !enabled {
		s.attachAdminEmailDelivery(
			&notification,
			"user-disabled",
			"User account disabled",
			fmt.Sprintf("User account %s was disabled.", user.Username),
			map[string]any{
				"Name":      s.systemAdminName(),
				"Platform":  s.platformName(),
				"Username":  user.Username,
				"Email":     user.Email,
				"ActionURL": s.adminUsersURL(),
				"Details": fmt.Sprintf(
					"User ID: %s\nUsername: %s\nEmail: %s\nPrevious Enabled: %v\nEnabled: %v\nAdmin ID: %s",
					user.ID,
					user.Username,
					user.Email,
					user.Enabled,
					enabled,
					adminID.String(),
				),
			},
		)
	}

	s.notify(ctx, notification)
}

func (s *Service) DeleteUser(
	ctx context.Context,
	id uuid.UUID,
	adminID uuid.UUID,
) error {
	if s == nil {
		return errors.New("user service is nil")
	}

	if s.repo == nil {
		return errors.New("user repository is nil")
	}

	if id == uuid.Nil {
		return errors.New("user id is required")
	}
	if id == adminID {
		return errSelfDelete
	}

	user, err := s.repo.GetUserByID(id)
	if err != nil {
		return fmt.Errorf("get user before delete: %w", err)
	}

	// Who to tell is read before the account, and its roles, are gone.
	applications := s.eventApplications(ctx, id.String())
	if err := s.repo.DeleteUser(id.String()); err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	s.accountChanged(ctx, AccountEventDeleted, id.String(), applications)

	nt := models.UserDeleted
	notification := models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    "User account deleted",
		TargetRole: "admin",
		UserID:     user.ID,
		Metadata: utils.MustJSON(map[string]any{
			"user_id":  user.ID,
			"username": user.Username,
			"email":    user.Email,
			"admin_id": adminID.String(),
		}),
	}

	s.attachAdminEmailDelivery(
		&notification,
		"user-deleted",
		"User account deleted",
		fmt.Sprintf("User account %s was deleted.", user.Username),
		map[string]any{
			"Name":      s.systemAdminName(),
			"Platform":  s.platformName(),
			"Username":  user.Username,
			"Email":     user.Email,
			"ActionURL": s.adminUsersURL(),
			"Details": fmt.Sprintf(
				"User ID: %s\nUsername: %s\nEmail: %s\nAdmin ID: %s",
				user.ID,
				user.Username,
				user.Email,
				adminID.String(),
			),
		},
	)

	s.notify(ctx, notification)

	return nil
}

func (s *Service) GetUser(id uuid.UUID) (*models.User, error) {
	if s == nil {
		return nil, errors.New("user service is nil")
	}

	if s.repo == nil {
		return nil, errors.New("user repository is nil")
	}

	if id == uuid.Nil {
		return nil, errors.New("user id is required")
	}

	user, err := s.repo.GetUserByID(id)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}

	return user, nil
}

func (s *Service) ListUsers() ([]models.User, error) {
	if s == nil {
		return nil, errors.New("user service is nil")
	}

	if s.repo == nil {
		return nil, errors.New("user repository is nil")
	}

	users, err := s.repo.ListUsers()
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}

	return users, nil
}

func (s *Service) SyncUsersFromKeycloak(ctx context.Context) (int, error) {
	if s == nil {
		return 0, errors.New("user service is nil")
	}

	if s.repo == nil {
		return 0, errors.New("user repository is nil")
	}

	return s.repo.SyncUsersFromKeycloak(ctx)
}

// ----------------------------------------------------
// USER EMAIL ACTIONS
// ----------------------------------------------------

func (s *Service) SendUserOnboardingEmail(
	ctx context.Context,
	userID uuid.UUID,
	adminID uuid.UUID,
) error {
	if s == nil {
		return errors.New("user service is nil")
	}

	if s.repo == nil {
		return errors.New("user repository is nil")
	}

	if userID == uuid.Nil {
		return errors.New("user id is required")
	}

	user, err := s.repo.GetUserByID(userID)
	if err != nil {
		return fmt.Errorf("get user before sending onboarding email: %w", err)
	}

	if err := s.repo.SendUserOnboardingEmail(ctx, userID.String()); err != nil {
		return fmt.Errorf("send onboarding email: %w", err)
	}

	nt := models.UserInvitationSent
	notification := models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    "User onboarding email sent",
		TargetRole: "admin",
		UserID:     user.ID,
		Metadata: utils.MustJSON(map[string]any{
			"user_id":  user.ID,
			"username": user.Username,
			"email":    user.Email,
			"admin_id": adminID.String(),
		}),
	}

	s.notify(ctx, notification)

	return nil
}

func (s *Service) SendUserVerificationEmail(
	ctx context.Context,
	userID uuid.UUID,
	adminID uuid.UUID,
) error {
	if s == nil {
		return errors.New("user service is nil")
	}

	if s.repo == nil {
		return errors.New("user repository is nil")
	}

	if userID == uuid.Nil {
		return errors.New("user id is required")
	}

	user, err := s.repo.GetUserByID(userID)
	if err != nil {
		return fmt.Errorf("get user before sending verification email: %w", err)
	}

	if err := s.repo.SendUserVerificationEmail(ctx, userID.String()); err != nil {
		return fmt.Errorf("send verification email: %w", err)
	}

	nt := models.UserVerificationEmailSent
	notification := models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    "User verification email sent",
		TargetRole: "admin",
		UserID:     user.ID,
		Metadata: utils.MustJSON(map[string]any{
			"user_id":        user.ID,
			"username":       user.Username,
			"email":          user.Email,
			"email_verified": user.EmailVerified,
			"admin_id":       adminID.String(),
		}),
	}

	s.notify(ctx, notification)

	return nil
}

func (s *Service) SendUserPasswordResetEmail(
	ctx context.Context,
	userID uuid.UUID,
	adminID uuid.UUID,
) error {
	if s == nil {
		return errors.New("user service is nil")
	}

	if s.repo == nil {
		return errors.New("user repository is nil")
	}

	if userID == uuid.Nil {
		return errors.New("user id is required")
	}

	user, err := s.repo.GetUserByID(userID)
	if err != nil {
		return fmt.Errorf("get user before password reset: %w", err)
	}

	if err := s.repo.SendUserPasswordResetEmail(ctx, userID.String()); err != nil {
		return fmt.Errorf("send password reset email: %w", err)
	}

	nt := models.UserPasswordReset
	notification := models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    "User password reset email sent",
		TargetRole: "admin",
		UserID:     user.ID,
		Metadata: utils.MustJSON(map[string]any{
			"user_id":  user.ID,
			"username": user.Username,
			"email":    user.Email,
			"admin_id": adminID.String(),
		}),
	}

	s.attachAdminEmailDelivery(
		&notification,
		"user-password-reset",
		"User password reset",
		fmt.Sprintf("Password reset was triggered for user %s.", user.Username),
		map[string]any{
			"Name":      s.systemAdminName(),
			"Platform":  s.platformName(),
			"Username":  user.Username,
			"Email":     user.Email,
			"ActionURL": s.adminUsersURL(),
			"Details": fmt.Sprintf(
				"User ID: %s\nUsername: %s\nEmail: %s\nAdmin ID: %s",
				user.ID,
				user.Username,
				user.Email,
				adminID.String(),
			),
		},
	)

	s.notify(ctx, notification)

	return nil
}

// ----------------------------------------------------
// CLIENT ROLES
// ----------------------------------------------------

func (s *Service) GetUserClientRoles(
	ctx context.Context,
	userID uuid.UUID,
) ([]keycloak.UserClientRoleAssignment, error) {
	if s == nil {
		return nil, errors.New("user service is nil")
	}

	if s.repo == nil {
		return nil, errors.New("user repository is nil")
	}

	if userID == uuid.Nil {
		return nil, errors.New("user id is required")
	}

	return s.repo.GetUserClientRoles(ctx, userID.String())
}

func (s *Service) UpdateUserRealmRoles(
	ctx context.Context,
	userID uuid.UUID,
	roles []string,
	adminID uuid.UUID,
) error {
	if s == nil {
		return errors.New("user service is nil")
	}

	if s.repo == nil {
		return errors.New("user repository is nil")
	}

	if userID == uuid.Nil {
		return errors.New("user id is required")
	}

	roles = normalizeRoleNames(roles)

	user, err := s.repo.GetUserByID(userID)
	if err != nil {
		return fmt.Errorf("get user before realm role update: %w", err)
	}

	currentSet := make(map[string]bool)
	for _, role := range normalizeRoleNames(user.RealmRoles) {
		currentSet[role] = true
	}

	desiredSet := make(map[string]bool)
	for _, role := range roles {
		desiredSet[role] = true
	}

	var toAdd []string
	var toRemove []string

	for role := range desiredSet {
		if !currentSet[role] {
			toAdd = append(toAdd, role)
		}
	}

	for role := range currentSet {
		if !desiredSet[role] {
			toRemove = append(toRemove, role)
		}
	}

	if len(toAdd) > 0 {
		if err := s.repo.AddUserRealmRoles(ctx, userID.String(), toAdd); err != nil {
			return fmt.Errorf("add user realm roles: %w", err)
		}
	}

	if len(toRemove) > 0 {
		if err := s.repo.RemoveUserRealmRoles(ctx, userID.String(), toRemove); err != nil {
			return fmt.Errorf("remove user realm roles: %w", err)
		}
	}

	if len(toAdd) == 0 && len(toRemove) == 0 {
		return nil
	}

	nt := models.UserUpdated
	s.notify(ctx, models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    "User realm roles updated",
		TargetRole: "admin",
		UserID:     userID.String(),
		Metadata: utils.MustJSON(map[string]any{
			"user_id":  userID.String(),
			"username": user.Username,
			"email":    user.Email,
			"added":    toAdd,
			"removed":  toRemove,
			"roles":    roles,
			"admin_id": adminID.String(),
		}),
	})

	return nil
}

func (s *Service) GetUserClientRolesForClient(
	ctx context.Context,
	userID uuid.UUID,
	clientID string,
	clientUUID string,
) ([]keycloak.ClientRoleRep, error) {
	if s == nil {
		return nil, errors.New("user service is nil")
	}

	if s.repo == nil {
		return nil, errors.New("user repository is nil")
	}

	if userID == uuid.Nil {
		return nil, errors.New("user id is required")
	}

	clientID = strings.TrimSpace(clientID)
	clientUUID = strings.TrimSpace(clientUUID)

	if clientID == "" {
		return nil, errors.New("client id is required")
	}

	clientUUID, err := s.targetClientUUID(clientID, clientUUID)
	if err != nil {
		return nil, err
	}

	return s.repo.GetUserClientRolesForClient(
		ctx,
		userID.String(),
		clientID,
		clientUUID,
	)
}

func (s *Service) UpdateUserClientRoles(
	ctx context.Context,
	userID uuid.UUID,
	clientID string,
	clientUUID string,
	roles []string,
	adminID uuid.UUID,
) error {
	if s == nil {
		return errors.New("user service is nil")
	}

	if s.repo == nil {
		return errors.New("user repository is nil")
	}

	if userID == uuid.Nil {
		return errors.New("user id is required")
	}

	clientID = strings.TrimSpace(clientID)
	clientUUID = strings.TrimSpace(clientUUID)

	if clientID == "" {
		return errors.New("client id is required")
	}

	clientUUID, err := s.targetClientUUID(clientID, clientUUID)
	if err != nil {
		return err
	}

	roles = normalizeRoleNames(roles)

	current, err := s.repo.GetUserClientRolesForClient(
		ctx,
		userID.String(),
		clientID,
		clientUUID,
	)
	if err != nil {
		return fmt.Errorf("get current user client roles: %w", err)
	}

	currentSet := make(map[string]bool)
	for _, role := range current {
		roleName := strings.TrimSpace(role.Name)
		if roleName != "" {
			currentSet[roleName] = true
		}
	}

	desiredSet := make(map[string]bool)
	for _, role := range roles {
		desiredSet[role] = true
	}

	var toAdd []string
	var toRemove []string

	for role := range desiredSet {
		if !currentSet[role] {
			toAdd = append(toAdd, role)
		}
	}

	for role := range currentSet {
		if !desiredSet[role] {
			toRemove = append(toRemove, role)
		}
	}

	if len(toAdd) == 0 && len(toRemove) == 0 {
		return nil
	}

	if err := s.rejectServiceOnlyRoles(ctx, clientID, toAdd); err != nil {
		return err
	}

	if len(toAdd) > 0 {
		if err := s.repo.AddUserClientRoles(
			ctx,
			userID.String(),
			clientID,
			clientUUID,
			toAdd,
		); err != nil {
			return fmt.Errorf("add user client roles: %w", err)
		}
		s.clientRolesAdded(ctx, userID.String(), clientID, toAdd, adminID)
	}

	if len(toRemove) > 0 {
		if err := s.repo.RemoveUserClientRoles(
			ctx,
			userID.String(),
			clientID,
			clientUUID,
			toRemove,
		); err != nil {
			return fmt.Errorf("remove user client roles: %w", err)
		}
		s.clientRolesRemoved(ctx, userID.String(), clientID, toRemove, adminID)
	}

	user, err := s.repo.GetUserByID(userID)
	if err != nil {
		user = &models.User{
			ID:       userID.String(),
			Username: "unknown",
		}
	}

	nt := models.ClientRolesUpdated
	notification := models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    "User client roles updated",
		TargetRole: "admin",
		UserID:     userID.String(),
		ClientID:   clientID,
		Metadata: utils.MustJSON(map[string]any{
			"user_id":     userID.String(),
			"username":    user.Username,
			"email":       user.Email,
			"client_id":   clientID,
			"client_uuid": clientUUID,
			"added":       toAdd,
			"removed":     toRemove,
			"roles":       roles,
			"admin_id":    adminID.String(),
		}),
	}

	s.attachAdminEmailDelivery(
		&notification,
		"client-roles-updated",
		"User client roles updated",
		fmt.Sprintf("Client roles were updated for user %s.", user.Username),
		map[string]any{
			"Name":         s.systemAdminName(),
			"Platform":     s.platformName(),
			"Username":     user.Username,
			"Email":        user.Email,
			"ClientID":     clientID,
			"ClientUUID":   clientUUID,
			"AddedRoles":   strings.Join(toAdd, ", "),
			"RemovedRoles": strings.Join(toRemove, ", "),
			"ActionURL":    s.adminUsersURL(),
			"Details": fmt.Sprintf(
				"User ID: %s\nUsername: %s\nEmail: %s\nClient ID: %s\nClient UUID: %s\nAdded Roles: %s\nRemoved Roles: %s\nAll Roles: %s\nAdmin ID: %s",
				userID.String(),
				user.Username,
				user.Email,
				clientID,
				clientUUID,
				strings.Join(toAdd, ", "),
				strings.Join(toRemove, ", "),
				strings.Join(roles, ", "),
				adminID.String(),
			),
		},
	)

	s.notify(ctx, notification)

	return nil
}

func (s *Service) AddUserClientRoles(
	ctx context.Context,
	userID uuid.UUID,
	clientID string,
	clientUUID string,
	roles []string,
	adminID uuid.UUID,
) error {
	if s == nil {
		return errors.New("user service is nil")
	}

	if s.repo == nil {
		return errors.New("user repository is nil")
	}

	if userID == uuid.Nil {
		return errors.New("user id is required")
	}

	clientID = strings.TrimSpace(clientID)
	clientUUID = strings.TrimSpace(clientUUID)
	roles = normalizeRoleNames(roles)

	if clientID == "" {
		return errors.New("client id is required")
	}

	clientUUID, err := s.targetClientUUID(clientID, clientUUID)
	if err != nil {
		return err
	}

	if len(roles) == 0 {
		return nil
	}

	if err := s.rejectServiceOnlyRoles(ctx, clientID, roles); err != nil {
		return err
	}

	if err := s.repo.AddUserClientRoles(
		ctx,
		userID.String(),
		clientID,
		clientUUID,
		roles,
	); err != nil {
		return fmt.Errorf("add user client roles: %w", err)
	}
	s.clientRolesAdded(ctx, userID.String(), clientID, roles, adminID)

	user, err := s.repo.GetUserByID(userID)
	if err != nil {
		user = &models.User{
			ID:       userID.String(),
			Username: "unknown",
		}
	}

	nt := models.ClientRolesUpdated
	s.notify(ctx, models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    "User client roles added",
		TargetRole: "admin",
		UserID:     userID.String(),
		ClientID:   clientID,
		Metadata: utils.MustJSON(map[string]any{
			"user_id":     userID.String(),
			"username":    user.Username,
			"email":       user.Email,
			"client_id":   clientID,
			"client_uuid": clientUUID,
			"added":       roles,
			"admin_id":    adminID.String(),
		}),
	})

	return nil
}

func (s *Service) RemoveUserClientRoles(
	ctx context.Context,
	userID uuid.UUID,
	clientID string,
	clientUUID string,
	roles []string,
	adminID uuid.UUID,
) error {
	if s == nil {
		return errors.New("user service is nil")
	}

	if s.repo == nil {
		return errors.New("user repository is nil")
	}

	if userID == uuid.Nil {
		return errors.New("user id is required")
	}

	clientID = strings.TrimSpace(clientID)
	clientUUID = strings.TrimSpace(clientUUID)
	roles = normalizeRoleNames(roles)

	if clientID == "" {
		return errors.New("client id is required")
	}

	clientUUID, err := s.targetClientUUID(clientID, clientUUID)
	if err != nil {
		return err
	}

	if len(roles) == 0 {
		return nil
	}

	if err := s.repo.RemoveUserClientRoles(
		ctx,
		userID.String(),
		clientID,
		clientUUID,
		roles,
	); err != nil {
		return fmt.Errorf("remove user client roles: %w", err)
	}
	s.clientRolesRemoved(ctx, userID.String(), clientID, roles, adminID)

	user, err := s.repo.GetUserByID(userID)
	if err != nil {
		user = &models.User{
			ID:       userID.String(),
			Username: "unknown",
		}
	}

	nt := models.ClientRolesUpdated
	s.notify(ctx, models.Notification{
		Type:       string(nt),
		Title:      nt.Title(),
		Severity:   nt.Severity(),
		Message:    "User client roles removed",
		TargetRole: "admin",
		UserID:     userID.String(),
		ClientID:   clientID,
		Metadata: utils.MustJSON(map[string]any{
			"user_id":     userID.String(),
			"username":    user.Username,
			"email":       user.Email,
			"client_id":   clientID,
			"client_uuid": clientUUID,
			"removed":     roles,
			"admin_id":    adminID.String(),
		}),
	})

	return nil
}

// ----------------------------------------------------
// NOTIFICATIONS
// ----------------------------------------------------

func (s *Service) notify(
	ctx context.Context,
	notification models.Notification,
) {
	if s == nil || s.notifications == nil {
		return
	}

	if strings.TrimSpace(notification.TargetRole) == "" {
		notification.TargetRole = "admin"
	}
	notification.AddressToPermission(string(authz.PermissionUsersWrite))

	_, _ = s.notifications.Notify(ctx, notification)
}

func (s *Service) attachAdminEmailDelivery(
	notification *models.Notification,
	templateName string,
	subject string,
	textBody string,
	templateData map[string]any,
) {
	if notification == nil {
		return
	}

	adminEmail := strings.TrimSpace(s.systemAdminEmail())
	if adminEmail == "" {
		return
	}

	if templateData == nil {
		templateData = map[string]any{}
	}

	if _, ok := templateData["Name"]; !ok {
		templateData["Name"] = s.systemAdminName()
	}

	if _, ok := templateData["Platform"]; !ok {
		templateData["Platform"] = s.platformName()
	}

	if _, ok := templateData["ActionURL"]; !ok {
		templateData["ActionURL"] = s.adminUsersURL()
	}

	notification.Deliveries = []models.NotificationDeliveryRequest{
		{
			Channel: models.NotificationChannelInApp,
			Recipient: map[string]any{
				"target_role": notification.TargetRole,
			},
			Payload: map[string]any{
				"title":    notification.Title,
				"message":  notification.Message,
				"type":     notification.Type,
				"severity": notification.Severity,
			},
			MaxAttempts: 1,
		},
		{
			Channel: models.NotificationChannelEmail,
			Recipient: map[string]any{
				"name":  s.systemAdminName(),
				"email": adminEmail,
			},
			TemplateName: templateName,
			TemplateData: templateData,
			Payload: map[string]any{
				"subject":   subject,
				"text_body": textBody,
			},
			MaxAttempts: 5,
		},
	}
}

// ----------------------------------------------------
// CONFIG HELPERS
// ----------------------------------------------------

func (s *Service) platformName() string {
	if s != nil && s.cfg != nil && strings.TrimSpace(s.cfg.Notification.PlatformName) != "" {
		return strings.TrimSpace(s.cfg.Notification.PlatformName)
	}

	return "MOH Integrated Health Portal"
}

func (s *Service) systemAdminName() string {
	if s != nil && s.cfg != nil && strings.TrimSpace(s.cfg.Notification.SystemAdminName) != "" {
		return strings.TrimSpace(s.cfg.Notification.SystemAdminName)
	}

	return "System Administrator"
}

func (s *Service) systemAdminEmail() string {
	if s != nil && s.cfg != nil && strings.TrimSpace(s.cfg.Notification.SystemAdminEmail) != "" {
		return strings.TrimSpace(s.cfg.Notification.SystemAdminEmail)
	}

	return ""
}

func (s *Service) adminDashboardURL() string {
	if s != nil && s.cfg != nil && strings.TrimSpace(s.cfg.Notification.AdminDashboardURL) != "" {
		return strings.TrimSpace(s.cfg.Notification.AdminDashboardURL)
	}

	return "http://localhost:3000/admin/home"
}

func (s *Service) adminUsersURL() string {
	base := strings.TrimRight(s.adminDashboardURL(), "/")

	if strings.HasSuffix(base, "/admin/home") {
		return strings.TrimSuffix(base, "/admin/home") + "/admin/users"
	}

	return base + "/users"
}

// ----------------------------------------------------
// HELPERS
// ----------------------------------------------------

func normalizeRoleNames(roles []string) []string {
	if len(roles) == 0 {
		return []string{}
	}

	seen := make(map[string]bool)
	out := make([]string, 0, len(roles))

	for _, role := range roles {
		role = strings.TrimSpace(role)
		if role == "" {
			continue
		}

		if seen[role] {
			continue
		}

		seen[role] = true
		out = append(out, role)
	}

	return out
}

func splitFullName(name string) (string, string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ""
	}

	parts := strings.Fields(name)
	if len(parts) == 1 {
		return parts[0], ""
	}

	return parts[0], strings.Join(parts[1:], " ")
}

func fullName(firstName string, lastName string) string {
	return strings.TrimSpace(
		strings.Join(
			[]string{
				strings.TrimSpace(firstName),
				strings.TrimSpace(lastName),
			},
			" ",
		),
	)
}

func firstNonEmpty(value string, fallback string) string {
	value = strings.TrimSpace(value)
	if value != "" {
		return value
	}

	return strings.TrimSpace(fallback)
}
