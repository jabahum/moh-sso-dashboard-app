package rbac

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/moh-sso-dashboard/internal/keycloak"
	"github.com/moh-sso-dashboard/internal/model"
)

// An application's access roles live in two places: the portal's copy (created
// by a manifest import or on Admin → RBAC) and the client role of the same name
// in Keycloak, which is what users are granted. Without the Keycloak role no
// one can be given access, yet nothing used to fail until users looked for the
// application. These helpers check the Keycloak side and create what is
// missing.

// ErrKeycloakUnavailable reports that Keycloak could not be asked about an
// application's client roles.
var ErrKeycloakUnavailable = errors.New("keycloak client roles could not be checked")

// KeycloakClientRoles reads and creates a Keycloak client's roles.
type KeycloakClientRoles interface {
	ClientRoleNames(ctx context.Context, clientID string) ([]string, error)
	CreateClientRole(ctx context.Context, clientID string, req *model.CreateClientRoleRequest) error
}

// KeycloakRoleStatus compares an application's access roles with its Keycloak
// client. Checked is false when no Keycloak administration is configured or
// Keycloak could not be reached (Error says why).
type KeycloakRoleStatus struct {
	Checked      bool     `json:"checked"`
	ClientExists bool     `json:"clientExists"`
	MissingRoles []string `json:"missingRoles"`
	CreatedRoles []string `json:"createdRoles,omitempty"`
	Error        string   `json:"error,omitempty"`
}

// Ready reports whether the client exists with every access role.
func (status KeycloakRoleStatus) Ready() bool {
	return status.Checked && status.ClientExists && len(status.MissingRoles) == 0
}

func (s *Service) SetKeycloakClientRoles(roles KeycloakClientRoles) {
	s.keycloakRoles = roles
}

func (s *Service) keycloakRoleStatus(ctx context.Context, clientID string, accessRoles []string) KeycloakRoleStatus {
	status := KeycloakRoleStatus{MissingRoles: []string{}}
	if s.keycloakRoles == nil {
		return status
	}
	names, err := s.keycloakRoles.ClientRoleNames(ctx, clientID)
	if errors.Is(err, keycloak.ErrClientNotFound) {
		status.Checked = true
		status.MissingRoles = append(status.MissingRoles, accessRoles...)
		return status
	}
	if err != nil {
		status.Error = "Keycloak could not be reached to check the client roles"
		return status
	}
	status.Checked, status.ClientExists = true, true
	// Portal role names are lowercase and tokens are matched without regard
	// to case, so a Keycloak role "CLIMS_Access" is the access role
	// "clims_access", not a missing one to create again.
	present := make(map[string]bool, len(names))
	for _, name := range names {
		present[normalize(name)] = true
	}
	for _, role := range accessRoles {
		if !present[normalize(role)] {
			status.MissingRoles = append(status.MissingRoles, role)
		}
	}
	return status
}

// GetKeycloakAccessRoles reports which of the application's access roles its
// Keycloak client lacks.
func (s *Service) GetKeycloakAccessRoles(ctx context.Context, clientID string) (KeycloakRoleStatus, error) {
	detail, err := s.GetSystem(ctx, clientID)
	if err != nil {
		return KeycloakRoleStatus{}, err
	}
	return s.keycloakRoleStatus(ctx, detail.ClientID, detail.AccessRoles), nil
}

// CreateKeycloakAccessRoles creates, in the application's Keycloak client, the
// access roles it lacks. It never creates the client itself.
func (s *Service) CreateKeycloakAccessRoles(ctx context.Context, clientID, actor string) (KeycloakRoleStatus, error) {
	detail, err := s.GetSystem(ctx, clientID)
	if err != nil {
		return KeycloakRoleStatus{}, err
	}
	return s.createMissingKeycloakRoles(ctx, detail.ClientID, detail.AccessRoles, actor)
}

func (s *Service) createMissingKeycloakRoles(ctx context.Context, clientID string, accessRoles []string, actor string) (KeycloakRoleStatus, error) {
	status := s.keycloakRoleStatus(ctx, clientID, accessRoles)
	if !status.Checked {
		return status, ErrKeycloakUnavailable
	}
	if !status.ClientExists {
		return status, fmt.Errorf("%w: Keycloak has no client %q; onboard it on Admin → Clients first", ErrInvalidInput, clientID)
	}
	for _, role := range status.MissingRoles {
		request := &model.CreateClientRoleRequest{Role: role, Description: "Portal access role for " + clientID}
		if err := s.keycloakRoles.CreateClientRole(ctx, clientID, request); errors.Is(err, keycloak.ErrClientRoleExists) {
			// Created since the status check: it exists, which is all we need.
			continue
		} else if err != nil {
			s.recordKeycloakRolesCreated(ctx, clientID, actor, status.CreatedRoles)
			return status, fmt.Errorf("%w: create client role %q: %v", ErrKeycloakUnavailable, role, err)
		}
		status.CreatedRoles = append(status.CreatedRoles, role)
	}
	status.MissingRoles = []string{}
	s.recordKeycloakRolesCreated(ctx, clientID, actor, status.CreatedRoles)
	return status, nil
}

func (s *Service) recordKeycloakRolesCreated(ctx context.Context, clientID, actor string, roles []string) {
	if len(roles) == 0 {
		return
	}
	details, _ := json.Marshal(map[string]any{"roles": roles})
	_ = s.repository.RecordAuditEvent(ctx, AuditEvent{ActorUserID: actor, Action: "system.keycloak_roles.created", ResourceType: "system", SystemClientID: clientID, Details: details})
}

// requireKeycloakAccessRoles refuses validation, approval and activation while
// the Keycloak client or any of its access roles is missing. Without Keycloak
// administration configured it does not check.
func (s *Service) requireKeycloakAccessRoles(ctx context.Context, clientID string, accessRoles []string) error {
	if s.keycloakRoles == nil {
		return nil
	}
	status := s.keycloakRoleStatus(ctx, clientID, accessRoles)
	switch {
	case !status.Checked:
		return ErrKeycloakUnavailable
	case !status.ClientExists:
		return fmt.Errorf("%w: Keycloak has no client %q; onboard it on Admin → Clients", ErrInvalidInput, clientID)
	case len(status.MissingRoles) > 0:
		return fmt.Errorf("%w: Keycloak client %q lacks the access roles %s; create them in Keycloak (Create in Keycloak on this application, or Admin → Clients → Client roles)", ErrInvalidInput, clientID, strings.Join(status.MissingRoles, ", "))
	}
	return nil
}
