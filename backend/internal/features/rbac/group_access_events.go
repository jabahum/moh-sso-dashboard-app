package rbac

import (
	"context"
	"slices"
	"strings"
	"time"
)

// GroupAccessChange says which people gained or lost roles in one system
// through a portal group.
type GroupAccessChange struct {
	GroupID  string
	ClientID string
	UserIDs  []string
	Added    []string
	Removed  []string
}

// GroupAccessHook is told, after the fact, about access given or taken
// through group membership or a group's system roles.
type GroupAccessHook interface {
	GroupAccessChanged(ctx context.Context, change GroupAccessChange)
}

// SetGroupAccessHook enables portal events on group changes; nil disables
// them.
func (s *Service) SetGroupAccessHook(hook GroupAccessHook) {
	s.groupAccess = hook
}

// groupAccessTimeout bounds the extra work an admin action waits for.
const groupAccessTimeout = 5 * time.Second

func (s *Service) groupAccessChanged(ctx context.Context, change GroupAccessChange) {
	if s == nil || s.groupAccess == nil || len(change.UserIDs) == 0 || (len(change.Added) == 0 && len(change.Removed) == 0) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), groupAccessTimeout)
	defer cancel()
	s.groupAccess.GroupAccessChanged(ctx, change)
}

// groupMembershipChanged reports one person joining (joined) or leaving a
// group, once per system the group gives roles in.
func (s *Service) groupMembershipChanged(ctx context.Context, group Group, userID string, joined bool) {
	if !group.Enabled {
		return
	}
	for _, clientID := range groupClientIDs(group.SystemRoles) {
		roles := groupRolesFor(group.SystemRoles, clientID)
		change := GroupAccessChange{GroupID: group.ID, ClientID: clientID, UserIDs: []string{userID}}
		if joined {
			change.Added = roles
		} else {
			change.Removed = roles
		}
		s.groupAccessChanged(ctx, change)
	}
}

// groupRoleChanged reports a group's system role being given or taken, to
// every current member of an enabled group.
func (s *Service) groupRoleChanged(ctx context.Context, group Group, groupID, clientID, roleName string, assigned bool) {
	if s == nil || s.groupAccess == nil || !group.Enabled {
		return
	}
	members, err := s.repository.ListGroupMembers(ctx, groupID)
	if err != nil || len(members) == 0 {
		return
	}
	userIDs := make([]string, 0, len(members))
	for _, member := range members {
		if id := strings.TrimSpace(member.UserID); id != "" {
			userIDs = append(userIDs, id)
		}
	}
	change := GroupAccessChange{GroupID: groupID, ClientID: clientID, UserIDs: userIDs}
	if assigned {
		change.Added = []string{roleName}
	} else {
		change.Removed = []string{roleName}
	}
	s.groupAccessChanged(ctx, change)
}

func groupClientIDs(roles []GroupSystemRole) []string {
	var out []string
	for _, role := range roles {
		if id := strings.TrimSpace(role.ClientID); id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func groupRolesFor(roles []GroupSystemRole, clientID string) []string {
	var out []string
	for _, role := range roles {
		if strings.TrimSpace(role.ClientID) == clientID && !slices.Contains(out, role.RoleName) {
			out = append(out, role.RoleName)
		}
	}
	slices.Sort(out)
	return out
}
