package config

import (
	"strings"
	"testing"
)

func TestProductionRefusesPublishedAndPlaceholderSecrets(t *testing.T) {
	cases := map[string]func(*Config){
		"DB_PASSWORD":                  func(c *Config) { c.DBPassword = "postgres" },
		"KEYCLOAK_ADMIN_CLIENT_SECRET": func(c *Config) { c.KeycloakAdminClientSecret = "dashboard-admin-secret" },
		"KEYCLOAK_WEB_CLIENT_SECRET":   func(c *Config) { c.KeycloakWebClientSecret = " Dashboard-Web-Secret " },
		"REMOTE_DB_PASSWORD":           func(c *Config) { c.RemoteDBPassword = "dev_uploads_only" },
		"DWH_PASSWORD":                 func(c *Config) { c.DWHPassword = "replace-with-dwh-password" },
		"SMTP_PASSWORD_GM":             func(c *Config) { c.SMTPGM.Password = "your-gmail-app-password" },
		"AFRICASTALKING_API_KEY":       func(c *Config) { c.SMS.AfricasTalkingAPIKey = "changeme" },
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			c := &Config{Environment: "production"}
			set(c)
			err := validateProductionSecrets(c)
			if err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("expected %s to be refused, got %v", name, err)
			}
			for _, leaked := range []string{"postgres", "dashboard", "dev_uploads", "replace-with-dwh", "gmail-app", "changeme"} {
				if strings.Contains(strings.ToLower(err.Error()), leaked) {
					t.Fatalf("error must not repeat the value: %v", err)
				}
			}
		})
	}
}

func TestProductionSecretCheckAllowsPrivateValuesAndOtherEnvironments(t *testing.T) {
	private := &Config{Environment: "production", DBPassword: "k3J9-private-Value", KeycloakAdminClientSecret: "f1e2d3c4b5a6"}
	if err := validateProductionSecrets(private); err != nil {
		t.Fatal(err)
	}
	development := &Config{Environment: "development", DBPassword: "postgres", KeycloakAdminClientSecret: "dashboard-admin-secret"}
	if err := validateProductionSecrets(development); err != nil {
		t.Fatalf("development keeps its local credentials: %v", err)
	}
	if err := validateProductionSecrets(&Config{Environment: "production"}); err != nil {
		t.Fatalf("empty values are left to feature checks: %v", err)
	}
}
