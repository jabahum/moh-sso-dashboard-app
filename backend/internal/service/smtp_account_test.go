package service

import (
	"testing"
	"time"

	"github.com/moh-sso-dashboard/internal/config"
)

func smtpTestConfig() *config.Config {
	cfg := &config.Config{}
	cfg.SMTP.Host = "smtp.example.org"
	cfg.SMTP.Port = 25
	cfg.SMTP.Username = "relay"
	cfg.SMTP.FromEmail = "noreply@moh.go.ug"
	cfg.SMTP.FromName = "MOH Integrated Health Portal"
	cfg.SMTP.ConnectTimeout = 10 * time.Second
	cfg.SMTP.SendTimeout = 15 * time.Second
	return cfg
}

func TestPlatformSMTPAccountUsesPrimaryWithoutGmail(t *testing.T) {
	account := PlatformSMTPAccount(smtpTestConfig())
	if account.Name != "primary" || account.Host != "smtp.example.org" || account.Port != 25 || account.FromEmail != "noreply@moh.go.ug" {
		t.Fatalf("account = %+v, want the primary SMTP settings", account)
	}
}

// With SMTP_HOST_GM set, platform email goes through the Gmail account and
// sends from its address, keeping the portal's display name.
func TestPlatformSMTPAccountPrefersGmail(t *testing.T) {
	cfg := smtpTestConfig()
	cfg.SMTPGM.Host = " smtp.gmail.com "
	cfg.SMTPGM.Username = "portal@gmail.com"
	cfg.SMTPGM.Password = "app-password"
	cfg.SMTPGM.FromName = "MOH Issue Tracker"

	account := PlatformSMTPAccount(cfg)
	want := SMTPAccount{
		Name:           "gmail",
		Host:           "smtp.gmail.com",
		Port:           587,
		Username:       "portal@gmail.com",
		Password:       "app-password",
		FromEmail:      "portal@gmail.com",
		FromName:       "MOH Integrated Health Portal",
		ConnectTimeout: 10 * time.Second,
		SendTimeout:    15 * time.Second,
	}
	if account != want {
		t.Fatalf("account = %+v\nwant      %+v", account, want)
	}

	cfg.SMTPGM.Port = 2525
	cfg.SMTPGM.FromEmail = "alerts@health.go.ug"
	cfg.SMTPGM.ConnectTimeout = 3 * time.Second
	account = PlatformSMTPAccount(cfg)
	if account.Port != 2525 || account.FromEmail != "alerts@health.go.ug" || account.ConnectTimeout != 3*time.Second {
		t.Fatalf("explicit Gmail settings not used: %+v", account)
	}
}
