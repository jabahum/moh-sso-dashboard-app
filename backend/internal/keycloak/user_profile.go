package keycloak

import (
	"strings"

	"github.com/moh-sso-dashboard/internal/model"
)

// User attributes holding a person's contact and work details. The realm's
// user profile keeps unmanaged attributes editable by administrators
// (unmanagedAttributePolicy ADMIN_EDIT), so these need no realm change.
const (
	AttributePhoneNumber  = "phone_number"
	AttributeJobTitle     = "job_title"
	AttributeOrganisation = "organisation"
)

// ProfileFromAttributes reads the details stored by SetProfileAttributes.
func ProfileFromAttributes(attributes map[string][]string) (phone, jobTitle, organisation string) {
	first := func(key string) string {
		if values := attributes[key]; len(values) > 0 {
			return strings.TrimSpace(values[0])
		}
		return ""
	}
	return first(AttributePhoneNumber), first(AttributeJobTitle), first(AttributeOrganisation)
}

// SetProfileAttributes writes the user's details into attributes, removing
// any that are empty, and returns the (possibly new) map. Other attributes
// are kept as they are.
func SetProfileAttributes(attributes map[string][]string, user *model.User) map[string][]string {
	out := make(map[string][]string, len(attributes)+3)
	for key, values := range attributes {
		out[key] = values
	}
	for key, value := range map[string]string{
		AttributePhoneNumber:  user.PhoneNumber,
		AttributeJobTitle:     user.JobTitle,
		AttributeOrganisation: user.Organisation,
	} {
		if value = strings.TrimSpace(value); value == "" {
			delete(out, key)
		} else {
			out[key] = []string{value}
		}
	}
	return out
}
