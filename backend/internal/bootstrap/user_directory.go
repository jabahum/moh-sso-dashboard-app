package bootstrap

import (
	"context"

	"github.com/google/uuid"
	healthcontextfeature "github.com/moh-sso-dashboard/internal/features/health_context"
	rbacfeature "github.com/moh-sso-dashboard/internal/features/rbac"
	userfeature "github.com/moh-sso-dashboard/internal/features/users"
)

// userDirectorySources lets the Users directory join each person's
// applications (RBAC) and work areas (health contexts) on the server.
func userDirectorySources(rbac *rbacfeature.Service, contexts *healthcontextfeature.Service) userfeature.DirectorySources {
	var sources userfeature.DirectorySources
	if rbac != nil {
		sources.Applications = func(ctx context.Context) ([]userfeature.DirectoryApplication, map[string][]string, error) {
			result, err := rbac.ListUserApplications(ctx)
			if err != nil {
				return nil, nil, err
			}
			apps := make([]userfeature.DirectoryApplication, 0, len(result.Applications))
			for _, app := range result.Applications {
				apps = append(apps, userfeature.DirectoryApplication{ClientID: app.ClientID, DisplayName: app.DisplayName})
			}
			return apps, result.Users, nil
		}
	}
	if contexts != nil {
		sources.WorkAreas = func(ctx context.Context) (map[string][]userfeature.DirectoryWorkArea, error) {
			areas, err := contexts.ListAllUserWorkAreas(ctx)
			if err != nil {
				return nil, err
			}
			byUser := make(map[string][]userfeature.DirectoryWorkArea)
			for _, area := range areas {
				byUser[area.UserID] = append(byUser[area.UserID], userfeature.DirectoryWorkArea{
					ContextID:   area.ContextID.String(),
					Name:        area.Name,
					ContextType: string(area.ContextType),
					ScopeMode:   string(area.ScopeMode),
					IsDefault:   area.IsDefault,
					ViaGroup:    area.ViaGroup,
				})
			}
			return byUser, nil
		}
		sources.UsersWithin = func(ctx context.Context, contextID string) ([]string, error) {
			id, err := uuid.Parse(contextID)
			if err != nil {
				return nil, err
			}
			return contexts.ListUsersAssignedWithin(ctx, id)
		}
	}
	return sources
}
