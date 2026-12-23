package rbac

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"

	"github.com/moh-sso-dashboard/internal/keycloak"
)

// KeycloakRoleMembers lists who holds a client role directly. The Keycloak
// admin client implements it; without it applications cannot be listed.
type KeycloakRoleMembers interface {
	ClientRoleUserIDs(ctx context.Context, clientID, roleName string) ([]string, error)
}

// UserApplication is an application that can be granted to people.
type UserApplication struct {
	ClientID    string `json:"clientId"`
	DisplayName string `json:"displayName"`
}

// UserApplicationsResponse says which applications each person can open:
// they hold one of its access roles, directly or through an enabled portal
// group. Applications every account gets through a realm role are not
// counted, so the list shows what was given to the person.
type UserApplicationsResponse struct {
	Applications []UserApplication   `json:"applications"`
	Users        map[string][]string `json:"users"`
}

var ErrApplicationsUnavailable = errors.New("application access cannot be listed without Keycloak administration")

const applicationLookups = 6

func (s *Service) ListUserApplications(ctx context.Context) (UserApplicationsResponse, error) {
	members, ok := s.keycloakRoles.(KeycloakRoleMembers)
	if !ok || members == nil {
		return UserApplicationsResponse{}, ErrApplicationsUnavailable
	}

	systems, err := s.repository.ListSystems(ctx)
	if err != nil {
		return UserApplicationsResponse{}, err
	}

	type grant struct{ clientID, role string }
	applications := make([]UserApplication, 0, len(systems))
	accessRoles := make(map[grant]bool)
	for _, system := range systems {
		clientID := strings.TrimSpace(system.ClientID)
		if !system.Enabled || clientID == "" {
			continue
		}
		detail, err := s.repository.GetSystem(ctx, clientID)
		if err != nil || len(detail.AccessRoles) == 0 {
			continue
		}
		applications = append(applications, UserApplication{
			ClientID:    clientID,
			DisplayName: firstNonEmpty(detail.DisplayName, system.DisplayName, clientID),
		})
		for _, role := range detail.AccessRoles {
			if role = normalize(role); role != "" {
				accessRoles[grant{clientID, role}] = true
			}
		}
	}

	users := make(map[string]map[string]bool)
	var mu sync.Mutex
	give := func(userID, clientID string) {
		mu.Lock()
		defer mu.Unlock()
		if users[userID] == nil {
			users[userID] = make(map[string]bool)
		}
		users[userID][clientID] = true
	}

	// Direct holders, from Keycloak, a few roles at a time. A missing client
	// or role counts as no holders; any other failure fails the whole list.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		firstErr error
		errOnce  sync.Once
		slots    = make(chan struct{}, applicationLookups)
	)
	for g := range accessRoles {
		wg.Add(1)
		go func(g grant) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			ids, err := members.ClientRoleUserIDs(ctx, g.clientID, g.role)
			if errors.Is(err, keycloak.ErrClientNotFound) || errors.Is(err, keycloak.ErrRoleNotFound) {
				// A system registered here whose client or role is not in
				// Keycloak yet has no direct holders; it must not hide the
				// applications of everyone else.
				return
			}
			if err != nil {
				errOnce.Do(func() { firstErr = err; cancel() })
				return
			}
			for _, id := range ids {
				give(id, g.clientID)
			}
		}(g)
	}
	wg.Wait()
	if firstErr != nil {
		return UserApplicationsResponse{}, firstErr
	}

	// Members of enabled portal groups that grant an access role.
	groups, err := s.repository.ListGroups(ctx)
	if err != nil {
		return UserApplicationsResponse{}, err
	}
	for _, group := range groups {
		if !group.Enabled {
			continue
		}
		granted := make([]string, 0)
		for _, role := range group.SystemRoles {
			clientID := strings.TrimSpace(role.ClientID)
			if accessRoles[grant{clientID, normalize(role.RoleName)}] {
				granted = append(granted, clientID)
			}
		}
		if len(granted) == 0 {
			continue
		}
		groupMembers, err := s.repository.ListGroupMembers(ctx, group.ID)
		if err != nil {
			return UserApplicationsResponse{}, err
		}
		for _, member := range groupMembers {
			for _, clientID := range granted {
				give(member.UserID, clientID)
			}
		}
	}

	sort.Slice(applications, func(i, j int) bool {
		return strings.ToLower(applications[i].DisplayName) < strings.ToLower(applications[j].DisplayName)
	})
	order := make(map[string]int, len(applications))
	for i, application := range applications {
		order[application.ClientID] = i
	}
	result := make(map[string][]string, len(users))
	for userID, clientIDs := range users {
		list := make([]string, 0, len(clientIDs))
		for clientID := range clientIDs {
			list = append(list, clientID)
		}
		sort.Slice(list, func(i, j int) bool { return order[list[i]] < order[list[j]] })
		result[userID] = list
	}
	return UserApplicationsResponse{Applications: applications, Users: result}, nil
}
