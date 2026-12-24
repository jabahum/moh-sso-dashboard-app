package rbac

import "testing"

// Synchronization must ignore the placeholder systems migration 000075 deleted, so a Keycloak
// client that still exists cannot recreate the system or its roles.
func TestSyncSkipsRemovedPlaceholderClients(t *testing.T) {
	for _, clientID := range []string{"outbreak-management", "outbreak-management-admin", "integrated-outbreak-system", "eservices", "research-studies", "reference-registers", "case-registers", "utilities"} {
		if !shouldSkipClientID(clientID) {
			t.Errorf("expected sync to skip removed client %q", clientID)
		}
	}
	for _, clientID := range []string{"data-statistics", "partners", "clims", "settings"} {
		if shouldSkipClientID(clientID) {
			t.Errorf("did not expect sync to skip %q", clientID)
		}
	}
}
