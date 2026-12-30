package clients

import (
	"reflect"
	"testing"

	"github.com/moh-sso-dashboard/internal/model"
)

func TestFilterAccessibleClientsAdminCanSeeClientsWithoutPortalMetadata(t *testing.T) {
	clients := []model.Client{
		{ClientID: "clims-portal", Name: "CLIMS in the portal", Enabled: true,
			RootURL: "https://portals.health.go.ug/apps/extensions/clims",
			BaseURL: "https://portals.health.go.ug/apps/extensions/clims"},
		{ClientID: "external-app", Attributes: map[string]string{"ui.icon": "app"}},
		{ClientID: "registered-app", Attributes: map[string]string{"portal.system": "true"}},
		{ClientID: "account-console", Attributes: map[string]string{"portal.system": "true"}},
		{ClientID: "dashboard-admin"},
	}
	roles := map[string][]string{
		"clims-portal":   {"clims-portal_access"},
		"external-app":   {"external-app_access"},
		"registered-app": {"registered-app_access"},
	}
	for _, tc := range []struct {
		name    string
		admin   bool
		roles   map[string][]string
		wantIDs []string
	}{
		{"admin without client roles", true, nil, []string{"clims-portal", "external-app", "registered-app"}},
		{"non-admin with access roles", false, roles, []string{"registered-app"}},
		{"non-admin without access roles", false, nil, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filtered := filterAccessibleClients(clients, tc.roles, tc.admin, "dashboard-admin")
			ids := make([]string, 0, len(filtered))
			for _, client := range filtered {
				ids = append(ids, client.ClientID)
			}
			if !reflect.DeepEqual(ids, tc.wantIDs) {
				t.Fatalf("client IDs = %v, want %v", ids, tc.wantIDs)
			}
		})
	}
}

func TestFilterAccessibleClientsReturnsAssignedApplicationClients(t *testing.T) {
	clients := []model.Client{
		{
			ClientID:   "dashboard-web",
			Name:       "Portal",
			Attributes: map[string]string{"ui.icon": "dashboard", "portal.system": "true"},
		},
		{
			ClientID:   "partners",
			Name:       "Partners",
			Attributes: map[string]string{"ui.icon": "document", "portal.system": "true"},
		},
		{
			ClientID:   "data-statistics",
			Name:       "Data & Statistics",
			Attributes: map[string]string{"ui.icon": "reporting", "portal.system": "true"},
		},
		{
			ClientID:   "dashboard-admin",
			Name:       "Technical admin client",
			Attributes: map[string]string{"ui.icon": "settings", "portal.system": "true"},
		},
	}

	filtered := filterAccessibleClients(
		clients,
		map[string][]string{
			"dashboard-web":   {"dashboard-web_access", "portal_user"},
			"partners":        {"partners_access", "viewer"},
			"data-statistics": {"data-statistics_access", "report_viewer"},
		},
		false,
		"",
	)

	got := make([]string, 0, len(filtered))
	for _, client := range filtered {
		got = append(got, client.ClientID)
	}

	want := []string{"dashboard-web", "partners", "data-statistics"}
	if len(got) != len(want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected %v, got %v", want, got)
		}
	}
}

func TestFilterAccessibleClientsSkipsClientsWithoutUiMetadata(t *testing.T) {
	filtered := filterAccessibleClients(
		[]model.Client{
			{
				ClientID:   "partners",
				Name:       "Partners",
				Attributes: map[string]string{"ui.icon": "document", "portal.system": "true"},
			},
			{
				ClientID: "technical-client",
				Name:     "Technical",
			},
		},
		map[string][]string{
			"partners":         {"partners_access"},
			"technical-client": {"technical-client_access"},
		},
		false,
		"",
	)

	if len(filtered) != 1 || filtered[0].ClientID != "partners" {
		t.Fatalf("expected only Partners client, got %v", filtered)
	}
}

// Only Keycloak's built-in clients and the portal's admin client are hidden,
// by exact name: applications whose names merely start with "account" or end
// in "-admin" are listed, and the built-in broker is not.
func TestTechnicalClientsAreHiddenByExactName(t *testing.T) {
	var clients []model.Client
	for _, id := range []string{
		"accounts-mis", "dhis2-admin", "admin-cli-tools", "realm-management-reports",
		"account", "account-console", "admin-cli", "broker", "realm-management", "security-admin-console",
		"dashboard-admin",
	} {
		clients = append(clients, model.Client{ClientID: id})
	}
	filtered := filterAccessibleClients(clients, nil, true, "dashboard-admin")
	ids := make([]string, 0, len(filtered))
	for _, client := range filtered {
		ids = append(ids, client.ClientID)
	}
	want := []string{"accounts-mis", "dhis2-admin", "admin-cli-tools", "realm-management-reports"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("listed %v, want %v", ids, want)
	}
}
