package rbac

import (
	"reflect"
	"strings"
	"testing"

	"github.com/moh-sso-dashboard/module"
)

func systemFromManifestInput(input UpsertSystemInput, roles []string) SystemDetail {
	return SystemDetail{
		System: System{ClientID: input.ClientID, DisplayName: input.DisplayName, Description: input.Description, Icon: input.Icon,
			Category: input.Category, OwnerTeam: input.OwnerTeam, OwnerName: input.OwnerName, OwnerEmail: input.OwnerEmail,
			SupportURL: input.SupportURL, LaunchURL: input.LaunchURL, SystemType: input.SystemType, LaunchMode: input.LaunchMode,
			IntegrationType: input.IntegrationType, Navigation: input.Navigation, DisplayInSideNav: input.DisplayInSideNav != nil && *input.DisplayInSideNav},
		AccessRoles: roles,
	}
}

// An application imported from a manifest exports a manifest that imports
// again and says the same thing.
func TestManifestExportRoundTrip(t *testing.T) {
	modules := []module.Info{{ID: "metrics", Version: "v0.1.0", Enabled: true}}
	for _, name := range []string{"internal", "external", "microfrontend"} {
		t.Run(name, func(t *testing.T) {
			imported, input, err := parseApplicationManifest(manifestFixture(t, name), "development", modules)
			if err != nil {
				t.Fatal(err)
			}
			exported := buildManifestExport(systemFromManifestInput(input, imported.Spec.Access.Roles), &imported, "development", modules)
			if !exported.Valid || len(exported.Warnings) != 0 || !exported.FromImport {
				t.Fatalf("valid %v, warnings %v", exported.Valid, exported.Warnings)
			}
			again, _, err := parseApplicationManifest(exported.Document, "development", modules)
			if err != nil {
				t.Fatalf("export does not import: %v\n%s", err, exported.Document)
			}
			if !reflect.DeepEqual(again, imported) {
				t.Fatalf("round trip changed the manifest:\n got %+v\nwant %+v", again, imported)
			}
			if exported.FileName != imported.Metadata.ID+".application.yaml" {
				t.Fatalf("file name %q", exported.FileName)
			}
		})
	}
}

// An application registered by hand exports a draft that names what is missing.
func TestManifestExportOfHandRegisteredApplication(t *testing.T) {
	detail := SystemDetail{System: System{ClientID: "alerts", DisplayName: "Alerts", SystemType: "external", LaunchMode: "new_tab",
		LaunchURL: "https://alerts.example.org", OwnerTeam: "Surveillance", Navigation: `[{"id":"home","label":"Home","path":"/alerts"}]`}}
	exported := buildManifestExport(detail, nil, "development", nil)
	if exported.Valid || exported.FromImport {
		t.Fatalf("valid %v, fromImport %v", exported.Valid, exported.FromImport)
	}
	all := strings.Join(exported.Warnings, "\n")
	for _, want := range []string{"metadata.version", "spec.owner.name", "spec.owner.email", "spec.supportUrl", "spec.access.roles", "Side panel pages are left out", "does not import"} {
		if !strings.Contains(all, want) {
			t.Errorf("warnings miss %q:\n%s", want, all)
		}
	}
	if !reflect.DeepEqual(exported.Manifest.Spec.Launch, ManifestLaunch{Mode: "external", URL: "https://alerts.example.org"}) || exported.Manifest.Spec.Navigation != nil {
		t.Fatalf("launch %+v, navigation %+v", exported.Manifest.Spec.Launch, exported.Manifest.Spec.Navigation)
	}

	detail.OwnerName, detail.OwnerEmail, detail.SupportURL, detail.Navigation = "Jane Doe", "alerts@example.org", "https://alerts.example.org/help", ""
	detail.AccessRoles = []string{"viewer"}
	exported = buildManifestExport(detail, nil, "development", nil)
	if !exported.Valid || len(exported.Warnings) != 1 || !strings.Contains(exported.Warnings[0], "metadata.version") {
		t.Fatalf("complete draft: valid %v, warnings %v", exported.Valid, exported.Warnings)
	}

	internal := SystemDetail{System: System{ClientID: "metrics", DisplayName: "Metrics", SystemType: "platform", LaunchMode: "internal", LaunchURL: "/metrics"}}
	exported = buildManifestExport(internal, nil, "development", nil)
	if exported.Manifest.Spec.Launch.Mode != "internal" || !strings.Contains(strings.Join(exported.Warnings, "\n"), "launch.module is empty") {
		t.Fatalf("internal draft: %+v %v", exported.Manifest.Spec.Launch, exported.Warnings)
	}
}

// A module that keeps its own navigation exports sideNavigation: false and its pages.
func TestManifestExportKeepsSideNavigationOff(t *testing.T) {
	document := strings.Replace(manifestFixture(t, "microfrontend"), "sideNavigation: true", "sideNavigation: false", 1)
	imported, input, err := parseApplicationManifest(document, "development", nil)
	if err != nil {
		t.Fatal(err)
	}
	exported := buildManifestExport(systemFromManifestInput(input, imported.Spec.Access.Roles), &imported, "development", nil)
	again, _, err := parseApplicationManifest(exported.Document, "development", nil)
	if err != nil {
		t.Fatalf("export does not import: %v\n%s", err, exported.Document)
	}
	if !reflect.DeepEqual(again, imported) {
		t.Fatalf("round trip changed the manifest:\n got %+v\nwant %+v", again, imported)
	}
}

// The phone apps' clients live only in the imported manifest; export keeps them.
func TestManifestExportKeepsMobileClients(t *testing.T) {
	document := strings.Replace(manifestFixture(t, "external"), "  access:\n", "  mobile:\n    clients:\n      - keycloakClientId: health-bi-mobile\n        platforms: [android, ios]\n  access:\n", 1)
	imported, input, err := parseApplicationManifest(document, "development", nil)
	if err != nil || imported.Spec.Mobile == nil {
		t.Fatal(err)
	}
	exported := buildManifestExport(systemFromManifestInput(input, imported.Spec.Access.Roles), &imported, "development", nil)
	again, _, err := parseApplicationManifest(exported.Document, "development", nil)
	if err != nil || !reflect.DeepEqual(again, imported) {
		t.Fatalf("mobile clients lost on export: %v\n%s", err, exported.Document)
	}
}
