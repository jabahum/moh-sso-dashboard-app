// The first extensions for the shell and Users slots, in the staged portal:
// Report Scheduler's account link and quick action, Audit's "Recent activity"
// user action and Issue Tracker's "Issues assigned to me" header action. Each appears only to users with its permissions, loads nothing for
// anyone else, and navigates through the portal.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

const dataStatistics = {
  clientId: "data-statistics",
  displayName: "Data & Statistics",
  launchUrl: "/apps/dwh/report-scheduler",
  systemType: "platform",
  displayInLauncher: true,
  displayInSideNav: false,
  roles: [],
};

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "extensions-admin",
  firstName: "Extensions",
  email: "extensions@example.invalid",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "systems:launch"],
  systems: [],
  accessibleSystems: [],
};
const other = {
  ...admin,
  id: "00000000-0000-0000-0000-000000000002",
  username: "other-user",
  email: "other@example.invalid",
};

const withAccess = (permissions, systems = []) => ({
  ...admin,
  permissions: [...admin.permissions, ...permissions],
  systems,
  accessibleSystems: systems.includes("data-statistics") ? [dataStatistics] : [],
});

const auditEvents = [
  {
    id: "e1",
    createdAt: "2026-12-03T07:15:00Z",
    action: "auth.login",
    username: "other-user",
    userId: other.id,
    metadata: { ip: "10.0.0.5", success: true },
  },
  {
    id: "e2",
    createdAt: "2026-12-02T16:40:00Z",
    action: "auth.login",
    username: "other-user",
    userId: other.id,
    metadata: { ip: "10.0.0.9", success: false },
  },
];

const assignedIssues = (email) => [
  { issue_id: 1, issue_code: "ISS-1", status: "Open", assigned_to: email },
  { issue_id: 2, issue_code: "ISS-2", status: "In progress", assigned_to: email.toUpperCase() },
  // Done, so not counted.
  { issue_id: 3, issue_code: "ISS-3", status: "Resolved", assigned_to: email },
  // Someone else's, in case the API returns it anyway.
  { issue_id: 4, issue_code: "ISS-4", status: "Open", assigned_to: "someone@example.invalid" },
];

/** Serves the portal API and turns extension slots on. Records audit and issue requests. */
async function fixture(page, user) {
  const errors = [];
  const auditRequests = [];
  const issueRequests = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const url = new URL(route.request().url());
    const path = url.pathname;
    if (path.endsWith("/issues")) {
      issueRequests.push(Object.fromEntries(url.searchParams));
      await route.fulfill({ json: { success: true, data: assignedIssues(user.email) } });
      return;
    }
    if (path.endsWith("/admin/audit-logs")) {
      auditRequests.push(Object.fromEntries(url.searchParams));
      await route.fulfill({
        json: {
          success: true,
          data: { items: auditEvents, has_more: false, next_cursor: {} },
        },
      });
      return;
    }
    const data = path.endsWith("/auth/me")
      ? { user }
      : path.endsWith("/users/directory")
        ? directoryPage([user, other], new URL(route.request().url()))
        : path.endsWith("/users")
          ? [user, other]
          : path.includes("unread")
            ? { count: 0 }
            : [];
    await route.fulfill({ json: { success: true, data } });
  });
  await page.route("**/config.js", async (route) => {
    const response = await route.fetch();
    const body = await response.text();
    await route.fulfill({
      response,
      body: `${body}\nObject.assign(window.__APP_CONFIG__, { dashboardExtensions: true });`,
    });
  });
  return { errors, auditRequests, issueRequests };
}

const openAccount = async (page, user) => {
  await page.getByRole("button", { name: `Signed in as ${user.username}` }).click();
  await expect(page.getByRole("region", { name: "Your account" })).toBeVisible();
};

