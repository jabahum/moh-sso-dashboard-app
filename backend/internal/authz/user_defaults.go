package authz

// The portal's access tiers. Every human user has the standard baseline; a manager or an
// administrator has that baseline plus their tier. The seed's realm-role mappings and its
// three platform groups (system_rbac.PlatformGroups) are built from these functions, and
// tests keep the YAML seed in step with them.

// DefaultUserClientRoles is the standard user's client-role baseline. Explicit
// grants and administrator/manager mappings are managed separately.
func DefaultUserClientRoles() map[string][]string {
	return map[string][]string{
		SystemDashboardWeb: {DashboardWebAccess, DashboardWebUser},
		SystemDataStatistics: {
			ReportSchedulerAccess, ReportBrowserViewer, DataStatisticsAccess,
			IssueTrackerViewer, DocumentViewer,
		},
		SystemSettings: {SettingsAccess},
	}
}

// DefaultManagerClientRoles is what the manager tier adds to the standard baseline. It
// leaves out roles the baseline already gives (dashboard-web_access,
// data-statistics_access, settings_access).
func DefaultManagerClientRoles() map[string][]string {
	return map[string][]string{
		SystemDashboardWeb: {DashboardWebManager},
		SystemDataStatistics: {
			ReportBrowserManager, SurveillanceManager, IssueTrackerManager, DocumentManager,
		},
	}
}

// DefaultAdminClientRoles is the administrator tier's client roles. The admin realm role
// already grants every permission; these roles make the same access visible to client
// applications that read roles from the token.
func DefaultAdminClientRoles() map[string][]string {
	return map[string][]string{
		SystemDashboardWeb: {DashboardWebAccess, DashboardWebAdmin},
		SystemDataStatistics: {
			DataStatisticsAccess, ReportBrowserAdmin, ReportBrowserManager,
			SurveillanceManager, IssueTrackerManager, DocumentManager,
		},
		SystemSettings: {SettingsAccess},
	}
}
