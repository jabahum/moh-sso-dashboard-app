package model

import (
	"fmt"
	"strings"
)

// Audience prefixes. A notification's audience says who it is for; a person's
// feed lists the notifications whose audience matches them.
const (
	audienceUserPrefix       = "user:"
	audienceRolePrefix       = "role:"
	audiencePermissionPrefix = "permission:"
)

// UserAudience is the audience for one person, by their user ID.
func UserAudience(userID string) string { return audienceUserPrefix + strings.TrimSpace(userID) }

// RoleAudience is the audience for everyone holding a realm role.
func RoleAudience(role string) string { return audienceRolePrefix + strings.TrimSpace(role) }

// PermissionAudience is the audience for everyone holding a permission.
func PermissionAudience(permission string) string {
	return audiencePermissionPrefix + strings.TrimSpace(permission)
}

// NormalizeAudience checks an audience and trims it. It accepts user:, role:
// and permission: followed by a value.
func NormalizeAudience(audience string) (string, error) {
	audience = strings.TrimSpace(audience)
	for _, prefix := range []string{audienceUserPrefix, audienceRolePrefix, audiencePermissionPrefix} {
		if value, ok := strings.CutPrefix(audience, prefix); ok {
			value = strings.TrimSpace(value)
			if value == "" || strings.ContainsAny(value, " \t\n") {
				break
			}
			return prefix + value, nil
		}
	}
	return "", fmt.Errorf("audience must be user:<id>, role:<role> or permission:<permission>, got %q", audience)
}

// NotificationViewer is the person reading their feed: their user ID and every
// audience that matches them.
type NotificationViewer struct {
	UserID    string
	Audiences []string
}

// AddressToPermission sends an admin notification to the people who hold
// permission instead of every admin. Admins hold every permission, so they
// still see it. A notification that already names an audience, or targets a
// role other than admin, is left alone.
func (n *Notification) AddressToPermission(permission string) {
	if n == nil || strings.TrimSpace(n.Audience) != "" {
		return
	}
	if role := strings.TrimSpace(n.TargetRole); role != "" && role != "admin" {
		return
	}
	n.Audience = PermissionAudience(permission)
}
