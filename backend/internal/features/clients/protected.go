package clients

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/moh-sso-dashboard/internal/http/response"
	models "github.com/moh-sso-dashboard/internal/model"
)

// ErrProtectedClient: the portal signs people in, administers Keycloak or
// calls other systems with this client, or Keycloak itself owns it. Changing,
// disabling or deleting it, or rotating its secret, would break sign-in or hand
// out the portal's own credentials, so the clients API refuses every write to it.
var ErrProtectedClient = errors.New("client is used by the portal or by Keycloak itself")

// keycloakBuiltInClients are created by Keycloak in every realm.
var keycloakBuiltInClients = []string{
	"account", "account-console", "admin-cli", "broker", "realm-management", "security-admin-console",
}

// adminClientID is the client the portal administers Keycloak with.
func (s *Service) adminClientID() string {
	if s == nil || s.cfg == nil {
		return ""
	}
	return s.cfg.KeycloakAdminClientID
}

func (s *Service) isProtectedClient(clientID string) bool {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return false
	}
	protected := append([]string{}, keycloakBuiltInClients...)
	if s.cfg != nil {
		protected = append(protected, s.cfg.KeycloakWebClientID, s.cfg.KeycloakAdminClientID,
			s.cfg.PlatformAuthClientID, s.cfg.HealthBIKeycloakClientID)
	}
	for _, id := range protected {
		if strings.TrimSpace(id) == clientID {
			return true
		}
	}
	return false
}

// writableClient returns the client only when the clients API may change it.
// It fails closed: a client it cannot read is not written.
func (s *Service) writableClient(id uuid.UUID) (*models.Client, error) {
	client, err := s.repo.GetClientByID(id)
	if err != nil {
		return nil, fmt.Errorf("get client: %w", err)
	}
	if client == nil {
		return nil, errors.New("client not found")
	}
	if s.isProtectedClient(client.ClientID) {
		return nil, ErrProtectedClient
	}
	return client, nil
}

// failProtected answers 403 when err is ErrProtectedClient.
func failProtected(c *gin.Context, err error) bool {
	if !errors.Is(err, ErrProtectedClient) {
		return false
	}
	response.Fail(c, http.StatusForbidden, "PROTECTED_CLIENT",
		"This client is used by the portal itself or by Keycloak and cannot be changed here.")
	return true
}
