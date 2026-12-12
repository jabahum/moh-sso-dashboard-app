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
