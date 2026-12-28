package keycloak

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnboardingProfilesAndEnvironmentIsolation(t *testing.T) {
	spec := OnboardingSpec{Version: 1, ClientID: "timesheets", Name: "Timesheets", Owner: "Workforce team", SupportEmail: "support@example.org", Profile: "public-web", Environment: "production", RootURL: "https://app.example.org", RedirectURIs: []string{"https://app.example.org/callback"}, LogoutURIs: []string{"https://app.example.org/login"}, WebOrigins: []string{"https://app.example.org"}}
	client, err := BuildOnboardingClient(spec, "production")
	if err != nil {
		t.Fatal(err)
	}
	if client.Enabled || !client.PublicClient || !client.StandardFlow || client.ServiceAccounts || client.DirectAccess || client.ImplicitFlow || client.Attributes["pkce.code.challenge.method"] != "S256" {
		t.Fatal("unsafe public profile")
	}
	if len(client.ProtocolMappers) != 3 || strings.Join(client.DefaultClientScopes, ",") != "profile,email" {
		t.Fatal("missing identity claims")
	}
	if _, err := BuildOnboardingClient(spec, "staging"); err == nil {
		t.Fatal("cross-environment import accepted without review")
	}
	for _, bad := range []string{"https://app.example.org/*", "https://user:password@app.example.org/callback", "http://app.example.org/callback", "https://app.example.org/callback#fragment"} {
		candidate := spec
		candidate.RedirectURIs = []string{bad}
		if _, err := BuildOnboardingClient(candidate, "production"); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	spec.Profile = "confidential-web"
	client, err = BuildOnboardingClient(spec, "production")
	if err != nil || client.PublicClient || !client.StandardFlow {
		t.Fatal("invalid confidential profile")
	}
	spec.Profile = "service"
	spec.RootURL = ""
	spec.RedirectURIs = nil
	spec.LogoutURIs = nil
	spec.WebOrigins = nil
	client, err = BuildOnboardingClient(spec, "production")
	if err != nil || client.PublicClient || client.StandardFlow || !client.ServiceAccounts || len(client.DefaultClientScopes) > 0 {
		t.Fatalf("invalid service profile: %v", err)
	}
	spec.Launcher = true
	if _, err = BuildOnboardingClient(spec, "production"); err == nil {
		t.Fatal("service launcher accepted")
	}
}

func TestOnboardingBackchannelLogoutURL(t *testing.T) {
	spec := OnboardingSpec{Version: 1, ClientID: "clims", Name: "CLIMS", Owner: "CLIMS team", SupportEmail: "support@example.org", Profile: "confidential-web", Environment: "production", RootURL: "https://app.example.org", RedirectURIs: []string{"https://app.example.org/callback"}, LogoutURIs: []string{"https://app.example.org/login"}, WebOrigins: []string{"https://app.example.org"}}
	client, err := BuildOnboardingClient(spec, "production")
	if err != nil {
		t.Fatal(err)
	}
	if _, set := client.Attributes[BackchannelLogoutURLAttribute]; set {
		t.Fatal("back-channel logout set without a URL")
	}
	spec.BackchannelLogoutURL = "https://app.example.org/api/v1/auth/sso/backchannel-logout"
	client, err = BuildOnboardingClient(spec, "production")
	if err != nil {
		t.Fatal(err)
	}
	if client.Attributes[BackchannelLogoutURLAttribute] != spec.BackchannelLogoutURL ||
		client.Attributes[BackchannelLogoutSessionRequiredAttribute] != "true" ||
		client.Attributes[BackchannelLogoutRevokeOfflineAttribute] != "false" {
		t.Fatalf("back-channel logout attributes = %v", client.Attributes)
	}
	for _, bad := range []string{"http://app.example.org/logout", "https://app.example.org/*", "https://app.example.org/logout#x", "/relative"} {
		candidate := spec
		candidate.BackchannelLogoutURL = bad
		if _, err := BuildOnboardingClient(candidate, "production"); err == nil {
			t.Fatalf("accepted back-channel logout URL %s", bad)
		}
	}
	service := OnboardingSpec{Version: 1, ClientID: "sync", Name: "Sync", Owner: "Team", SupportEmail: "support@example.org", Profile: "service", Environment: "production", BackchannelLogoutURL: spec.BackchannelLogoutURL}
	if _, err := BuildOnboardingClient(service, "production"); err == nil {
		t.Fatal("service client accepted a back-channel logout URL")
	}
}

func TestValidateIdentityEnvironmentRealmOverride(t *testing.T) {
	for _, tc := range []struct {
		name, environment, realm, override string
		ok                                 bool
	}{
		{"default production realm", "production", "moh-realm", "", true},
		{"default realm mismatch", "production", "MoH", "", false},
		{"production realm override", "production", "MoH", "MoH", true},
		{"override is trimmed", "production", "MoH", " MoH ", true},
		{"override must match configured realm", "production", "moh-realm", "MoH", false},
		{"override cannot claim another environment's realm", "production", "moh-dev", "moh-dev", false},
		{"dev cannot claim the production realm", "development", "moh-realm", "moh-realm", false},
		{"unknown environment", "qa", "MoH", "MoH", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateIdentityEnvironment(tc.environment, tc.realm, tc.override)
			if (err == nil) != tc.ok {
				t.Fatalf("ValidateIdentityEnvironment(%q, %q, %q) = %v, want ok=%v", tc.environment, tc.realm, tc.override, err, tc.ok)
			}
		})
	}
}

