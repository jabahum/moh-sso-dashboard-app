package config

import (
	"slices"
	"strings"
)

// keycloakBuiltInClients are created by Keycloak in every realm.
var keycloakBuiltInClients = []string{
	"account", "account-console", "admin-cli", "broker", "realm-management", "security-admin-console",
}

// IsKeycloakBuiltInClient reports whether Keycloak created this client itself.
func IsKeycloakBuiltInClient(clientID string) bool {
	return slices.Contains(keycloakBuiltInClients, strings.TrimSpace(clientID))
}

// IsProtectedClient reports whether the portal signs people in, administers
// Keycloak or calls other systems with this client ID, or Keycloak itself owns
// it. Disabling, retiring or deleting such a client breaks sign-in for
// everyone, so neither the Clients page nor the application registry may.
func (c *Config) IsProtectedClient(clientID string) bool {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return false
	}
	protected := append([]string{}, keycloakBuiltInClients...)
	if c != nil {
		protected = append(protected, c.KeycloakWebClientID, c.KeycloakAdminClientID,
			c.PlatformAuthClientID, c.HealthBIKeycloakClientID)
	}
	for _, id := range protected {
		if strings.TrimSpace(id) == clientID {
			return true
		}
	}
	return false
}
