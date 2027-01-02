package rbac

import (
	"encoding/json"
	"fmt"
	"io"
	"net/mail"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	systemrbac "github.com/moh-sso-dashboard/internal/features/system_rbac"
	"github.com/moh-sso-dashboard/module"
	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/semver"
)

const ManifestAPIVersion = "portal.moh.go.ug/v1alpha1"
const maxManifestBytes = 128 * 1024

type ApplicationManifest struct {
	APIVersion string           `json:"apiVersion" yaml:"apiVersion"`
	Kind       string           `json:"kind" yaml:"kind"`
	Metadata   ManifestMetadata `json:"metadata" yaml:"metadata"`
	Spec       ManifestSpec     `json:"spec" yaml:"spec"`
}

type ManifestMetadata struct {
	ID          string `json:"id" yaml:"id"`
	Name        string `json:"name" yaml:"name"`
	Version     string `json:"version" yaml:"version"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
}

type ManifestSpec struct {
	Environment string               `json:"environment" yaml:"environment"`
	Owner       ManifestOwner        `json:"owner" yaml:"owner"`
	SupportURL  string               `json:"supportUrl" yaml:"supportUrl"`
	Icon        string               `json:"icon,omitempty" yaml:"icon,omitempty"`
	Category    string               `json:"category,omitempty" yaml:"category,omitempty"`
	Launch      ManifestLaunch       `json:"launch" yaml:"launch"`
	Access      ManifestAccess       `json:"access" yaml:"access"`
	Navigation  []ManifestNavigation `json:"navigation,omitempty" yaml:"navigation,omitempty"`
	// SideNavigation false keeps the module's own navigation: the portal shows no
	// application panel for it and passes it no navigation prop. Omitted, the panel
	// shows the navigation entries, if there are any.
	SideNavigation *bool `json:"sideNavigation,omitempty" yaml:"sideNavigation,omitempty"`
	// Mobile lists the application's phone apps. Each signs in with its own public
	// Keycloak client, and the portal's access decision accepts that client's
	// tokens for this application (see docs/platform-identity.md, "Mobile apps").
	Mobile *ManifestMobile `json:"mobile,omitempty" yaml:"mobile,omitempty"`
}

// ManifestMobile holds the public Keycloak clients of an application's phone apps.
type ManifestMobile struct {
	Clients []ManifestMobileClient `json:"clients" yaml:"clients"`
}

// ManifestMobileClient is one phone app's public Keycloak client. A client
// belongs to one application: never another registered application's client.
type ManifestMobileClient struct {
	KeycloakClientID string   `json:"keycloakClientId" yaml:"keycloakClientId"`
	Platforms        []string `json:"platforms" yaml:"platforms"`
}

type ManifestOwner struct {
	Team  string `json:"team" yaml:"team"`
	Name  string `json:"name" yaml:"name"`
	Email string `json:"email" yaml:"email"`
}

type ManifestLaunch struct {
	Mode     string `json:"mode" yaml:"mode"`
	URL      string `json:"url,omitempty" yaml:"url,omitempty"`
	Route    string `json:"route,omitempty" yaml:"route,omitempty"`
	Module   string `json:"module,omitempty" yaml:"module,omitempty"`
	AppName  string `json:"appName,omitempty" yaml:"appName,omitempty"`
	EntryURL string `json:"entryUrl,omitempty" yaml:"entryUrl,omitempty"`
	// Config holds public runtime settings for a microfrontend, such as its API
	// base URL. The shell passes it to the module's lifecycles as props.config.
	// Every user who can open the application can read it: never put secrets here.
	Config map[string]string `json:"config,omitempty" yaml:"config,omitempty"`
}

// Roles are an any-of gate using this application's client ID. This maps to
// the existing system access-role model and does not assign roles to users.
type ManifestAccess struct {
	Roles []string `json:"roles" yaml:"roles"`
}

type ManifestNavigation struct {
	ID                  string   `json:"id" yaml:"id"`
	Label               string   `json:"label" yaml:"label"`
	Path                string   `json:"path" yaml:"path"`
	Icon                string   `json:"icon,omitempty" yaml:"icon,omitempty"`
	RequiredPermissions []string `json:"requiredPermissions,omitempty" yaml:"requiredPermissions,omitempty"`
	// Children makes the entry a folder in the side panel: it has entries and no path.
	Children []ManifestNavigation `json:"children,omitempty" yaml:"children,omitempty"`
}

const (
	// manifestNavigationMax counts every entry, pages and folders, at every level.
	manifestNavigationMax = 200
	// manifestFolderDepth is how deep folders nest: a top-level folder is level one.
	manifestFolderDepth = 4
)

// walkManifestNavigation visits every entry, parents before their children;
// depth is 0 for top-level entries.
func walkManifestNavigation(items []ManifestNavigation, depth int, visit func(item *ManifestNavigation, depth int) error) error {
	for index := range items {
		if err := visit(&items[index], depth); err != nil {
			return err
		}
		if err := walkManifestNavigation(items[index].Children, depth+1, visit); err != nil {
			return err
		}
	}
	return nil
}

type ManifestRequest struct {
	Document    string `json:"document" binding:"required"`
	ReviewToken string `json:"reviewToken,omitempty"`
}

var manifestID = regexp.MustCompile(`^[a-z][a-z0-9-]{1,99}$`)
var manifestRole = regexp.MustCompile(`^[a-z0-9][a-z0-9_.:-]{0,99}$`)
var manifestVersionShape = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+([-+].*)?$`)
var manifestAppName = regexp.MustCompile(`^@[a-z0-9-]+/[a-z0-9-]+$`)
var manifestMobileClientID = regexp.MustCompile(`^[a-z][a-z0-9-]{1,99}$`)