test.describe("Report Scheduler", () => {
  test("a user who can read schedules gets a link to them in the account panel", async ({
    page,
  }) => {
    const user = withAccess(["report_scheduler:read"], ["data-statistics"]);
    const { errors } = await fixture(page, user);
    await page.goto("/admin/home");
    await openAccount(page, user);
    const link = page
      .getByRole("region", { name: "More links" })
      .getByRole("button", { name: "My scheduled reports" });
    await expect(link).toBeVisible();
    // Read access alone does not offer to create a schedule.
    await expect(page.getByRole("button", { name: "Schedule a report" })).toHaveCount(0);

    await link.click();
    await expect(page).toHaveURL(/\/apps\/dwh\/report-scheduler$/);
    await expect(page.getByRole("region", { name: "Your account" })).toHaveCount(0);
    expect(errors).toEqual([]);
  });

  test("a user who can create schedules gets a quick action on the Admin Overview", async ({
    page,
  }) => {
    const user = withAccess(
      ["report_scheduler:read", "report_scheduler:create"],
      ["data-statistics"],
    );
    const { errors } = await fixture(page, user);
    await page.goto("/admin/home");
    const action = page
      .getByRole("region", { name: "More quick actions" })
      .getByRole("button", { name: "Schedule a report" });
    await expect(action).toBeVisible();
    await expect(page.getByRole("heading", { name: "Quick actions" })).toBeVisible();
    await action.click();
    await expect(page).toHaveURL(/\/apps\/dwh\/report-scheduler$/);
    expect(errors).toEqual([]);
  });

  test("without Data & Statistics, neither shortcut appears", async ({ page }) => {
    const user = withAccess(["report_scheduler:read", "report_scheduler:create"]);
    const { errors } = await fixture(page, user);
    await page.goto("/admin/home");
    await page.waitForLoadState("networkidle");
    await expect(page.getByRole("button", { name: "Schedule a report" })).toHaveCount(0);
    await openAccount(page, user);
    await expect(page.getByRole("button", { name: "My scheduled reports" })).toHaveCount(0);
    expect(errors).toEqual([]);
  });
});

test.describe("Audit", () => {
  const openMenu = async (page, username) => {
    await page
      .getByRole("row")
      .filter({ has: page.getByText(username, { exact: true }) })
      .locator("button.cds--overflow-menu")
      .click();
    // Offered to readers too; Edit user needs users:write.
    await expect(page.getByRole("menuitem", { name: "Manage roles", exact: true })).toBeVisible();
  };

  test("an auditor sees a user's recent activity from the row menu", async ({ page }) => {
    const user = withAccess(["users:read", "audit:read"]);
    const { errors, auditRequests } = await fixture(page, user);
    await page.goto("/admin/users");
    await openMenu(page, "other-user");
    await page.getByRole("menuitem", { name: "Recent activity" }).click();

    await expect(page.getByRole("dialog", { name: "Recent activity: other-user" })).toBeVisible();
    const events = page.getByRole("list", { name: "Recent audit events" });
    await expect(events.getByRole("listitem")).toHaveCount(2);
    await expect(events.getByRole("listitem").nth(1)).toContainText("failed");
    await expect(page.getByText("Last 30 days for other-user")).toBeVisible();
    expect(auditRequests).toHaveLength(1);
    expect(auditRequests[0]).toMatchObject({ user_id: other.id, limit: "10" });

    await page.getByRole("button", { name: "Open audit logs" }).click();
    await expect(page).toHaveURL(
      /\/admin\/audit-logs\?user_id=00000000-0000-0000-0000-000000000002$/,
    );
    expect(errors).toEqual([]);
  });

  test("without audit:read the menu offers no activity and nothing is requested", async ({
    page,
  }) => {
    const user = withAccess(["users:read"]);
    const { errors, auditRequests } = await fixture(page, user);
    await page.goto("/admin/users");
    await openMenu(page, "other-user");
    await expect(page.getByRole("menuitem", { name: "Recent activity" })).toHaveCount(0);
    expect(auditRequests).toEqual([]);
    expect(errors).toEqual([]);
  });
});

test.describe("Issue Tracker", () => {
  test("the navigation bar counts my open issues and opens them", async ({ page }) => {
    const user = withAccess(["issue_tracker:read"], ["data-statistics"]);
    const { errors, issueRequests } = await fixture(page, user);
    await page.goto("/admin/home");
    const action = page.getByRole("button", { name: "Issues assigned to me, 2 open" });
    await expect(action).toBeVisible();
    await expect(action).toContainText("2");
    expect(issueRequests[0]).toMatchObject({ assigned_to: user.email });

    await action.click();
    await expect(page).toHaveURL(/\/apps\/dwh\/issue-tracker\/issues$/);
    expect(errors).toEqual([]);
  });

  test("with nothing open, the action shows no count", async ({ page }) => {
    const user = withAccess(["issue_tracker:read"], ["data-statistics"]);
    const { errors } = await fixture(page, user);
    // Registered later, so it wins over the fixture's issues.
    await page.route("**/ssobackend/**/issues*", (route) =>
      route.fulfill({ json: { success: true, data: [] } }),
    );
    await page.goto("/admin/home");
    await expect(
      page.getByRole("button", { name: "Issues assigned to me", exact: true }),
    ).toBeVisible();
    expect(errors).toEqual([]);
  });

  test("without Issue Tracker access there is no action and no request", async ({ page }) => {
    const user = withAccess(["issue_tracker:read"]);
    const { errors, issueRequests } = await fixture(page, user);
    await page.goto("/admin/home");
    await page.waitForLoadState("networkidle");
    await expect(page.getByRole("button", { name: /^Issues assigned to me/ })).toHaveCount(0);
    expect(issueRequests).toEqual([]);
    expect(errors).toEqual([]);
  });
});
