package rbac

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/moh-sso-dashboard/internal/authz"
)

// ErrProtectedApplication: the portal signs people in, administers Keycloak
// or calls other systems with this client, or Keycloak itself owns it.
// Retiring, suspending, switching off or deleting it would lock everyone out
// or switch off the portal's own roles, so the registry refuses.
var ErrProtectedApplication = errors.New("application is used by the portal itself or by Keycloak")

// ErrApprovalRequired: changing where a live application opens reaches every
// user at once, so it needs the same review permission as making it live.
var ErrApprovalRequired = errors.New("changing where a live application opens requires rbac:roles:write")

// ErrKeycloakClientForbidden: deleting the Keycloak client with the system
// needs the permission the Clients page asks for.
var ErrKeycloakClientForbidden = errors.New("deleting the Keycloak client requires clients:write")

// SetProtectedClients names the client IDs the registry must never retire,
// switch off or delete (config.IsProtectedClient).
func (s *Service) SetProtectedClients(isProtected func(clientID string) bool) {
	s.protectedClient = isProtected
}

func (s *Service) isProtectedApplication(clientID string) bool {
	return s.protectedClient != nil && s.protectedClient(strings.TrimSpace(clientID))
}

// UpdateSystemAs registers or updates a system for an administrator. Beyond
// UpsertSystem's checks: a new client ID must be one the API can address, a
// protected application cannot be switched off or change type, and changing
// where a live application opens needs rbac:roles:write.
func (s *Service) UpdateSystemAs(ctx context.Context, input UpsertSystemInput, actor authz.Context) (System, error) {
	input.ClientID = strings.TrimSpace(input.ClientID)
	current, err := s.repository.GetSystem(ctx, input.ClientID)
	if input.RegisterOnly || errors.Is(err, sql.ErrNoRows) {
		// A new entry. (Registering an existing one fails as APPLICATION_EXISTS.)
		if !duplicateClientID.MatchString(input.ClientID) {
			return System{}, fmt.Errorf("%w: client ID must be 1–100 letters, digits, '_', '.', ':' or '-', starting with a letter or digit", ErrInvalidInput)
		}
		if err != nil && s.isProtectedApplication(input.ClientID) {
			return System{}, ErrProtectedApplication
		}
		return s.UpsertSystem(ctx, input)
	}
	if err != nil {
		return System{}, err
	}
	if s.isProtectedApplication(input.ClientID) {
		if input.Enabled != nil && !*input.Enabled {
			return System{}, ErrProtectedApplication
		}
		if t := strings.TrimSpace(input.SystemType); t != "" && t != current.SystemType {
			return System{}, ErrProtectedApplication
		}
	}
	if isLive(current.System) && changesLaunch(current.System, input) && !actor.HasPermission(authz.PermissionRBACRolesWrite) {
		return System{}, ErrApprovalRequired
	}
	return s.UpsertSystem(ctx, input)
}

func isLive(system System) bool {
	return system.Enabled && system.LifecycleStatus == "active"
}

// changesLaunch reports whether the update changes where or how the
// application opens. An empty authenticated launch URL keeps the stored one.
func changesLaunch(current System, input UpsertSystemInput) bool {
	differs := func(next, stored string) bool {
		next = strings.TrimSpace(next)
		return next != "" && next != stored
	}
	return differs(input.LaunchURL, current.LaunchURL) ||
		differs(input.AuthenticatedLaunchURL, current.AuthenticatedLaunchURL) ||
		differs(input.SystemType, current.SystemType) ||
		differs(input.LaunchMode, current.LaunchMode)
}