const maxManifestMobileClients = 4

var manifestMobilePlatforms = map[string]bool{"android": true, "ios": true}

// validateManifestMobile checks spec.mobile: 1–4 distinct clients, none the
// application's own interactive client or its hosted module's browser client,
// each for one or both of android and ios.
func validateManifestMobile(manifest *ApplicationManifest) error {
	mobile := manifest.Spec.Mobile
	if mobile == nil {
		return nil
	}
	if len(mobile.Clients) == 0 || len(mobile.Clients) > maxManifestMobileClients {
		return fmt.Errorf("mobile.clients requires 1–%d clients", maxManifestMobileClients)
	}
	seen := map[string]bool{}
	for index := range mobile.Clients {
		client := &mobile.Clients[index]
		id := client.KeycloakClientID
		if !manifestMobileClientID.MatchString(id) {
			return fmt.Errorf("mobile.clients keycloakClientId %q must be a lowercase Keycloak client ID", id)
		}
		if id == manifest.Metadata.ID || id == manifest.Spec.Launch.Config["keycloakClientId"] {
			return fmt.Errorf("mobile client %q must be its own public client, not the application's web or module client", id)
		}
		if seen[id] {
			return fmt.Errorf("mobile client %q is listed twice", id)
		}
		seen[id] = true
		if len(client.Platforms) == 0 {
			return fmt.Errorf("mobile client %q requires platforms: android, ios or both", id)
		}
		platforms := map[string]bool{}
		for _, platform := range client.Platforms {
			if !manifestMobilePlatforms[platform] || platforms[platform] {
				return fmt.Errorf("mobile client %q platforms must be android and/or ios, each once", id)
			}
			platforms[platform] = true
		}
		sort.Strings(client.Platforms)
	}
	return nil
}

const (
	maxManifestConfigKeys  = 32
	maxManifestConfigValue = 2048
)

var (
	manifestConfigKey    = regexp.MustCompile(`^[a-z][A-Za-z0-9]{0,63}$`)
	manifestConfigSecret = regexp.MustCompile(`(?i)secret|password|passwd|token|apikey|privatekey|credential`)
)

// validateManifestConfig checks launch.config: public, string-valued settings
// with camelCase keys. apiBaseUrl follows the same URL rules as entryUrl.
func validateManifestConfig(config map[string]string, environment string) error {
	if len(config) > maxManifestConfigKeys {
		return fmt.Errorf("launch.config is limited to %d keys", maxManifestConfigKeys)
	}
	for key, value := range config {
		if !manifestConfigKey.MatchString(key) {
			return fmt.Errorf("launch.config key %q must be camelCase letters and digits, at most 64 characters", key)
		}
		if manifestConfigSecret.MatchString(key) {
			return fmt.Errorf("launch.config key %q looks like a secret; config is readable by every user of the application", key)
		}
		if len(value) > maxManifestConfigValue || strings.ContainsAny(value, "\x00\r\n\t") {
			return fmt.Errorf("launch.config value for %q must be one line of at most %d bytes", key, maxManifestConfigValue)
		}
		// Every URL setting (apiBaseUrl, assetsBaseUrl, keycloakUrl, …): the
		// shell loads from and switches stylesheets off by these.
		if strings.HasSuffix(key, "Url") {
			if err := manifestURL(value, environment); err != nil {
				return fmt.Errorf("launch.config.%s: %w", key, err)
			}
		}
	}
	return nil
}

