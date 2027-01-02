package rbac

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/moh-sso-dashboard/internal/authz"
	"github.com/moh-sso-dashboard/module"
)

func manifestFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "examples", "manifests", name+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestApplicationManifestExamplesAndValidation(t *testing.T) {
	modules := []module.Info{{ID: "metrics", Version: "v0.1.0", Enabled: true}}
	for _, name := range []string{"internal", "external", "microfrontend"} {
		if _, _, err := parseApplicationManifest(manifestFixture(t, name), "development", modules); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	external := manifestFixture(t, "external")
	for name, document := range map[string]string{
		"schema":                strings.Replace(external, ManifestAPIVersion, "unknown/v9", 1),
		"unknown field":         external + "secret: forbidden\n",
		"duplicate field":       external + "kind: Application\n",
		"multiple applications": external + "\n---\n" + external,
		"duplicate role":        strings.Replace(external, "[report_viewer]", "[report_viewer, report_viewer]", 1),
		"environment":           strings.Replace(external, "environment: development", "environment: production", 1),
		"URL":                   strings.Replace(external, "url: https://health-bi.example.org/", "url: javascript:alert(1)", 1),
		"credentials":           strings.Replace(external, "url: https://health-bi.example.org/", "url: https://user:password@health-bi.example.org/", 1),
		"version":               strings.Replace(external, "version: 1.0.0", "version: 01.0.0", 1),
		"oversize":              strings.Repeat("x", maxManifestBytes+1),
	} {
		if _, _, err := parseApplicationManifest(document, "development", modules); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	internal := manifestFixture(t, "internal")
	if _, _, err := parseApplicationManifest(internal, "development", nil); err == nil {
		t.Fatal("accepted uncompiled module")
	}
	modules[0].Enabled = false
	if _, _, err := parseApplicationManifest(internal, "development", modules); err == nil {
		t.Fatal("accepted disabled module")
	}
	for _, path := range []string{"/", "/apps/../admin/home", "/portal/admin/home", "//example.org/app", "/apps/%2e%2e/admin", "/api/v1/users"} {
		if manifestPortalPath(path) {
			t.Errorf("accepted unsafe route %s", path)
		}
	}
	microfrontend := manifestFixture(t, "microfrontend")
	for _, document := range []string{
		strings.Replace(microfrontend, "@moh-extensions/example-reports", "@moh-sso/users", 1),
		strings.ReplaceAll(microfrontend, "/apps/extensions/example-reports", "/apps/other"),
		microfrontend + "  navigation:\n    - id: duplicate\n      label: Duplicate\n      path: /apps/extensions/example-reports\n",
	} {
		if _, _, err := parseApplicationManifest(document, "development", nil); err == nil {
			t.Fatal("accepted invalid microfrontend")
		}
	}
}

func TestApplicationManifestNavigationFolders(t *testing.T) {
	microfrontend := manifestFixture(t, "microfrontend")
	manifest, input, err := parseApplicationManifest(microfrontend, "development", nil)
	if err != nil {
		t.Fatal(err)
	}
	folder := manifest.Spec.Navigation[1]
	if folder.Path != "" || len(folder.Children) != 2 || !strings.Contains(input.Navigation, `"children":[`) {
		t.Fatalf("the folder and its pages should reach the registry: %+v %s", folder, input.Navigation)
	}

	base := strings.SplitN(microfrontend, "  navigation:\n", 2)[0] + "  navigation:\n"
	route := "/apps/extensions/example-reports"
	nested := func(levels int) string {
		var doc strings.Builder
		doc.WriteString(base)
		indent := "    "
		for level := 1; level <= levels; level++ {
			fmt.Fprintf(&doc, "%s- id: folder-%d\n%s  label: Folder %d\n%s  children:\n", indent, level, indent, level, indent)
			indent += "    "
		}
		fmt.Fprintf(&doc, "%s- id: page\n%s  label: Page\n%s  path: %s/page\n", indent, indent, indent, route)
		return doc.String()
	}
	if _, _, err := parseApplicationManifest(nested(4), "development", nil); err != nil {
		t.Fatalf("four levels of folders should be accepted: %v", err)
	}
	many := base
	for index := 0; index < 200; index++ {
		many += fmt.Sprintf("    - id: page-%d\n      label: Page %d\n      path: %s/page-%d\n", index, index, route, index)
	}
	if _, _, err := parseApplicationManifest(many, "development", nil); err != nil {
		t.Fatalf("200 entries should be accepted: %v", err)
	}
	for name, document := range map[string]string{
		"five levels of folders": nested(5),
		"folder with a path":     base + "    - id: folder\n      label: Folder\n      path: " + route + "\n      children:\n        - id: page\n          label: Page\n          path: " + route + "/page\n",
		"empty folder":           base + "    - id: folder\n      label: Folder\n      children: []\n",
		"page without a path":    base + "    - id: page\n      label: Page\n",
		"page outside the route": base + "    - id: folder\n      label: Folder\n      children:\n        - id: page\n          label: Page\n          path: /apps/other\n",
		"duplicate id in folder": base + "    - id: page\n      label: Page\n      path: " + route + "\n    - id: folder\n      label: Folder\n      children:\n        - id: page\n          label: Page\n          path: " + route + "/page\n",
		"201 entries":            many + "    - id: one-more\n      label: One more\n      path: " + route + "/one-more\n",
	} {
		if _, _, err := parseApplicationManifest(document, "development", nil); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestHostedMicrofrontendTemplateManifest(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "examples", "hosted-microfrontend", "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	manifest, _, err := parseApplicationManifest(string(raw), "development", nil)
	if err != nil {
		t.Fatalf("template manifest is invalid: %v", err)
	}
	if manifest.Spec.Launch.Mode != "microfrontend" || manifest.Spec.Launch.Config["apiBaseUrl"] == "" {
		t.Fatalf("template manifest should show a microfrontend with launch.config: %+v", manifest.Spec.Launch)
	}
}

func TestPartnersPortalManifests(t *testing.T) {
	// development-cdn.yaml is a development manifest that loads the published
	// package, screens only like production.
	for _, file := range []string{"production", "development", "development-cdn"} {
		environment := strings.TrimSuffix(file, "-cdn")
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "infra", "applications", "partners-portal", file+".yaml"))
		if err != nil {
			t.Fatal(err)
		}
		manifest, _, err := parseApplicationManifest(string(raw), environment, nil)
		if err != nil {
			t.Fatalf("%s manifest is invalid: %v", file, err)
		}
		launch := manifest.Spec.Launch
		if manifest.Metadata.ID != "partners" || launch.Route != "/apps/extensions/partners" {
			t.Fatalf("%s manifest has the wrong id or route: %+v", file, manifest)
		}
		required := []string{"assetsBaseUrl", "keycloakUrl", "keycloakRealm", "keycloakClientId"}
		if file == "development" {
			// Production runs screens-only until the partners API URL is known.
			required = append(required, "apiBaseUrl")
		}
		for _, key := range required {
			if launch.Config[key] == "" {
				t.Fatalf("%s manifest is missing launch.config.%s", file, key)
			}
		}
		// The production manifest is imported as-is: no placeholder hosts.
		if environment == "production" && strings.Contains(string(raw), ".invalid") {
			t.Fatalf("production manifest still has a .invalid placeholder")
		}
	}
}

func TestApplicationManifestLaunchConfig(t *testing.T) {
	microfrontend := manifestFixture(t, "microfrontend")
	manifest, _, err := parseApplicationManifest(microfrontend, "development", nil)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Spec.Launch.Config["apiBaseUrl"] != "https://reports.example.org/api" {
		t.Fatalf("config not parsed: %+v", manifest.Spec.Launch.Config)
	}
	empty := strings.Replace(microfrontend, "    config:\n", "    config: {}\n    ignored:\n", 1)
	empty = strings.Replace(empty, "    ignored:\n      apiBaseUrl: https://reports.example.org/api\n      assetsBaseUrl: https://reports.example.org/assets\n", "", 1)
	if manifest, _, err := parseApplicationManifest(empty, "development", nil); err != nil || manifest.Spec.Launch.Config != nil {
		t.Fatalf("empty config not normalised: %+v %v", manifest.Spec.Launch.Config, err)
	}
	configLine := "      assetsBaseUrl: https://reports.example.org/assets\n"
	tooMany := ""
	for index := 0; index < maxManifestConfigKeys; index++ {
		tooMany += fmt.Sprintf("      key%d: value\n", index)
	}
	for name, document := range map[string]string{
		"snake key":     strings.Replace(microfrontend, configLine, "      assets_base: x\n", 1),
		"upper key":     strings.Replace(microfrontend, configLine, "      AssetsBase: x\n", 1),
		"secret key":    strings.Replace(microfrontend, configLine, "      clientSecret: x\n", 1),
		"token key":     strings.Replace(microfrontend, configLine, "      accessToken: x\n", 1),
		"nested value":  strings.Replace(microfrontend, configLine, "      assets:\n        base: x\n", 1),
		"number value":  strings.Replace(microfrontend, configLine, "      retries: [1]\n", 1),
		"multiline":     strings.Replace(microfrontend, configLine, "      banner: \"one\\ntwo\"\n", 1),
		"long value":    strings.Replace(microfrontend, configLine, "      banner: "+strings.Repeat("x", maxManifestConfigValue+1)+"\n", 1),
		"api URL":       strings.Replace(microfrontend, "apiBaseUrl: https://reports.example.org/api", "apiBaseUrl: javascript:alert(1)", 1),
		"api URL query": strings.Replace(microfrontend, "apiBaseUrl: https://reports.example.org/api", "apiBaseUrl: https://reports.example.org/api?x=1", 1),
		// The shell switches stylesheets under assetsBaseUrl on and off; a
		// portal path would switch off the portal's own.
		"assets path":   strings.Replace(microfrontend, configLine, "      assetsBaseUrl: /assets/\n", 1),
		"other URL key": strings.Replace(microfrontend, configLine, "      keycloakUrl: javascript:alert(1)\n", 1),
		"too many":      strings.Replace(microfrontend, configLine, tooMany, 1),
	} {
		if document == microfrontend {
			t.Fatalf("%s: fixture changed; update this test", name)
		}
		if _, _, err := parseApplicationManifest(document, "development", nil); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	scalars := strings.Replace(microfrontend, configLine, "      retries: 3\n      beta: true\n", 1)
	if manifest, _, err := parseApplicationManifest(scalars, "development", nil); err != nil || manifest.Spec.Launch.Config["retries"] != "3" || manifest.Spec.Launch.Config["beta"] != "true" {
		t.Errorf("YAML scalars should arrive as strings: %+v %v", manifest.Spec.Launch.Config, err)
	}
	external := manifestFixture(t, "external")
	withConfig := strings.Replace(external, "    url: https://health-bi.example.org/\n", "    url: https://health-bi.example.org/\n    config:\n      apiBaseUrl: https://health-bi.example.org/api\n", 1)
	if withConfig == external {
		t.Fatal("external fixture changed; update this test")
	}
	if _, _, err := parseApplicationManifest(withConfig, "development", nil); err == nil {
		t.Error("accepted config on an external launch")
	}
}

func TestApplicationManifestAdminRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, identity := range []string{"reader", "writer", "admin"} {
		service := NewService(nil)
		service.ConfigureManifests("development", nil)
		r := gin.New()
		r.Use(func(c *gin.Context) {
			actor := authz.Context{UserID: "test", IsAdmin: identity == "admin", Permissions: []authz.Permission{authz.PermissionRBACRead}}
			if identity != "reader" {
				actor.Permissions = append(actor.Permissions, authz.PermissionRBACWrite, authz.PermissionRBACRolesWrite)
			}
			c.Set(authz.ContextKey, actor)
		})
		RegisterAdminRoutes(r.Group("/api/v1/admin"), NewHandler(service), nil)
		raw, _ := json.Marshal(ManifestRequest{Document: manifestFixture(t, "external")})
		response := httptest.NewRecorder()
		r.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/admin/rbac/application-manifests/validate", bytes.NewReader(raw)))
		want := http.StatusForbidden
		if identity == "admin" {
			want = http.StatusOK
		}
		if response.Code != want {
			t.Fatalf("%s: expected %d, got %d %s", identity, want, response.Code, response.Body.String())
		}
	}
}

func TestApplicationManifestSideNavigation(t *testing.T) {
	document := manifestFixture(t, "microfrontend")
	_, input, err := parseApplicationManifest(document, "development", nil)
	if err != nil || input.DisplayInSideNav == nil || !*input.DisplayInSideNav || input.Navigation == "" {
		t.Fatalf("default: side navigation should follow the navigation entries: %+v %v", input, err)
	}

	own := strings.Replace(document, "sideNavigation: true", "sideNavigation: false", 1)
	if own == document {
		t.Fatal("the microfrontend example has no sideNavigation field")
	}
	manifest, input, err := parseApplicationManifest(own, "development", nil)
	if err != nil {
		t.Fatal(err)
	}
	if input.DisplayInSideNav == nil || *input.DisplayInSideNav || input.Navigation == "" {
		t.Fatalf("sideNavigation: false must leave the portal panel off and keep the pages: %+v", input)
	}
	if manifest.Spec.SideNavigation == nil || *manifest.Spec.SideNavigation {
		t.Fatal("sideNavigation was not kept in the stored manifest")
	}

	external := manifestFixture(t, "external")
	withField := strings.Replace(external, "  access:\n", "  sideNavigation: false\n  access:\n", 1)
	if withField == external {
		t.Fatal("external fixture has no access block")
	}
	if _, _, err := parseApplicationManifest(withField, "development", nil); err == nil {
		t.Fatal("accepted sideNavigation on an external launch")
	}
}

func TestApplicationManifestMobileClients(t *testing.T) {
	external := manifestFixture(t, "external")
	withMobile := func(block string) string {
		document := strings.Replace(external, "  access:\n", block+"  access:\n", 1)
		if document == external {
			t.Fatal("external fixture has no access block")
		}
		return document
	}
	manifest, _, err := parseApplicationManifest(withMobile("  mobile:\n    clients:\n      - keycloakClientId: health-bi-mobile\n        platforms: [ios, android]\n"), "development", nil)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Spec.Mobile == nil || len(manifest.Spec.Mobile.Clients) != 1 || manifest.Spec.Mobile.Clients[0].KeycloakClientID != "health-bi-mobile" ||
		strings.Join(manifest.Spec.Mobile.Clients[0].Platforms, ",") != "android,ios" {
		t.Fatalf("mobile clients not parsed and sorted: %+v", manifest.Spec.Mobile)
	}
	if manifest, _, err := parseApplicationManifest(external, "development", nil); err != nil || manifest.Spec.Mobile != nil {
		t.Fatalf("a manifest without mobile must stay without it: %+v %v", manifest.Spec.Mobile, err)
	}
	for name, block := range map[string]string{
		"no clients":       "  mobile:\n    clients: []\n",
		"own client":       "  mobile:\n    clients:\n      - keycloakClientId: health-bi\n        platforms: [android]\n",
		"duplicate client": "  mobile:\n    clients:\n      - keycloakClientId: bi-mobile\n        platforms: [android]\n      - keycloakClientId: bi-mobile\n        platforms: [ios]\n",
		"bad client id":    "  mobile:\n    clients:\n      - keycloakClientId: Bi_Mobile\n        platforms: [android]\n",
		"no platforms":     "  mobile:\n    clients:\n      - keycloakClientId: bi-mobile\n        platforms: []\n",
		"unknown platform": "  mobile:\n    clients:\n      - keycloakClientId: bi-mobile\n        platforms: [windows]\n",
		"twice platform":   "  mobile:\n    clients:\n      - keycloakClientId: bi-mobile\n        platforms: [ios, ios]\n",
		"unknown field":    "  mobile:\n    clients:\n      - keycloakClientId: bi-mobile\n        platforms: [ios]\n        clientSecret: x\n",
		"too many": "  mobile:\n    clients:\n" +
			"      - {keycloakClientId: bi-a, platforms: [ios]}\n      - {keycloakClientId: bi-b, platforms: [ios]}\n      - {keycloakClientId: bi-c, platforms: [ios]}\n      - {keycloakClientId: bi-d, platforms: [ios]}\n      - {keycloakClientId: bi-e, platforms: [ios]}\n",
	} {
		if _, _, err := parseApplicationManifest(withMobile(block), "development", nil); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	microfrontend := manifestFixture(t, "microfrontend")
	moduleClient := strings.Replace(microfrontend, "      apiBaseUrl: https://reports.example.org/api\n", "      apiBaseUrl: https://reports.example.org/api\n      keycloakClientId: reports-portal\n", 1)
	moduleClient = strings.Replace(moduleClient, "  access:\n", "  mobile:\n    clients:\n      - keycloakClientId: reports-portal\n        platforms: [android]\n  access:\n", 1)
	if _, _, err := parseApplicationManifest(moduleClient, "development", nil); err == nil || !strings.Contains(err.Error(), "own public client") {
		t.Errorf("accepted the module's browser client as a mobile client: %v", err)
	}
}
