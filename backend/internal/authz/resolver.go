package authz

import (
	"context"
	"errors"
	"log/slog"

	"github.com/mohuganda/moh-sso-dashboard/backend/core"
)

type PermissionResolver interface {
	Resolve(ctx context.Context, realmRoles []string, clientRoles map[string][]string) (ResolvedAccess, error)
}

type ResolvedAccess struct {
	Permissions []Permission   `json:"permissions"`
	Systems     []SystemAccess `json:"systems"`
}

type SystemAccess struct {
	ClientID               string   `json:"clientId"`
	DisplayName            string   `json:"displayName"`
	LaunchURL              string   `json:"launchUrl,omitempty"`
	AuthenticatedLaunchURL string   `json:"authenticatedLaunchUrl,omitempty"`
	Icon                   string   `json:"icon,omitempty"`
	Category               string   `json:"category,omitempty"`
	Navigation             string   `json:"navigation,omitempty"`
	SystemType             string   `json:"systemType"`
	DisplayInLauncher      bool     `json:"displayInLauncher"`
	DisplayInSideNav       bool     `json:"displayInSideNav"`
	LaunchMode             string   `json:"launchMode"`
	RailPlacement          string   `json:"railPlacement,omitempty"`
	Roles                  []string `json:"roles"`
}

type StaticResolver struct{}

func NewStaticResolver() StaticResolver {
	return StaticResolver{}
}

func (StaticResolver) Resolve(
	_ context.Context,
	realmRoles []string,
	clientRoles map[string][]string,
) (ResolvedAccess, error) {
	effectiveClientRoles := clientRolesWithRealmDefaults(realmRoles, clientRoles)
	return ResolvedAccess{
		Permissions: PermissionsForContext(realmRoles, effectiveClientRoles),
		Systems:     AccessibleSystemDetailsForContext(effectiveClientRoles),
	}, nil
}

type CompositeResolver struct {
	Primary  PermissionResolver
	Fallback PermissionResolver
}

func NewCompositeResolver(primary PermissionResolver, fallback PermissionResolver) CompositeResolver {
	if fallback == nil {
		fallback = NewStaticResolver()
	}

	return CompositeResolver{
		Primary:  primary,
		Fallback: fallback,
	}
}

func (r CompositeResolver) Resolve(
	ctx context.Context,
	realmRoles []string,
	clientRoles map[string][]string,
) (ResolvedAccess, error) {
	if r.Primary != nil {
		access, err := r.Primary.Resolve(ctx, realmRoles, clientRoles)
		if err == nil {
			return access, nil
		}
		return ResolvedAccess{}, err
	}

	if r.Fallback == nil {
		return ResolvedAccess{}, errors.New("authz resolver is not configured")
	}

	return r.Fallback.Resolve(ctx, realmRoles, clientRoles)
}

func ResolveAccess(
	ctx context.Context,
	resolver PermissionResolver,
	realmRoles []string,
	clientRoles map[string][]string,
) ResolvedAccess {
	if resolver == nil {
		resolver = NewStaticResolver()
	}

	access, err := core.ResolveAuthorization(ctx, NewCoreAuthorizationResolver(resolver), core.Identity{RealmRoles: realmRoles, ClientRoles: clientRoles})
	if err != nil {
		// The request goes on with no permissions; say why, or it looks like a
		// user who was never granted anything.
		slog.WarnContext(ctx, "resolving permissions failed; continuing with none", "error", err)
		return ResolvedAccess{}
	}

	return fromCoreAccess(access)
}
