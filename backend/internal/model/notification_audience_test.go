package model

import "testing"

func TestAddressToPermissionNarrowsOnlyAdminNotifications(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   Notification
		want string
	}{
		{"default admin", Notification{}, "permission:documents:process"},
		{"admin", Notification{TargetRole: "admin"}, "permission:documents:process"},
		{"another role", Notification{TargetRole: "auditor"}, ""},
		{"already addressed", Notification{TargetRole: "admin", Audience: "user:u-1"}, "user:u-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := tc.in
			n.AddressToPermission("documents:process")
			if n.Audience != tc.want {
				t.Fatalf("audience %q, want %q", n.Audience, tc.want)
			}
		})
	}
}
