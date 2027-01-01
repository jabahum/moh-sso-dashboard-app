package bootstrap

import (
	"testing"

	"github.com/moh-sso-dashboard/internal/config"
)

// SMS_REQUIRE_VERIFIED_PHONE reaches the announcements module, which skips
// unverified numbers only when told to.
func TestAnnouncementSettingsCarryTheVerifiedPhoneRule(t *testing.T) {
	for _, required := range []bool{true, false} {
		cfg := &config.Config{}
		cfg.SMS.Enabled, cfg.SMS.RequireVerifiedPhone = true, required
		if got := announcementSettings(cfg).SMS.RequireVerifiedPhone; got != required {
			t.Fatalf("SMS_REQUIRE_VERIFIED_PHONE=%v reached the module as %v", required, got)
		}
	}
}
