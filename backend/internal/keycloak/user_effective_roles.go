package keycloak

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// EffectiveRoleNames returns the roles a user holds directly, through a group
// or through a composite role: realm roles when clientID is empty, otherwise
// the roles of that client (clientId). A missing client is ErrClientNotFound.
func (c *KeyAdminClient) EffectiveRoleNames(ctx context.Context, userID, clientID string) ([]string, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, fmt.Errorf("userID is required")
	}
	names := []string{}
	if strings.TrimSpace(clientID) != "" {
		clientUUID, err := c.exactClientUUID(ctx, clientID)
		if err != nil {
			return nil, err
		}
		roles, err := c.userClientRoleMappings(ctx, userID, clientUUID, true)
		if err != nil {
			return nil, err
		}
		for _, role := range roles {
			names = append(names, role.Name)
		}
		return names, nil
	}
	res, err := c.GetWithContext(ctx, "users/"+url.PathEscape(userID)+"/role-mappings/realm/composite?briefRepresentation=true")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, fmt.Errorf("get effective realm roles failed [%d]: %s", res.StatusCode, string(body))
	}
	var roles []RoleRep
	if err := json.NewDecoder(res.Body).Decode(&roles); err != nil {
		return nil, fmt.Errorf("decode effective realm roles: %w", err)
	}
	for _, role := range roles {
		names = append(names, role.Name)
	}
	return names, nil
}
