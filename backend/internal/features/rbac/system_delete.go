package rbac

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/internal/keycloak"
)

// ErrSystemNotRetired: only a retired system can be deleted.
var ErrSystemNotRetired = errors.New("retire the system before deleting it")

// ErrSystemHasIdentitySync: the identity-sync binding, with its runs and
// revocations, is removed on its own page first.
var ErrSystemHasIdentitySync = errors.New("remove the system's identity sync before deleting it")

// KeycloakClientRemover deletes a system's Keycloak client when the
// administrator asks for it.
type KeycloakClientRemover interface {
	GetClientByClientID(clientID string) (*keycloak.ClientInfo, error)
	DeleteClient(id string) error
}

// DeleteSystemInput confirms a system delete. ConfirmClientID must repeat the
// system's client ID.
type DeleteSystemInput struct {
	ConfirmClientID      string `json:"confirmClientId"`
	Reason               string `json:"reason"`
	DeleteKeycloakClient bool   `json:"deleteKeycloakClient"`
}

// DeleteSystemResult says what was removed. KeycloakClientError is set when
// the registry entry was deleted but the Keycloak client could not be.
type DeleteSystemResult struct {
	ClientID              string `json:"clientId"`
	KeycloakClientDeleted bool   `json:"keycloakClientDeleted"`
	KeycloakClientError   string `json:"keycloakClientError,omitempty"`
}

func (s *Service) SetKeycloakClientRemover(remover KeycloakClientRemover) {
	s.keycloakClients = remover
}

// DeleteSystem removes a retired system from the registry: its roles, access
// roles, group grants, machine identities and notification log go with it;
// the audit trail is kept. With DeleteKeycloakClient it then deletes the
// Keycloak client of the same client ID.
func (s *Service) DeleteSystem(ctx context.Context, clientID string, input DeleteSystemInput, actor authz.Context) (DeleteSystemResult, error) {
	clientID = strings.TrimSpace(clientID)
	input.Reason = strings.TrimSpace(input.Reason)
	if clientID == "" {
		return DeleteSystemResult{}, fmt.Errorf("%w: clientId is required", ErrInvalidInput)
	}
	if strings.TrimSpace(input.ConfirmClientID) != clientID {
		return DeleteSystemResult{}, fmt.Errorf("%w: type the system's client ID to confirm", ErrInvalidInput)
	}
	if input.Reason == "" || len(input.Reason) > 2000 {
		return DeleteSystemResult{}, fmt.Errorf("%w: a reason of 1–2000 characters is required", ErrInvalidInput)
	}
	if !actor.HasPermission(authz.PermissionRBACWrite) || !actor.HasPermission(authz.PermissionRBACRolesWrite) {
		return DeleteSystemResult{}, ErrLifecycleForbidden
	}
	if s.isProtectedApplication(clientID) {
		return DeleteSystemResult{}, ErrProtectedApplication
	}
	if input.DeleteKeycloakClient && !actor.HasPermission(authz.PermissionClientsWrite) {
		return DeleteSystemResult{}, ErrKeycloakClientForbidden
	}
	if input.DeleteKeycloakClient && s.keycloakClients == nil {
		return DeleteSystemResult{}, fmt.Errorf("%w: Keycloak client deletion is not configured", ErrInvalidInput)
	}

	if err := s.repository.DeleteSystem(ctx, clientID, actor.UserID, input.Reason, input.DeleteKeycloakClient); err != nil {
		return DeleteSystemResult{}, err
	}
	result := DeleteSystemResult{ClientID: clientID}
	if !input.DeleteKeycloakClient {
		return result, nil
	}

	outcome := "deleted"
	if err := s.deleteKeycloakClient(clientID); err != nil {
		result.KeycloakClientError = "the Keycloak client could not be deleted; delete it on the Clients page"
		outcome = err.Error()
	} else {
		result.KeycloakClientDeleted = true
	}
	if err := s.recordAudit(ctx, "system.keycloak_client_deleted", "system", clientID, clientID, "", "", map[string]any{"outcome": outcome}); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Service) deleteKeycloakClient(clientID string) error {
	client, err := s.keycloakClients.GetClientByClientID(clientID)
	if err != nil {
		return err
	}
	if client == nil || strings.TrimSpace(client.ID) == "" {
		return nil // already gone
	}
	return s.keycloakClients.DeleteClient(client.ID)
}

// IsSystemRegistered reports whether a client ID has a registry entry, so the
// Clients page can refuse to delete a client the portal still uses.
func (s *Service) IsSystemRegistered(ctx context.Context, clientID string) (bool, error) {
	_, err := s.repository.GetSystem(ctx, strings.TrimSpace(clientID))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return false, err
}
