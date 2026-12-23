package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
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

	const pageSize = 500
	ids := make([]string, 0)
	seen := make(map[string]struct{})
	for first := 0; ; first += pageSize {
		path := fmt.Sprintf(
			"clients/%s/roles/%s/users?first=%d&max=%d&briefRepresentation=true",
			url.PathEscape(clientUUID), url.PathEscape(roleName), first, pageSize,
		)
		res, err := c.GetWithContext(ctx, path)
		if err != nil {
			return nil, err
		}
		if res.StatusCode == http.StatusNotFound {
			res.Body.Close()
			return nil, fmt.Errorf("%w: %s on %s", ErrRoleNotFound, roleName, clientID)
		}
		if res.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()
			return nil, fmt.Errorf("list users of role %s on %s: status=%d body=%s", roleName, clientID, res.StatusCode, string(body))
		}
		var page []struct {
			ID string `json:"id"`
		}
		err = json.NewDecoder(res.Body).Decode(&page)
		res.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("decode users of role %s on %s: %w", roleName, clientID, err)
		}
		added := 0
		for _, user := range page {
			if _, dup := seen[user.ID]; dup || user.ID == "" {
				continue
			}
			seen[user.ID] = struct{}{}
			ids = append(ids, user.ID)
			added++
		}
		if len(page) < pageSize || added == 0 {
			return ids, nil
		}
	}
}
