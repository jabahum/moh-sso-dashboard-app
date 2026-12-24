package authz

import "testing"

func TestNewContextNormalizesRolesAndAssignsAdminPermissions(t *testing.T) {
	ctx := NewContext("user-1", []string{" Admin ", "admin", "USER"}, nil)

	if !ctx.IsAdmin {
		t.Fatal("expected admin role to set IsAdmin")
	}
	if !ctx.IsUser {
		t.Fatal("expected user role to set IsUser")
	}
	if !ctx.HasPermission(PermissionUsersWrite) {
		t.Fatal("expected admin to have users:write permission")
	}
	if len(ctx.RealmRoles) != 2 {
		t.Fatalf("expected duplicate roles to be removed, got %v", ctx.RealmRoles)
	}
}

func TestUserRoleGetsConfiguredPortalBaseline(t *testing.T) {
	ctx := NewContext("user-1", []string{RoleUser}, nil)

	if !ctx.HasPermission(PermissionPortalAccess) {
		t.Fatal("expected user to have portal access")
	}
	if ctx.HasPermission(PermissionDocumentsWrite) {
		t.Fatal("did not expect user to have documents:write permission")
	}
	for _, system := range []string{SystemDashboardWeb, SystemDataStatistics, SystemSettings} {
		if !ctx.HasSystem(system) {
			t.Fatalf("expected user realm role to have default access to %s", system)
		}
	}
	for _, permission := range []Permission{
		PermissionDataQualityRead,
		PermissionDocumentsRead,
		PermissionSurveillanceRead,
		PermissionReportBrowserRead,
		PermissionIssueTrackerRead,
		PermissionReportSchedulerCreate,
	} {
		if !ctx.HasPermission(permission) {
			t.Fatalf("expected user realm role to have %s", permission)
		}
	}
	if ctx.HasSystem("utilities") {
		t.Fatal("the removed Utilities system must not be accessible")
	}
}

func TestSpecializedRolesGetScopedPermissions(t *testing.T) {
	ctx := NewContext("user-1", []string{RoleSurveillanceImporter}, nil)

	if !ctx.HasPermission(PermissionSurveillanceImport) {
		t.Fatal("expected surveillance importer to have import permission")
	}
	if ctx.HasPermission(PermissionSurveillanceManageLocations) {
		t.Fatal("did not expect surveillance importer to manage locations")
	}
}

func TestDashboardWebAccessGetsPortalPermissions(t *testing.T) {
	ctx := NewContext("user-1", []string{RoleUser}, map[string][]string{
		SystemDashboardWeb: {DashboardWebAccess},
	})

	if !ctx.HasPermission(PermissionPortalAccess) {
		t.Fatal("expected dashboard web access to grant portal access")
	}
	if !ctx.HasSystem(SystemDashboardWeb) {
		t.Fatal("expected dashboard web to be accessible")
	}
}

func TestRemovedOutbreakManagementRolesGrantNothing(t *testing.T) {
	// Outbreak Management was removed (migration 000075): a token that still carries its roles
	// gets no permissions and no system from them.
	ctx := NewContext("user-1", nil, map[string][]string{
		"outbreak-management": {"outbreak-management_access", "super_admin", "surveillance_officer"},
	})

	if len(ctx.Permissions) != 0 {
		t.Fatalf("expected no permissions from removed Outbreak Management roles, got %v", ctx.Permissions)
	}
	if ctx.HasSystem("outbreak-management") {
		t.Fatal("did not expect the removed Outbreak Management system to be accessible")
	}
}

func TestDataStatisticsAccessGetsReportBrowserPermission(t *testing.T) {
	ctx := NewContext("user-1", []string{RoleUser}, map[string][]string{
		SystemDataStatistics: {DataStatisticsAccess},
	})

	if !ctx.HasPermission(PermissionReportBrowserRead) {
		t.Fatal("expected Data & Statistics access to grant report browser read")
	}
	if !ctx.HasSystem(SystemDataStatistics) {
		t.Fatal("expected Data & Statistics to be accessible")
	}
}

func TestDataStatisticsSurveillanceRolesGrantScopedSurveillanceAccess(t *testing.T) {
	ctx := NewContext("user-1", nil, map[string][]string{
		SystemDataStatistics: {DataStatisticsAccess, SurveillanceManager},
	})

	for _, permission := range []Permission{
		PermissionSurveillanceRead,
		PermissionSurveillanceImport,
		PermissionSurveillanceManageLocations,
		PermissionSurveillanceManageAlerts,
	} {
		if !ctx.HasPermission(permission) {
			t.Fatalf("expected Data & Statistics surveillance manager to have %s", permission)
		}
	}
	if !ctx.HasSystem(SystemDataStatistics) {
		t.Fatal("expected Data & Statistics system access")
	}
}

func TestDashboardRoleDoesNotExposeOtherSystems(t *testing.T) {
	ctx := NewContext("user-1", []string{RoleUser}, map[string][]string{
		SystemDashboardWeb: {DashboardWebUser},
	})

	if !ctx.HasSystem(SystemDashboardWeb) {
		t.Fatal("expected dashboard web to be accessible")
	}
}

func TestSystemClientRolesExposeEachSystemDifferently(t *testing.T) {
	ctx := NewContext("user-1", []string{RoleUser}, map[string][]string{
		SystemDashboardWeb:   {DashboardWebManager},
		SystemDataStatistics: {ReportBrowserAnalyst, SurveillanceOfficer},
	})

	for _, system := range []string{SystemDashboardWeb, SystemDataStatistics} {
		if !ctx.HasSystem(system) {
			t.Fatalf("expected %s to be accessible", system)
		}
	}
	if !ctx.HasPermission(PermissionSurveillanceImport) {
		t.Fatal("expected surveillance officer to have surveillance import")
	}
	if !ctx.HasPermission(PermissionReportBrowserRead) {
		t.Fatal("expected report analyst to have report browser read")
	}
	if ctx.HasPermission(PermissionRBACWrite) {
		t.Fatal("did not expect manager/analyst/scoped system roles to grant RBAC write")
	}
}
