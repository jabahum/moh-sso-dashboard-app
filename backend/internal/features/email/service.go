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
	users, err := s.userRepo.ListUsers()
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

	seen := make(map[string]model.Address)
	for _, groupID := range resolvedGroupIDs {
		groupID = strings.TrimSpace(groupID)
		if groupID == "" {
			continue
		}

		members, err := s.rbacRepo.ListGroupMembers(ctx, groupID)
		if err != nil {
			return nil, fmt.Errorf("list group members for %s: %w", groupID, err)
		}

		for _, member := range members {
			address, ok := s.groupMemberEmailAddress(ctx, member)
			if !ok {
				continue
			}

			email := strings.ToLower(strings.TrimSpace(address.Email))
			if email == "" {
				continue
			}

			address.Email = email
			if _, exists := seen[email]; exists {
				continue
			}
			seen[email] = address
		}
	}

	out := make([]model.Address, 0, len(seen))
	for _, address := range seen {
		out = append(out, address)
	}

	return out, nil
}

func (s *Service) groupMemberEmailAddress(
	ctx context.Context,
	member rbacfeature.GroupMember,
) (model.Address, bool) {
	rawUserID := strings.TrimSpace(member.UserID)
	username := strings.TrimSpace(member.Username)
	memberEmail := strings.TrimSpace(member.Email)

	if s.userRepo != nil {
		var user *model.User

		if userID, err := uuid.Parse(rawUserID); err == nil && userID != uuid.Nil {
			user, _ = s.userRepo.GetUserByID(userID)
		} else {
			lookupUsername := username
			if lookupUsername == "" {
				lookupUsername = rawUserID
			}
			if lookupUsername != "" {
				user, _ = s.userRepo.GetUserByUsername(ctx, lookupUsername)
			}
		}

		if user != nil {
			if !user.Enabled {
				return model.Address{}, false
			}

			if email := strings.TrimSpace(user.Email); email != "" {
				name := strings.TrimSpace(user.FullName)
				if name == "" {
					name = strings.TrimSpace(strings.Join([]string{
						strings.TrimSpace(user.FirstName),
						strings.TrimSpace(user.LastName),
					}, " "))
				}
				if name == "" {
					name = strings.TrimSpace(user.Username)
				}
				return model.Address{Name: name, Email: email}, true
			}
		}
	}

	if memberEmail == "" {
		return model.Address{}, false
	}

	name := username
	if name == "" {
		name = memberEmail
	}

	return model.Address{Name: name, Email: memberEmail}, true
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
