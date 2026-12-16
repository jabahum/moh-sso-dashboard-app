package keycloak

import (
	"context"
	"strings"
)

// ClientRoleNames returns the role names of the client whose clientId is
// exactly clientID. It returns ErrClientNotFound when the realm has no such
// client, so callers can tell a missing client from missing roles.
func (c *KeyAdminClient) ClientRoleNames(ctx context.Context, clientID string) ([]string, error) {
	clientUUID, err := c.exactClientUUID(ctx, clientID)
	if err != nil {
		return nil, err
	}
	roles, err := c.ListClientRoles(ctx, clientUUID)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		if name := strings.TrimSpace(role.Name); name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}
