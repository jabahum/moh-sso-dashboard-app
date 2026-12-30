package keycloak

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// RealmRoleHolderIDs lists the users who hold a realm role directly or as
// members of a group that holds it. A missing role is ErrRoleNotFound.
func (c *KeyAdminClient) RealmRoleHolderIDs(ctx context.Context, roleName string) ([]string, error) {
	roleName = strings.TrimSpace(roleName)
	if roleName == "" {
		return nil, fmt.Errorf("role name is required")
	}
	role := url.PathEscape(roleName)
	notFound := fmt.Errorf("%w: realm role %s", ErrRoleNotFound, roleName)
	ids, err := c.pagedIDs(ctx, "roles/"+role+"/users", "users of realm role "+roleName, notFound)
	if err != nil {
		return nil, err
	}
	groups, err := c.pagedIDs(ctx, "roles/"+role+"/groups", "groups of realm role "+roleName, notFound)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		seen[id] = struct{}{}
	}
	for _, group := range groups {
		members, err := c.ListGroupMembers(ctx, group)
		if err != nil {
			return nil, fmt.Errorf("members of group %s with realm role %s: %w", group, roleName, err)
		}
		for _, member := range members {
			if _, dup := seen[member.ID]; !dup && member.ID != "" {
				seen[member.ID] = struct{}{}
				ids = append(ids, member.ID)
			}
		}
	}
	return ids, nil
}
