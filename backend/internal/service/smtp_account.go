package service

import (
	"strings"
	"time"

	"github.com/moh-sso-dashboard/internal/config"
)

// SMTPAccount is the SMTP server and sender the platform sends email with.
type SMTPAccount struct {
	// Name is "gmail" for the SMTP_*_GM account and "primary" for SMTP_*.
	Name           string
	Host           string
	Port           int
	Username       string
	Password       string
	FromEmail      string
	FromName       string
	ConnectTimeout time.Duration
	SendTimeout    time.Duration
}

// PlatformSMTPAccount picks the account for platform email (the outbox,
// notifications and the admin send endpoint). When SMTP_HOST_GM is set, all
// platform email goes through the Gmail (SMTP_*_GM) account; otherwise it uses
// the primary SMTP_* settings.
//
// With the Gmail account the sender address is SMTP_FROM_EMAIL_GM (falling
// back to SMTP_USERNAME_GM), because Gmail only sends from the account it
// authenticates as, while the display name stays SMTP_FROM_NAME so recipients
// still see the portal's name. Unset Gmail ports and timeouts fall back to
// 587 and the primary timeouts.
func PlatformSMTPAccount(cfg *config.Config) SMTPAccount {
	primary := SMTPAccount{
		Name:           "primary",
		Host:           strings.TrimSpace(cfg.SMTP.Host),
		Port:           cfg.SMTP.Port,
		Username:       strings.TrimSpace(cfg.SMTP.Username),
		Password:       cfg.SMTP.Password,
		FromEmail:      strings.TrimSpace(cfg.SMTP.FromEmail),
		FromName:       strings.TrimSpace(cfg.SMTP.FromName),
		ConnectTimeout: cfg.SMTP.ConnectTimeout,
		SendTimeout:    cfg.SMTP.SendTimeout,
	}
	gm := cfg.SMTPGM
	if strings.TrimSpace(gm.Host) == "" {
		return primary
	}

	account := SMTPAccount{
		Name:           "gmail",
		Host:           strings.TrimSpace(gm.Host),
		Port:           gm.Port,
		Username:       strings.TrimSpace(gm.Username),
		Password:       gm.Password,
		FromEmail:      firstNonEmpty(gm.FromEmail, gm.Username, primary.FromEmail),
		FromName:       firstNonEmpty(primary.FromName, gm.FromName),
		ConnectTimeout: gm.ConnectTimeout,
		SendTimeout:    gm.SendTimeout,
	}
	if account.Port <= 0 {
		account.Port = 587
	}
	if account.ConnectTimeout <= 0 {
		account.ConnectTimeout = primary.ConnectTimeout
	}
	if account.SendTimeout <= 0 {
		account.SendTimeout = primary.SendTimeout
	}
	return account
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
