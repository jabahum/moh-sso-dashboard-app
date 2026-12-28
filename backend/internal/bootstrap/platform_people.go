package bootstrap

import (
	"context"
	"errors"
	"sync"

	platformfeature "github.com/moh-sso-dashboard/internal/features/platform"
	rbacfeature "github.com/moh-sso-dashboard/internal/features/rbac"
	"github.com/moh-sso-dashboard/internal/keycloak"
)

// applicationUserLister lists who can open an application (rbac.Service).
type applicationUserLister interface {
	ListApplicationUserIDs(ctx context.Context, clientID string, roles []string) ([]string, error)
}

// peopleDirectory reads accounts (keycloak.KeyAdminClient).
type peopleDirectory interface {
	GetUser(userID string) (*keycloak.UserInfo, error)
	SearchUsersByText(ctx context.Context, text string, max int) ([]keycloak.KeycloakUser, error)
}

// platformPeople answers the platform API's people questions from the
// portal's access rules and Keycloak, without keeping copies.
type platformPeople struct {
	access    applicationUserLister
	directory peopleDirectory
}

func platformPeopleService(rbac *rbacfeature.Service, admin *keycloak.KeyAdminClient) platformfeature.ApplicationPeople {
	if rbac == nil || admin == nil {
		return nil
	}
	return platformPeople{access: rbac, directory: admin}
}

func (p platformPeople) UserIDs(ctx context.Context, applicationID string, roles []string) (map[string]bool, error) {
	ids, err := p.access.ListApplicationUserIDs(ctx, applicationID, roles)
	if errors.Is(err, rbacfeature.ErrUnknownApplicationRole) {
		return nil, platformfeature.ErrUnknownRole
	}
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

func (p platformPeople) Person(_ context.Context, userID string) (platformfeature.Person, error) {
	user, err := p.directory.GetUser(userID)
	if errors.Is(err, keycloak.ErrUserNotFound) {
		return platformfeature.Person{}, platformfeature.ErrRequestUserNotFound
	}
	if err != nil {
		return platformfeature.Person{}, platformfeature.ErrUnavailable
	}
	return personFrom(user.ID, user.Username, user.FirstName, user.LastName, user.Email, user.Enabled), nil
}

func (p platformPeople) Search(ctx context.Context, query string, max int) ([]platformfeature.Person, error) {
	users, err := p.directory.SearchUsersByText(ctx, query, max)
	if err != nil {
		return nil, err
	}
	out := make([]platformfeature.Person, 0, len(users))
	for _, user := range users {
		out = append(out, personFrom(user.ID, user.Username, user.FirstName, user.LastName, user.Email, user.Enabled))
	}
	return out, nil
}

// People reads the accounts a few at a time; accounts that no longer exist
// are left out.
func (p platformPeople) People(ctx context.Context, userIDs []string) (map[string]platformfeature.Person, error) {
	out := make(map[string]platformfeature.Person, len(userIDs))
	var mu sync.Mutex
	var firstErr error
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	for _, id := range userIDs {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		slots <- struct{}{}
		go func(id string) {
			defer wg.Done()
			defer func() { <-slots }()
			person, err := p.Person(ctx, id)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				out[id] = person
			case errors.Is(err, platformfeature.ErrRequestUserNotFound):
			case firstErr == nil:
				firstErr = err
			}
		}(id)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return out, ctx.Err()
}

func personFrom(id, username, first, last, email string, enabled bool) platformfeature.Person {
	return platformfeature.Person{
		ID: id, Username: username, FirstName: first, LastName: last, Email: email, Enabled: enabled,
		DisplayName: platformfeature.DisplayNameFor(first, last, username),
	}
}
