package email

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/moh-sso-dashboard/internal/config"
	emailutil "github.com/moh-sso-dashboard/internal/email"
	healthcontextfeature "github.com/moh-sso-dashboard/internal/features/health_context"
	rbacfeature "github.com/moh-sso-dashboard/internal/features/rbac"
	userRepository "github.com/moh-sso-dashboard/internal/features/users"
	"github.com/moh-sso-dashboard/internal/model"
	repository "github.com/moh-sso-dashboard/internal/repository/email"
	sharedservice "github.com/moh-sso-dashboard/internal/service"
)

type Service struct {
	email          sharedservice.EmailService
	repo           repository.EmailRepository
	rbacRepo       rbacfeature.Repository
	userRepo       userRepository.UserRepository
	healthContexts *healthcontextfeature.Service
	cfg            *config.Config
	blobs          emailutil.AttachmentBlobs
}

func NewService(email sharedservice.EmailService, repo repository.EmailRepository) *Service {
	return &Service{
		email: email,
		repo:  repo,
	}
}

func (s *Service) SetRBACRepository(repo rbacfeature.Repository) {
	if s == nil {
		return
	}
	s.rbacRepo = repo
}

func (s *Service) SetUserRepository(repo userRepository.UserRepository) {
	if s == nil {
		return
	}
	s.userRepo = repo
}

func (s *Service) SetHealthContextService(service *healthcontextfeature.Service) {
	if s == nil {
		return
	}
	s.healthContexts = service
}

func (s *Service) Send(ctx context.Context, msg model.Message) error {
	return s.email.Send(ctx, msg)
}

func (s *Service) Queue(ctx context.Context, msg model.Message) error {
	return s.email.Queue(ctx, msg)
}

// QueueToEach queues one copy of msg for each person, addressed to them
// alone. The attachments are checked once and stored once; every copy refers
// to the stored files. It returns how many copies it queued.
func (s *Service) QueueToEach(ctx context.Context, msg model.Message, people []model.Address) (int, error) {
	attachments, err := emailutil.NormalizeAttachments(s.cfg, msg.Attachments)
	if err != nil {
		return 0, fmt.Errorf("validate attachments: %w", err)
	}
	if attachments, err = emailutil.StoreAttachmentBlobs(ctx, s.blobs, attachments); err != nil {
		return 0, err
	}
	msg.Attachments, msg.Cc, msg.Bcc = attachments, nil, nil
	for i, person := range people {
		copyOf := msg
		copyOf.To = []model.Address{person}
		if err := s.email.Queue(ctx, copyOf); err != nil {
			return i, fmt.Errorf("queue email %d of %d: %w", i+1, len(people), err)
		}
	}
	return len(people), nil
}

// SetAttachmentStore lets QueueToEach check attachments against the email
// limits and store each file once.
func (s *Service) SetAttachmentStore(cfg *config.Config, blobs emailutil.AttachmentBlobs) {
	s.cfg, s.blobs = cfg, blobs
}

// uniqueAddresses joins address lists, keeping the first of each address
// (compared without case).
func uniqueAddresses(lists ...[]model.Address) []model.Address {
	seen := map[string]bool{}
	var out []model.Address
	for _, list := range lists {
		for _, address := range list {
			key := strings.ToLower(strings.TrimSpace(address.Email))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, address)
		}
	}
	return out
}

