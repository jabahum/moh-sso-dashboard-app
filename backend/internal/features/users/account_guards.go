package users

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/authz"
)

// Changes only a full administrator (the realm admin role or the portal's
// admin client role) may make. Narrower roles can hold users:write or
// users:roles:write through RBAC, so the permission alone is not enough.
var (
	// ErrAdministratorAccount: the target is a full administrator.
	ErrAdministratorAccount = errors.New("only a full administrator can change an administrator's account")
	// ErrPortalClientRoles: roles of the portal's own clients and of Keycloak's
	// built-in clients carry portal or realm administration.
	ErrPortalClientRoles = errors.New("only a full administrator can change roles of this client")
	// ErrOwnRoles: changing your own roles.
	ErrOwnRoles = errors.New("only a full administrator can change their own roles")
)

// CheckAccountChange returns an error when the actor may not change the target
// account. clientID names the client for a role change and is empty for any
// other change. Full administrators may make every change.
func (s *Service) CheckAccountChange(ctx context.Context, actorID uuid.UUID, actorIsFullAdmin bool, targetID uuid.UUID, clientID string) error {
	if actorIsFullAdmin {
		return nil
	}
	if clientID = strings.TrimSpace(clientID); clientID != "" {
		if s.cfg.PortalOwnClientSet()[clientID] || clientID == authz.SystemDashboardWeb {
			return fmt.Errorf("%w: %s", ErrPortalClientRoles, clientID)
		}
		if targetID == actorID {
			return ErrOwnRoles
		}
	}
	admin, err := s.repo.IsPortalAdmin(ctx, targetID)
	if err != nil {
		return fmt.Errorf("check whether the account is an administrator's: %w", err)
	}
	if admin {
		return ErrAdministratorAccount
	}
	return nil
}
