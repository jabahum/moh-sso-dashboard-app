package rbac

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/moh-sso-dashboard/internal/keycloak"
)

// ErrUnknownApplicationRole: a role asked for is not one of the application's
// enabled roles.
var ErrUnknownApplicationRole = errors.New("not one of the application's roles")

// ListApplicationUserIDs returns the people who can open an application: they
// hold one of its access roles, directly in Keycloak or through an enabled
// portal group. With roles, only the holders of those roles (which must be
// the application's enabled roles) are returned. Sorted, without duplicates.
func (s *Service) ListApplicationUserIDs(ctx context.Context, clientID string, roles []string) ([]string, error) {
	members, ok := s.keycloakRoles.(KeycloakRoleMembers)
	if !ok || members == nil {
		return nil, ErrApplicationsUnavailable
	}
	clientID = strings.TrimSpace(clientID)
	system, err := s.repository.GetSystem(ctx, clientID)
	if err != nil {
		return nil, err
	}
	// wanted maps the normalized role name (for comparisons) to the name as
	// Keycloak spells it (for lookups).
	wanted := map[string]string{}
	if len(roles) == 0 {
		for _, role := range system.AccessRoles {
			if role = strings.TrimSpace(role); role != "" {
				wanted[normalize(role)] = role
			}
		}
	} else {
		enabled := map[string]string{}
		for _, role := range system.Roles {
			if role.Enabled && !role.ServiceOnly {
				enabled[normalize(role.Name)] = strings.TrimSpace(role.Name)
			}
		}
		for _, role := range roles {
			name, ok := enabled[normalize(role)]
			if !ok {
				return nil, fmt.Errorf("%w: %s", ErrUnknownApplicationRole, strings.TrimSpace(role))
			}
			wanted[normalize(role)] = name
		}
	}

	users := map[string]bool{}
	for _, role := range wanted {
		ids, err := members.ClientRoleUserIDs(ctx, clientID, role)
		if errors.Is(err, keycloak.ErrClientNotFound) || errors.Is(err, keycloak.ErrRoleNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			users[id] = true
		}
	}
	groups, err := s.repository.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		if !group.Enabled || !groupGrantsAny(group.SystemRoles, clientID, wanted) {
			continue
		}
		groupMembers, err := s.repository.ListGroupMembers(ctx, group.ID)
		if err != nil {
			return nil, err
		}
		for _, member := range groupMembers {
			if member.UserID != "" {
				users[member.UserID] = true
			}
		}
	}
	out := make([]string, 0, len(users))
	for id := range users {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

// ApplicationsForUser lists the enabled applications a person can open through
// the given direct client roles or their enabled portal groups' roles. Used
// after an account changes, to tell only the applications concerned.
func (s *Service) ApplicationsForUser(ctx context.Context, userID string, directClientRoles map[string][]string) ([]string, error) {
	systems, err := s.repository.ListSystems(ctx)
	if err != nil {
		return nil, err
	}
	access := map[string][]string{}
	for _, system := range systems {
		if !system.Enabled {
			continue
		}
		detail, err := s.repository.GetSystem(ctx, system.ClientID)
		if err != nil {
			continue
		}
		for _, role := range detail.AccessRoles {
			access[system.ClientID] = append(access[system.ClientID], normalize(role))
		}
	}
	found := map[string]bool{}
	for clientID, roles := range directClientRoles {
		for _, role := range roles {
			if slices.Contains(access[clientID], normalize(role)) {
				found[clientID] = true
			}
		}
	}
	groups, err := s.repository.ListGroupsForUser(ctx, userID, "", "")
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		if !group.Enabled {
			continue
		}
		for _, role := range group.SystemRoles {
			if slices.Contains(access[role.ClientID], normalize(role.RoleName)) {
				found[role.ClientID] = true
			}
		}
	}
	out := make([]string, 0, len(found))
	for clientID := range found {
		out = append(out, clientID)
	}
	sort.Strings(out)
	return out, nil
}

func groupGrantsAny(roles []GroupSystemRole, clientID string, wanted map[string]string) bool {
	for _, role := range roles {
		if _, ok := wanted[normalize(role.RoleName)]; ok && strings.TrimSpace(role.ClientID) == clientID {
			return true
		}
	}
	return false
}