func (s *Service) ResolveHealthContextEmailRecipients(
	ctx context.Context,
	actorID string,
	rawContextIDs []string,
	includeDescendants bool,
) ([]model.Address, error) {
	if len(rawContextIDs) == 0 {
		return nil, nil
	}
	if s == nil || s.healthContexts == nil || s.userRepo == nil {
		return nil, errors.New("health context recipient resolution is unavailable")
	}
	contextIDs := make([]uuid.UUID, 0, len(rawContextIDs))
	for _, rawID := range rawContextIDs {
		contextID, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil || contextID == uuid.Nil {
			return nil, fmt.Errorf("invalid health context id %q", rawID)
		}
		contextIDs = append(contextIDs, contextID)
	}
	userIDs, err := s.healthContexts.ResolveAudienceUserIDs(
		ctx,
		actorID,
		contextIDs,
		includeDescendants,
	)
	if err != nil {
		return nil, err
	}
	wanted := make(map[string]struct{}, len(userIDs))
	for _, userID := range userIDs {
		wanted[strings.TrimSpace(userID)] = struct{}{}
	}
	users, err := s.listUsers(ctx)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]model.Address)
	for _, user := range users {
		if !user.Enabled {
			continue
		}
		if _, ok := wanted[strings.TrimSpace(user.ID)]; !ok {
			continue
		}
		email := strings.ToLower(strings.TrimSpace(user.Email))
		if email == "" {
			continue
		}
		name := strings.TrimSpace(user.FullName)
		if name == "" {
			name = strings.TrimSpace(user.Username)
		}
		seen[email] = model.Address{Name: name, Email: email}
	}
	result := make([]model.Address, 0, len(seen))
	for _, address := range seen {
		result = append(result, address)
	}
	return result, nil
}

// ResolveGroupEmailRecipients returns the people in the given groups, by the
// email address stored with each group member. When a user directory is
// configured, it is listed once and disabled users are left out.
func (s *Service) ResolveGroupEmailRecipients(
	ctx context.Context,
	groupIDs []string,
	groupPaths []string,
) ([]model.Address, error) {
	if len(groupIDs) == 0 && len(groupPaths) == 0 {
		return nil, nil
	}

	if s == nil {
		return nil, errors.New("email service is nil")
	}

	if s.rbacRepo == nil {
		return nil, errors.New("rbac repository is required for group recipient resolution")
	}

	resolvedGroupIDs, err := s.resolveGroupIDs(ctx, groupIDs, groupPaths)
	if err != nil {
		return nil, fmt.Errorf("resolve recipient group IDs: %w", err)
	}

	var members []rbacfeature.GroupMember
	for _, groupID := range resolvedGroupIDs {
		groupID = strings.TrimSpace(groupID)
		if groupID == "" {
			continue
		}
		groupMembers, err := s.rbacRepo.ListGroupMembers(ctx, groupID)
		if err != nil {
			return nil, fmt.Errorf("list group members for %s: %w", groupID, err)
		}
		members = append(members, groupMembers...)
	}
	if len(members) == 0 {
		return nil, nil
	}

	directory, err := s.userDirectory(ctx)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}

	seen := make(map[string]model.Address)
	for _, member := range members {
		address, ok := groupMemberAddress(member, directory)
		if !ok {
			continue
		}
		email := strings.ToLower(strings.TrimSpace(address.Email))
		if email == "" {
			continue
		}
		address.Email = email
		if _, exists := seen[email]; !exists {
			seen[email] = address
		}
	}

	out := make([]model.Address, 0, len(seen))
	for _, address := range seen {
		out = append(out, address)
	}

	return out, nil
}

// userDirectory indexes every user by ID and by username (both lowercase). It
// is nil when no user repository is configured.
type userDirectory map[string]model.User

func (s *Service) userDirectory(ctx context.Context) (userDirectory, error) {
	if s.userRepo == nil {
		return nil, nil
	}
	users, err := s.listUsers(ctx)
	if err != nil {
		return nil, err
	}
	directory := make(userDirectory, 2*len(users))
	for _, user := range users {
		if id := strings.ToLower(strings.TrimSpace(user.ID)); id != "" {
			directory[id] = user
		}
		if username := strings.ToLower(strings.TrimSpace(user.Username)); username != "" {
			directory["username:"+username] = user
		}
	}
	return directory, nil
}

// listUsers lists every user once, with the request's context when the
// repository accepts one.
func (s *Service) listUsers(ctx context.Context) ([]model.User, error) {
	if withContext, ok := s.userRepo.(interface {
		ListUsersWithContext(context.Context) ([]model.User, error)
	}); ok {
		return withContext.ListUsersWithContext(ctx)
	}
	return s.userRepo.ListUsers()
}

