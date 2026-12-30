package users

import (
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/moh-sso-dashboard/internal/http/apierror"
	sharedservice "github.com/moh-sso-dashboard/internal/service"
)

// maxProfileText bounds the free-text work details.
const maxProfileText = 100

// defaultPhoneCountryCode applies when SMS configuration is not available.
const defaultPhoneCountryCode = "+256"

func invalidProfile(message string) error {
	return apierror.New(http.StatusBadRequest, "VALIDATION_FAILED", message)
}

func (s *Service) phoneCountryCode() string {
	if s != nil && s.cfg != nil && strings.TrimSpace(s.cfg.SMS.DefaultCountryCode) != "" {
		return s.cfg.SMS.DefaultCountryCode
	}
	return defaultPhoneCountryCode
}

// normalizePhone returns the number in international form (+256…), or "" for
// an empty value. Same rules as SMS delivery.
func (s *Service) normalizePhone(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	// Only digits and the usual separators: the SMS normaliser drops anything
	// else, which would turn a mistyped number into a different valid one.
	for i, r := range value {
		if !unicode.IsDigit(r) && !strings.ContainsRune(" -().", r) && (r != '+' || i != 0) {
			return "", invalidProfile("Phone number may contain only digits, spaces, dashes, brackets and a leading +")
		}
	}
	phone, err := sharedservice.NormalizePhoneNumber(value, s.phoneCountryCode())
	if err != nil {
		return "", invalidProfile("Phone number is not valid: " + err.Error())
	}
	return phone, nil
}

// normalizeProfileText trims a job title or organisation and rejects control
// characters and overlong values.
func normalizeProfileText(label, value string) (string, error) {
	value = strings.Join(strings.Fields(value), " ")
	if utf8.RuneCountInString(value) > maxProfileText {
		return "", invalidProfile(label + " must be at most 100 characters")
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", invalidProfile(label + " contains characters that are not allowed")
		}
	}
	return value, nil
}

// profileInput is the contact and work details as sent by a client. A nil
// field on update keeps the current value; an empty string clears it.
type profileInput struct {
	PhoneNumber  *string
	JobTitle     *string
	Organisation *string
}

// applyProfile validates the input and writes the resulting values onto user,
// starting from whatever user already holds.
func (s *Service) applyProfile(user profileTarget, in profileInput) error {
	if in.PhoneNumber != nil {
		phone, err := s.normalizePhone(*in.PhoneNumber)
		if err != nil {
			return err
		}
		*user.phone = phone
	}
	if in.JobTitle != nil {
		title, err := normalizeProfileText("Job title", *in.JobTitle)
		if err != nil {
			return err
		}
		*user.jobTitle = title
	}
	if in.Organisation != nil {
		org, err := normalizeProfileText("Organisation", *in.Organisation)
		if err != nil {
			return err
		}
		*user.organisation = org
	}
	return nil
}

type profileTarget struct {
	phone, jobTitle, organisation *string
}
