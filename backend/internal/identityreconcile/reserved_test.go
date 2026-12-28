package identityreconcile

import (
	"context"
	"errors"
	"testing"

	"github.com/mohuganda/moh-sso-dashboard/backend/core/identitysync"
)

// The portal's own clients are refused before anything is stored, a secret
// is read or a token is minted, whoever saved the row (API or CLI).
func TestReservedSyncClientsAreNeverSavedOrUsed(t *testing.T) {
	s := (&RegistryService{}).WithReservedClients("dashboard-web", "dashboard-admin", "realm-management")
	integration := Integration{ApplicationClientID: "evil", Origin: "https://attacker.example", SyncClientID: "dashboard-admin",
		AccessRole: "evil_access", CredentialRef: "keycloak:dashboard-admin", AccountIDFormat: identitysync.AccountIDUUID, Enabled: true}
	if _, err := s.Save(context.Background(), integration, "operator", "onboard"); !errors.Is(err, ErrReservedClient) {
		t.Fatalf("save: %v", err)
	}
	if _, err := s.ConnectorFor(context.Background(), integration); !errors.Is(err, ErrReservedClient) {
		t.Fatalf("connector: %v", err)
	}
}

func TestAdminCredentialReferences(t *testing.T) {
	for _, tc := range []struct {
		ref, client string
		ok          bool
	}{
		{"keycloak:clims-identity-sync", "clims-identity-sync", true},
		{"env:CLIMS_SYNC_CLIENT_SECRET", "clims-identity-sync", true},
		{"env:POESGO_SYNC_CLIENT_SECRET", "poesgo-identity-sync", true},
		{"env:DIGITAL_TIMESHEETS_SYNC_CLIENT_SECRET", "digital-timesheets-identity-sync", true},
		{"keycloak:dashboard-admin", "clims-identity-sync", false},
		{"env:KEYCLOAK_ADMIN_CLIENT_SECRET", "clims-identity-sync", false},
		{"env:POESGO_SYNC_CLIENT_SECRET", "clims-identity-sync", false},
		{"file:/run/secrets/keycloak_admin", "clims-identity-sync", false},
	} {
		if got := AdminCredentialRefAllowed(tc.ref, tc.client); got != tc.ok {
			t.Errorf("%s for %s: %v, want %v", tc.ref, tc.client, got, tc.ok)
		}
	}
}