func parseApplicationManifest(document, environment string, modules []module.Info) (ApplicationManifest, UpsertSystemInput, error) {
	var manifest ApplicationManifest
	invalid := func(message string) (ApplicationManifest, UpsertSystemInput, error) {
		return manifest, UpsertSystemInput{}, fmt.Errorf("%w: %s", ErrInvalidInput, message)
	}
	if len(document) == 0 || len(document) > maxManifestBytes {
		return invalid("manifest must contain 1–131072 bytes")
	}
	decoder := yaml.NewDecoder(strings.NewReader(document))
	decoder.KnownFields(true)
	if err := decoder.Decode(&manifest); err != nil {
		return invalid("invalid manifest: " + err.Error())
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return invalid("provide exactly one application manifest")
	}
	if manifest.APIVersion != ManifestAPIVersion || manifest.Kind != "Application" {
		return invalid("unsupported apiVersion or kind")
	}
	if !manifestID.MatchString(manifest.Metadata.ID) || strings.TrimSpace(manifest.Metadata.Name) == "" {
		return invalid("metadata requires a lowercase ID and a display name")
	}
	if !manifestVersionShape.MatchString(manifest.Metadata.Version) || !semver.IsValid("v"+strings.TrimPrefix(manifest.Metadata.Version, "v")) {
		return invalid("metadata.version requires a full semantic version")
	}
	if environment == "" || manifest.Spec.Environment != environment {
		return invalid("manifest environment must match this deployment")
	}
	if strings.TrimSpace(manifest.Spec.Owner.Team) == "" || strings.TrimSpace(manifest.Spec.Owner.Name) == "" {
		return invalid("owner team and name are required")
	}
	address, err := mail.ParseAddress(manifest.Spec.Owner.Email)
	if err != nil || address.Address != manifest.Spec.Owner.Email {
		return invalid("owner email must be an email address")
	}
	if err := manifestURL(manifest.Spec.SupportURL, environment); err != nil {
		return invalid("supportUrl: " + err.Error())
	}
	if len(manifest.Spec.Access.Roles) == 0 || len(manifest.Spec.Access.Roles) > 50 {
		return invalid("access.roles requires 1–50 client role names")
	}
	seenRoles := map[string]bool{}
	for _, role := range manifest.Spec.Access.Roles {
		if !manifestRole.MatchString(role) || seenRoles[role] {
			return invalid("access.roles contains an invalid or duplicate role")
		}
		seenRoles[role] = true
	}
	sort.Strings(manifest.Spec.Access.Roles)
	// Portal routes moved from /portal/ to the host root; accept legacy manifests.
	manifest.Spec.Launch.Route = systemrbac.NormalizePortalPath(manifest.Spec.Launch.Route)
	_ = walkManifestNavigation(manifest.Spec.Navigation, 0, func(item *ManifestNavigation, _ int) error {
		if item.Path != "" {
			item.Path = systemrbac.NormalizePortalPath(item.Path)
		}
		return nil
	})
	if len(manifest.Spec.Launch.Config) == 0 {
		manifest.Spec.Launch.Config = nil
	}
	launch := manifest.Spec.Launch
	if launch.Config != nil && launch.Mode != "microfrontend" {
		return invalid("launch.config is only available for microfrontend launches")
	}
	if err := validateManifestConfig(launch.Config, environment); err != nil {
		return invalid(err.Error())
	}
	if err := validateManifestMobile(&manifest); err != nil {
		return invalid(err.Error())
	}
	sideNavigation := manifest.Spec.SideNavigation == nil || *manifest.Spec.SideNavigation
	launcher, sideNav, enabled := true, len(manifest.Spec.Navigation) > 0 && sideNavigation, false
	input := UpsertSystemInput{ClientID: manifest.Metadata.ID, DisplayName: strings.TrimSpace(manifest.Metadata.Name), Description: manifest.Metadata.Description,
		Icon: manifest.Spec.Icon, Category: manifest.Spec.Category, OwnerTeam: manifest.Spec.Owner.Team, OwnerName: manifest.Spec.Owner.Name, OwnerEmail: manifest.Spec.Owner.Email,
		SupportURL: manifest.Spec.SupportURL, Environment: environment, SystemType: "platform", IntegrationType: "hosted_module", ContractVersion: "1", LaunchMode: "internal",
		DisplayInLauncher: &launcher, DisplayInSideNav: &sideNav, Enabled: &enabled, LifecycleManaged: true}
	switch launch.Mode {
	case "external":
		if launch.Route != "" || launch.Module != "" || launch.EntryURL != "" || launch.AppName != "" || len(manifest.Spec.Navigation) > 0 || manifest.Spec.SideNavigation != nil {
			return invalid("external launch accepts a URL and no portal navigation or module fields")
		}
		if err := manifestURL(launch.URL, environment); err != nil {
			return invalid("launch.url: " + err.Error())
		}
		input.SystemType, input.IntegrationType, input.LaunchMode, input.LaunchURL = "external", "external", "new_tab", launch.URL
	case "internal":
		if launch.URL != "" || launch.EntryURL != "" || launch.AppName != "" || !manifestPortalPath(launch.Route) {
			return invalid("internal launch requires a portal route and a compiled module")
		}
		available := false
		for _, item := range modules {
			if item.ID == launch.Module && item.Enabled {
				available = true
			}
		}
		if !available {
			return invalid("launch.module must identify an enabled compiled backend module")
		}
		input.LaunchURL = launch.Route
	case "microfrontend":
		if launch.URL != "" || launch.Module != "" || launch.Route != "/apps/extensions/"+manifest.Metadata.ID || !manifestAppName.MatchString(launch.AppName) || strings.HasPrefix(launch.AppName, "@moh-sso/") {
			return invalid("microfrontend requires a unique scoped appName and route /apps/extensions/<metadata.id>")
		}
		if err := manifestURL(launch.EntryURL, environment); err != nil {
			return invalid("launch.entryUrl: " + err.Error())
		}
		input.LaunchURL = launch.Route
	default:
		return invalid("launch.mode must be external, internal or microfrontend")
	}
	if len(manifest.Spec.Navigation) == 0 {
		manifest.Spec.Navigation = nil
	}
	navigationError := func(message string) error { return fmt.Errorf("%w: %s", ErrInvalidInput, message) }
	entries := 0
	err = walkManifestNavigation(manifest.Spec.Navigation, 0, func(item *ManifestNavigation, depth int) error {
		if entries++; entries > manifestNavigationMax {
			return navigationError("navigation is limited to 200 entries, counting folders and their entries")
		}
		if len(item.RequiredPermissions) == 0 {
			item.RequiredPermissions = nil
		}
		if item.Children != nil {
			switch {
			case len(item.Children) == 0:
				return navigationError(fmt.Sprintf("navigation folder %q has no entries", item.ID))
			case item.Path != "":
				return navigationError(fmt.Sprintf("navigation folder %q has a path; a folder has children and no path", item.ID))
			case depth >= manifestFolderDepth:
				return navigationError("navigation folders nest at most four levels deep")
			}
			return nil
		}
		if !manifestPortalPath(item.Path) {
			return navigationError("navigation paths must be canonical portal paths")
		}
		if launch.Mode == "microfrontend" && item.Path != launch.Route && !strings.HasPrefix(item.Path, launch.Route+"/") {
			return navigationError("microfrontend navigation must remain within its application route")
		}
		return nil
	})
	if err != nil {
		return manifest, UpsertSystemInput{}, err
	}
	// The pages are kept with the panel off too, so turning it back on shows them.
	if len(manifest.Spec.Navigation) > 0 {
		raw, _ := json.Marshal(manifest.Spec.Navigation)
		input.Navigation = string(raw)
	}
	behavior := systemrbac.SeedSystem{SystemType: input.SystemType, LaunchURL: input.LaunchURL, LaunchMode: input.LaunchMode, Navigation: input.Navigation, DisplayInLauncher: &launcher, DisplayInSideNav: &sideNav}
	if err := systemrbac.ValidateSystemBehavior(behavior); err != nil {
		return invalid(err.Error())
	}
	return manifest, input, nil
}

func manifestPortalPath(value string) bool {
	return value != "" && value != "/" && value == systemrbac.NormalizePortalPath(value) && systemrbac.IsPortalPath(value) && path.Clean(value) == value && !strings.ContainsAny(value, "%?#\\\r\n\t ")
}

func manifestURL(value, environment string) error {
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || strings.ContainsAny(value, "*\\\r\n\t ") {
		return fmt.Errorf("use an absolute HTTPS URL without credentials, query or fragment")
	}
	if u.Scheme == "https" {
		return nil
	}
	if u.Scheme == "http" && (environment == "development" || environment == "test") && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1") {
		return nil
	}
	return fmt.Errorf("HTTPS is required, with loopback HTTP allowed for development and test")
}
