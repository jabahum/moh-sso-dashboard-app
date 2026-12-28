package identityreconcile

import (
	"errors"
	"fmt"
	"strings"
)

// ErrReservedClient: the sync client is one the portal itself runs on, or one
// Keycloak owns. Identity sync mints the sync client's token and sends it to
// the application's origin, so these clients are never accepted.
var ErrReservedClient = errors.New("identity sync cannot use the portal's own or Keycloak's built-in clients")

// ErrCredentialRefNotAllowed: a credential reference entered through the admin
// API may only name the sync client's own secret.
var ErrCredentialRefNotAllowed = errors.New("credential reference not allowed through the admin API")

// WithReservedClients sets the clients identity sync refuses to save or use.
func (s *RegistryService) WithReservedClients(ids ...string) *RegistryService {
	s.ReservedClients = map[string]bool{}
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			s.ReservedClients[id] = true
		}
	}
	return s
}

func (s *RegistryService) checkNotReserved(integration Integration) error {
	if s.ReservedClients[strings.TrimSpace(integration.SyncClientID)] {
		return fmt.Errorf("%w: %s", ErrReservedClient, integration.SyncClientID)
	}
	return nil
}

// SyncSecretEnvName is the environment variable that holds a sync client's
// secret by convention: clims-identity-sync reads CLIMS_SYNC_CLIENT_SECRET.
func SyncSecretEnvName(syncClientID string) string {
	name := strings.TrimSuffix(strings.TrimSpace(syncClientID), "-identity-sync")
	name = strings.NewReplacer("-", "_", ".", "_").Replace(strings.ToUpper(name))
	return name + "_SYNC_CLIENT_SECRET"
}

// AdminCredentialRefAllowed reports whether the admin API may store ref for
// syncClientID: keycloak:<sync client> (Validate ties it to the sync client) or
// env:<SyncSecretEnvName>. file: references and other variables can only be
// set by an operator with the identity-sync CLI, so a portal administrator
// cannot point the sync token request at any variable or file of the backend.
func AdminCredentialRefAllowed(ref, syncClientID string) bool {
	return ref == keycloakCredentialPrefix+syncClientID || ref == "env:"+SyncSecretEnvName(syncClientID)
}
