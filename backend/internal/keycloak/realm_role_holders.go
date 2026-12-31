package keycloak

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

type realmRoleSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Composite bool   `json:"composite"`
}

// RealmRoleHolderIDs lists the users who effectively hold a realm role, as it
// appears in their tokens: directly, as members of a group or of any subgroup
// of a group that holds it, or through a composite realm role that includes
// it. The role name matches case-insensitively. A missing role is
// ErrRoleNotFound.
func (c *KeyAdminClient) RealmRoleHolderIDs(ctx context.Context, roleName string) ([]string, error) {
	roleName = strings.TrimSpace(roleName)
	if roleName == "" {
		return nil, fmt.Errorf("role name is required")
	}
	notFound := fmt.Errorf("%w: realm role %s", ErrRoleNotFound, roleName)

	var roles []realmRoleSummary
	if err := c.getJSON(ctx, "roles?briefRepresentation=true&max=10000", &roles, "list realm roles"); err != nil {
		return nil, err
	}
	var target *realmRoleSummary
	for i := range roles {
		if strings.EqualFold(roles[i].Name, roleName) {
			target = &roles[i]
			if roles[i].Name == roleName {
				break
			}
		}
	}
	if target == nil {
		return nil, notFound
	}

	// Roles that include another role, directly: child name -> parent roles.
	parents := map[string][]realmRoleSummary{}
	for _, role := range roles {
		if !role.Composite {
			continue
		}
		var children []realmRoleSummary
		if err := c.getJSON(ctx, "roles-by-id/"+url.PathEscape(role.ID)+"/composites/realm", &children, "composites of realm role "+role.Name); err != nil {
			return nil, err
		}
		for _, child := range children {
			parents[child.Name] = append(parents[child.Name], role)
		}
	}
	holding := []string{target.Name}
	seenRoles := map[string]bool{target.Name: true}
	for i := 0; i < len(holding); i++ {
		for _, parent := range parents[holding[i]] {
			if !seenRoles[parent.Name] {
				seenRoles[parent.Name] = true
				holding = append(holding, parent.Name)
			}
		}
	}

	seen := map[string]struct{}{}
	var ids []string
	add := func(id string) {
		if _, dup := seen[id]; !dup && id != "" {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	visitedGroups := map[string]bool{}
	var addGroup func(groupID string) error
	addGroup = func(groupID string) error {
		if visitedGroups[groupID] {
			return nil
		}
		visitedGroups[groupID] = true
		members, err := c.ListGroupMembers(ctx, groupID)
		if err != nil {
			return fmt.Errorf("members of group %s: %w", groupID, err)
		}
		for _, member := range members {
			add(member.ID)
		}
		// Subgroups inherit their parent's roles.
		children, err := c.listGroupChildren(ctx, groupID)
		if err != nil {
			return err
		}
		for _, child := range children {
			if err := addGroup(child.ID); err != nil {
				return err
			}
		}
		return nil
	}
	for _, name := range holding {
		role := url.PathEscape(name)
		users, err := c.pagedIDs(ctx, "roles/"+role+"/users", "users of realm role "+name, notFound)
		if err != nil {
			return nil, err
		}
		for _, id := range users {
			add(id)
		}
		groups, err := c.pagedIDs(ctx, "roles/"+role+"/groups", "groups of realm role "+name, notFound)
		if err != nil {
			return nil, err
		}
		for _, group := range groups {
			if err := addGroup(group); err != nil {
				return nil, fmt.Errorf("realm role %s: %w", name, err)
			}
		}
	}
	return ids, nil
}