func TestPartnersPortalOnboardingDrafts(t *testing.T) {
	for _, environment := range []string{"production", "development"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "infra", "applications", "partners-portal", "onboarding-draft."+environment+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var spec OnboardingSpec
		if err := json.Unmarshal(raw, &spec); err != nil {
			t.Fatal(err)
		}
		client, err := BuildOnboardingClient(spec, environment)
		if err != nil {
			t.Fatalf("%s onboarding draft is invalid: %v", environment, err)
		}
		if client.ClientID != "partners" || !client.PublicClient || client.Attributes["pkce.code.challenge.method"] != "S256" {
			t.Fatalf("%s draft should create the public partners client: %+v", environment, client)
		}
	}
}

// A local development stack may keep a realm named like production's, but only
// when every Keycloak URL is on this machine.
func TestValidateIdentityEnvironmentLocalDevelopmentRealm(t *testing.T) {
	for _, tc := range []struct {
		name, environment, realm, override string
		urls                               []string
		ok                                 bool
	}{
		{"local keycloak", "development", "moh-realm", "moh-realm", []string{"https://localhost:8443", "https://keycloak:8443"}, true},
		{"loopback address", "development", "moh-realm", "moh-realm", []string{"http://127.0.0.1:8081"}, true},
		{"real keycloak", "development", "moh-realm", "moh-realm", []string{"https://auth.health.go.ug"}, false},
		{"one url is remote", "development", "moh-realm", "moh-realm", []string{"https://localhost:8443", "https://auth.health.go.ug"}, false},
		{"no urls", "development", "moh-realm", "moh-realm", nil, false},
		{"override still required", "development", "moh-realm", "", []string{"https://localhost:8443"}, false},
		{"override must match the realm", "development", "moh-realm", "moh-staging", []string{"https://localhost:8443"}, false},
		{"only development", "staging", "moh-realm", "moh-realm", []string{"https://localhost:8443"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateIdentityEnvironment(tc.environment, tc.realm, tc.override, tc.urls...)
			if (err == nil) != tc.ok {
				t.Fatalf("ValidateIdentityEnvironment(%q, %q, %q, %v) = %v, want ok=%v", tc.environment, tc.realm, tc.override, tc.urls, err, tc.ok)
			}
		})
	}
}
