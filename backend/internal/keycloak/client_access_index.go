package keycloak

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
)

// ClientAccess names a client a user holds at least one direct role in.
type ClientAccess struct {
	ID       string // the client's UUID
	ClientID string
}

// clientAccessWorkers is how many Keycloak calls UsersWithClientAccess makes
// at once.
const clientAccessWorkers = 8

// UsersWithClientAccess maps each user ID to the clients they hold a direct
// role in, the same answer as asking every user for their client roles. It
// asks per role instead of per user, so it costs one call per client plus
// one per role (more for roles with over 500 holders), made several at a
// time, however many users the realm has.
func (c *KeyAdminClient) UsersWithClientAccess(ctx context.Context) (map[string][]ClientAccess, error) {
	clients, err := c.ListClients()
	if err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}

	type roleOfClient struct {
		client ClientAccess
		role   string
	}
	var (
		mu       sync.Mutex
		firstErr error
		roles    []roleOfClient
		access   = map[string][]ClientAccess{}
	)
	fail := func(err error) {
		mu.Lock()
		defer mu.Unlock()
		if firstErr == nil {
			firstErr = err
		}
	}

	run := func(n int, work func(i int)) {
		jobs := make(chan int)
		var wg sync.WaitGroup
		for range min(clientAccessWorkers, n) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					work(i)
				}
			}()
		}
		for i := range n {
			if ctx.Err() != nil {
				break
			}
			jobs <- i
		}
		close(jobs)
		wg.Wait()
	}

	// Every client's roles.
	run(len(clients), func(i int) {
		client := clients[i]
		if strings.TrimSpace(client.ID) == "" || strings.TrimSpace(client.ClientID) == "" {
			return
		}
		names, err := c.clientRoleNames(ctx, client.ID)
		if err != nil {
			fail(err)
			return
		}
		mu.Lock()
		for _, name := range names {
			roles = append(roles, roleOfClient{client: ClientAccess{ID: client.ID, ClientID: client.ClientID}, role: name})
		}
		mu.Unlock()
	})
	if firstErr != nil {
		return nil, firstErr
	}

	// Every role's holders.
	run(len(roles), func(i int) {
		r := roles[i]
		holders, err := c.clientRoleHolderIDs(ctx, r.client.ID, r.role)
		if err != nil {
			fail(err)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		for _, userID := range holders {
			held := access[userID]
			if !slices.ContainsFunc(held, func(a ClientAccess) bool { return a.ID == r.client.ID }) {
				access[userID] = append(held, r.client)
			}
		}
	})
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return access, nil
}

func (c *KeyAdminClient) clientRoleNames(ctx context.Context, clientUUID string) ([]string, error) {
	res, err := c.GetWithContext(ctx, "clients/"+url.PathEscape(clientUUID)+"/roles?briefRepresentation=true")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		return nil, fmt.Errorf("list roles of client %s: status=%d body=%s", clientUUID, res.StatusCode, string(body))
	}
	var roles []struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(res.Body).Decode(&roles); err != nil {
		return nil, fmt.Errorf("decode roles of client %s: %w", clientUUID, err)
	}
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		if role.Name != "" {
			names = append(names, role.Name)
		}
	}
	return names, nil
}

// clientRoleHolderIDs lists the users who hold a client role directly, a page
// at a time. A missing role is ErrRoleNotFound.
func (c *KeyAdminClient) clientRoleHolderIDs(ctx context.Context, clientUUID, roleName string) ([]string, error) {
	return c.pagedIDs(ctx,
		fmt.Sprintf("clients/%s/roles/%s/users", url.PathEscape(clientUUID), url.PathEscape(roleName)),
		fmt.Sprintf("users of role %s on %s", roleName, clientUUID),
		fmt.Errorf("%w: %s on %s", ErrRoleNotFound, roleName, clientUUID))
}

// pagedIDs walks a Keycloak list endpoint a page at a time and returns the
// IDs it lists. A 404 returns notFound.
func (c *KeyAdminClient) pagedIDs(ctx context.Context, path, what string, notFound error) ([]string, error) {
	const pageSize = 500
	ids := make([]string, 0)
	seen := make(map[string]struct{})
	for first := 0; ; first += pageSize {
		res, err := c.GetWithContext(ctx, fmt.Sprintf("%s?first=%d&max=%d&briefRepresentation=true", path, first, pageSize))
		if err != nil {
			return nil, err
		}
		if res.StatusCode == http.StatusNotFound {
			res.Body.Close()
			return nil, notFound
		}
		if res.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()
			return nil, fmt.Errorf("list %s: status=%d body=%s", what, res.StatusCode, string(body))
		}
		var page []struct {
			ID string `json:"id"`
		}
		err = json.NewDecoder(res.Body).Decode(&page)
		res.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("decode %s: %w", what, err)
		}
		// A page with nothing new ends the walk, so a server that ignores
		// first cannot loop forever.
		added := 0
		for _, item := range page {
			if _, dup := seen[item.ID]; dup || item.ID == "" {
				continue
			}
			seen[item.ID] = struct{}{}
			ids = append(ids, item.ID)
			added++
		}
		if len(page) < pageSize || added == 0 {
			return ids, nil
		}
	}
}
