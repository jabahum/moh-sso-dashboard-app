package bootstrap

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/authz"
	healthcontextfeature "github.com/moh-sso-dashboard/internal/features/health_context"
	rbacfeature "github.com/moh-sso-dashboard/internal/features/rbac"
	userfeature "github.com/moh-sso-dashboard/internal/features/users"
)

// accountApplications offers a new account the applications people open from
// the launcher, leaving out those every account already gets.
type accountApplications struct{ rbac *rbacfeature.Service }

func (a accountApplications) AccountApplications(ctx context.Context) ([]userfeature.AccountApplication, error) {
	assignable, err := a.rbac.ListAssignableUserAccess(ctx)
	if err != nil {
		return nil, err
	}
	baseline := authz.DefaultUserClientRoles()
	apps := []userfeature.AccountApplication{}
	for _, system := range assignable.Systems {
		if !system.DisplayInLauncher || len(system.AccessRoles) == 0 {
			continue
		}
		if !slices.ContainsFunc(system.AccessRoles, func(role string) bool {
			return !slices.Contains(baseline[system.ClientID], role)
		}) {
			continue // Every account already opens it.
		}
		app := userfeature.AccountApplication{
			ClientID:    system.ClientID,
			DisplayName: system.DisplayName,
			AccessRoles: system.AccessRoles,
		}
		for _, role := range system.Roles {
			if role.Enabled {
				app.Roles = append(app.Roles, userfeature.AccountApplicationRole{Name: role.Name, DisplayName: role.DisplayName})
			}
		}
		apps = append(apps, app)
	}
	slices.SortFunc(apps, func(a, b userfeature.AccountApplication) int {
		return strings.Compare(strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName))
	})
	return apps, nil
}

// accountWorkAreas matches a request's district to the health-context
// hierarchy and assigns the approved account to it.
type accountWorkAreas struct{ contexts *healthcontextfeature.Service }

func (a accountWorkAreas) Districts(ctx context.Context) ([]userfeature.WorkAreaNode, error) {
	var nodes []userfeature.WorkAreaNode
	for _, kind := range []healthcontextfeature.ContextType{healthcontextfeature.ContextDistrict, healthcontextfeature.ContextCity} {
		found, err := a.contexts.ListNodes(ctx, nil, kind, false)
		if err != nil {
			return nil, err
		}
		for _, node := range found {
			nodes = append(nodes, userfeature.WorkAreaNode{ID: node.ID.String(), Name: node.Name})
		}
	}
	return nodes, nil
}

func (a accountWorkAreas) Assign(ctx context.Context, userID, actorID, contextID string, includeBelow bool) error {
	nodeID, err := uuid.Parse(contextID)
	if err != nil {
		return healthcontextfeature.ErrInvalidAssignment
	}
	scope := healthcontextfeature.ScopeNodeOnly
	if includeBelow {
		scope = healthcontextfeature.ScopeNodeAndDescendants
	}
	return a.contexts.ReplaceUserAssignments(ctx, userID, actorID, []healthcontextfeature.AssignmentInput{{
		ContextNodeID: nodeID,
		ScopeMode:     scope,
		IsDefault:     true,
		Source:        "PORTAL",
	}})
}