// groupMemberAddress gives the address to email a group member at: the email
// stored with the membership, or the user's own when none was stored. A
// disabled user gets nothing.
func groupMemberAddress(member rbacfeature.GroupMember, directory userDirectory) (model.Address, bool) {
	username := strings.TrimSpace(member.Username)
	email := strings.TrimSpace(member.Email)

	name := username
	if directory != nil {
		user, found := directory[strings.ToLower(strings.TrimSpace(member.UserID))]
		if !found && username != "" {
			user, found = directory["username:"+strings.ToLower(username)]
		}
		if found {
			if !user.Enabled {
				return model.Address{}, false
			}
			if email == "" {
				email = strings.TrimSpace(user.Email)
			}
			if fullName := userDisplayName(user); fullName != "" {
				name = fullName
			}
		}
	}

	if email == "" {
		return model.Address{}, false
	}
	if name == "" {
		name = email
	}
	return model.Address{Name: name, Email: email}, true
}

func userDisplayName(user model.User) string {
	if name := strings.TrimSpace(user.FullName); name != "" {
		return name
	}
	if name := strings.TrimSpace(strings.TrimSpace(user.FirstName) + " " + strings.TrimSpace(user.LastName)); name != "" {
		return name
	}
	return strings.TrimSpace(user.Username)
}

func (s *Service) resolveGroupIDs(
	ctx context.Context,
	groupIDs []string,
	groupPaths []string,
) ([]string, error) {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(groupIDs)+len(groupPaths))

	for _, groupID := range groupIDs {
		groupID = strings.TrimSpace(groupID)
		if groupID == "" {
			continue
		}
		if _, err := uuid.Parse(groupID); err != nil {
			return nil, fmt.Errorf("invalid group id %q: %w", groupID, err)
		}
		if _, exists := seen[groupID]; exists {
			continue
		}
		seen[groupID] = struct{}{}
		out = append(out, groupID)
	}

	if len(groupPaths) == 0 {
		return out, nil
	}

	groups, err := s.rbacRepo.ListGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}

	byPath := make(map[string]string, len(groups))
	for _, group := range groups {
		byPath[normalizeGroupPath(group.Path)] = strings.TrimSpace(group.ID)
	}

	for _, groupPath := range groupPaths {
		groupPath = normalizeGroupPath(groupPath)
		if groupPath == "" {
			continue
		}

		groupID, ok := byPath[groupPath]
		if !ok || groupID == "" {
			return nil, fmt.Errorf("group path %q was not found", groupPath)
		}

		if _, exists := seen[groupID]; exists {
			continue
		}
		seen[groupID] = struct{}{}
		out = append(out, groupID)
	}

	return out, nil
}

func normalizeGroupPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}

func (s *Service) List(ctx context.Context, limit, offset int32) ([]repository.OutboxMessage, error) {
	return s.repo.List(ctx, limit, offset)
}

func (s *Service) GetByID(ctx context.Context, id string) (*repository.OutboxMessage, error) {
	return s.repo.GetByID(ctx, strings.TrimSpace(id))
}

// Retry puts a FAILED email back in the queue in place. It returns
// ErrEmailNotRetryable for an email that is queued, sending or already sent,
// and ErrEmailNotFound when there is no such email.
func (s *Service) Retry(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	requeued, err := s.repo.RequeueFailed(ctx, id)
	if err != nil {
		return err
	}
	if requeued {
		return nil
	}
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		return ErrEmailNotFound
	}
	return ErrEmailNotRetryable
}

var (
	// ErrEmailNotFound is returned when no outbox email has the given ID.
	ErrEmailNotFound = errors.New("email not found")
	// ErrEmailNotRetryable is returned when retrying an email that is not FAILED.
	ErrEmailNotRetryable = errors.New("only failed emails can be retried")
)

func (s *Service) ListByStatus(ctx context.Context, status string, limit, offset int32) ([]repository.OutboxMessage, error) {
	return s.repo.ListByStatus(ctx, strings.TrimSpace(strings.ToUpper(status)), limit, offset)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	return s.repo.DeleteByID(ctx, strings.TrimSpace(id))
}
