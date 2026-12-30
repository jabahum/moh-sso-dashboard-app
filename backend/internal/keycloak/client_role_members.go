package keycloak

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrRoleNotFound is returned when a client exists but has no role of that name.
var ErrRoleNotFound = errors.New("keycloak client role not found")

// ClientRoleUserIDs returns the IDs of the users who hold a client role
// directly (not through a group or a composite role). clientID is the
// client's clientId; ErrClientNotFound and ErrRoleNotFound tell a missing
// client or role apart.
func (c *KeyAdminClient) ClientRoleUserIDs(ctx context.Context, clientID, roleName string) ([]string, error) {
	roleName = strings.TrimSpace(roleName)
	if roleName == "" {
		return nil, fmt.Errorf("role name is required")
	}
	clientUUID, err := c.exactClientUUID(ctx, clientID)
	if err != nil {
		return nil, err
	}
	return c.clientRoleHolderIDs(ctx, clientUUID, roleName)
}
