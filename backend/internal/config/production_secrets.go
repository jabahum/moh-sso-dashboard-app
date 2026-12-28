package config

import (
	"fmt"
	"strings"
)

// publishedSecretValues are credentials that appear in this public repository:
// the development template (infra/env/dev.env.example), the local Keycloak realm
// import and common defaults. Anyone can read them, so production refuses them.
var publishedSecretValues = map[string]struct{}{
	"admin":                              {},
	"changeme":                           {},
	"dashboard-admin-secret":             {},
	"dashboard-web-secret":               {},
	"dev_uploads_only":                   {},
	"keycloak":                           {},
	"password":                           {},
	"postgres":                           {},
	"secret":                             {},
	"supersecretkey12345678901234567890": {},
}

// placeholderPrefixes mark values copied from prod.env.example without being
// replaced, such as replace-with-dwh-password.
var placeholderPrefixes = []string{"replace-with-", "replace-me", "your-"}

// validateProductionSecrets stops a production backend from starting with a
// credential that is published or still a template placeholder. Empty values
// are left to each feature's own checks. Errors name the setting, never its value.
func validateProductionSecrets(c *Config) error {
	if !c.IsProduction() {
		return nil
	}
	secrets := []struct{ name, value string }{
		{"DB_PASSWORD", c.DBPassword},
		{"OBSERVATORY_DB_PASSWORD", c.ObservatoryDBPassword},
		{"REDIS_PASSWORD", c.RedisPassword},
		{"REMOTE_DB_PASSWORD", c.RemoteDBPassword},
		{"DWH_PASSWORD", c.DWHPassword},
		{"DQA_DB_PASSWORD", c.DQADBPassword},
		{"KEYCLOAK_ADMIN_CLIENT_SECRET", c.KeycloakAdminClientSecret},
		{"KEYCLOAK_WEB_CLIENT_SECRET", c.KeycloakWebClientSecret},
		{"PLATFORM_AUTH_CLIENT_SECRET", c.PlatformAuthClientSecret},
		{"PLATFORM_EVENT_SIGNING_KEY", c.PlatformEventSigningKey},
		{"HEALTH_BI_KEYCLOAK_CLIENT_SECRET", c.HealthBIKeycloakClientSecret},
		{"S3_SECRET_ACCESS_KEY", c.S3SecretAccessKey},
		{"MINIO_SECRET_ACCESS_KEY", c.MinioSecretAccessKey},
		{"SMTP_PASSWORD", c.SMTP.Password},
		{"SMTP_PASSWORD_GM", c.SMTPGM.Password},
		{"AFRICASTALKING_API_KEY", c.SMS.AfricasTalkingAPIKey},
	}
	for _, secret := range secrets {
		value := strings.ToLower(strings.TrimSpace(secret.value))
		if value == "" {
			continue
		}
		if _, published := publishedSecretValues[value]; published {
			return fmt.Errorf("%s uses a development or default value; set a private credential for production", secret.name)
		}
		for _, prefix := range placeholderPrefixes {
			if strings.HasPrefix(value, prefix) {
				return fmt.Errorf("%s is still the template placeholder; set the real credential", secret.name)
			}
		}
	}
	return nil
}
