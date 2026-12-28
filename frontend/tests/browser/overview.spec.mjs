import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const applications = [
  ["data-statistics", "Data Validation", "/apps/dwh/data-validation", "Data & statistics"],
  ["surveillance", "Surveillance", "/apps/dwh/surveillance", "Data & statistics"],
  ["documents", "Document Management", "/apps/dwh/documents", "Data & statistics"],
  ["reports", "Report Scheduler", "/apps/dwh/report-scheduler", "Reporting"],
  ["training", "Training Portal", "https://training.example.invalid/", "Learning"],
  ["issues", "Issue Tracker", "/apps/dwh/issue-tracker", "Data & statistics"],
  ["timesheets", "Timesheets", "https://timesheets.example.invalid/", "Self service"],
  ["knowledge", "Knowledge Base", "https://knowledge.example.invalid/", "Learning"],
].map(([clientId, displayName, launchUrl, category]) => ({
  clientId,
  displayName,
  launchUrl,
  category,
  roles: [],
  systemType: launchUrl.startsWith("https") ? "external" : "platform",
  launchMode: launchUrl.startsWith("https") ? "new_tab" : "internal",
  displayInLauncher: true,
  displayInSideNav: false,
}));
const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "overview-admin",
  firstName: "Jane",
  lastName: "Nabirye",
  email: "jane.nabirye@example.invalid",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: [
    "portal:access",
    "systems:launch",
    "users:read",
    "users:write",
    "clients:read",
    "clients:write",
    "rbac:read",
    "announcements:write",
    "notifications:read",
    "notifications:write",
    "data_quality:read",
  ],
  systems: applications.map((app) => app.clientId),
  accessibleSystems: applications,
  lastLoginAt: "2026-11-07T07:20:00Z",
};

async function fixture(page, user = admin) {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    const data = path.endsWith("/auth/me")
      ? { user }
      : path.includes("unread")
        ? { count: 1 }
        : path.endsWith("/notifications")
          ? [
              {
                id: "fixture",
                title: "Access request reviewed",
                message: "An application access request was reviewed.",
                severity: "info",
                created_at: "2026-11-07T07:30:00Z",
                read: false,
              },
            ]
          : [];
    await route.fulfill({ json: { success: true, data } });
  });
  await page
    .context()
    .route("https://training.example.invalid/**", (route) =>
      route.fulfill({ contentType: "text/html", body: "<h1>Training fixture</h1>" }),
    );
  return errors;
}

for (const width of [1440, 390]) {
  test(`Overview is compact, searchable and usable at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 1000 });
    const errors = await fixture(page);
    await page.goto("/admin/home");
    const main = page.locator("#main-content");
    await expect(main.getByRole("heading", { name: "Admin Overview", exact: true })).toBeVisible();
    await expect(main.locator(".moh-page-shell")).toHaveCount(1);
    await expect(main.locator(".app-tile")).toHaveCount(8);
    await expect(main.getByRole("button", { name: "Add user", exact: true })).toBeVisible();
    await expect(main.locator(".home-actions .quick-action")).toHaveCount(6);
    const signals = main.getByRole("group", { name: "At a glance", exact: true });
    await expect(signals.locator(".moh-stat-tile")).toHaveCount(4);
    await expect(
      signals.locator(".moh-stat-tile").filter({ hasText: "Unread notifications" }),
    ).toContainText("1");
    const card = main.locator(".app-tile").first();
    expect((await card.boundingBox()).height).toBeLessThan(220);
    expect(await main.evaluate((node) => node.scrollWidth <= node.clientWidth)).toBe(true);
    await page.screenshot({ path: testInfo.outputPath("overview.png"), fullPage: true });
    const search = main.getByRole("searchbox", { name: "Search your applications" });
    await search.fill("docuMENT");
    await expect(main.locator(".app-tile")).toHaveCount(1);
    await expect(main.getByRole("status").filter({ hasText: "1 of 8 applications" })).toBeVisible();
    await search.fill("no-matching-app");
    await expect(main.getByRole("heading", { name: "No matching applications" })).toBeVisible();
    await main.getByRole("button", { name: "Clear search", exact: true }).click();
    await expect(main.locator(".app-tile")).toHaveCount(8);
    const create = main.getByRole("button", { name: "Add user", exact: true });
    await create.focus();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("dialog", { name: "Create user", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "Close panel", exact: true }).click();
    await main.getByRole("button", { name: "Open Data Validation", exact: true }).click();
    await expect(page).toHaveURL(/\/apps\/dwh\/data-validation$/);
    expect(errors).toEqual([]);
  });
}

test("Overview respects permissions, empty access and unavailable identity metadata", async ({
  page,
}) => {
  const errors = await fixture(page, {
    ...admin,
    permissions: ["portal:access"],
    accessibleSystems: [],
    systems: [],
    lastLoginAt: "invalid-date",
  });
  await page.goto("/admin/home");
  const main = page.locator("#main-content");
  await expect(main.getByRole("heading", { name: "No applications assigned" })).toBeVisible();
  await expect(main.getByRole("heading", { name: "Quick actions" })).toHaveCount(0);
  await expect(main.getByRole("heading", { name: "Notifications", exact: true })).toHaveCount(0);
  await expect(main.getByText(/Invalid Date|Last sign-in:/)).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("Application tiles show problems connected applications report", async ({ page }) => {
  const errors = await fixture(page);
  await page.route("http://127.0.0.1:5417/ssobackend/**/application-statuses", (route) =>
    route.fulfill({
      json: {
        success: true,
        data: {
          items: [
            {
              applicationId: "timesheets",
              status: "down",
              message: "Maintenance until 14:00",
              reportedAt: "2026-12-28T11:59:00Z",
            },
            { applicationId: "issues", status: "degraded", reportedAt: "2026-12-28T11:59:00Z" },
            {
              applicationId: "training",
              status: "operational",
              reportedAt: "2026-12-28T11:59:00Z",
            },
            { applicationId: "reports", status: "unknown", reportedAt: "2026-12-28T09:00:00Z" },
          ],
        },
      },
    }),
  );
  await page.goto("/admin/home");
  const main = page.locator("#main-content");
  const tile = (name) => main.getByRole("article", { name, exact: true });
  await expect(tile("Timesheets").getByText("Down", { exact: true })).toBeVisible();
  await expect(tile("Timesheets").getByRole("status")).toHaveText("Maintenance until 14:00");
  await expect(tile("Issue Tracker").getByText("Degraded", { exact: true })).toBeVisible();
  await expect(tile("Issue Tracker").getByRole("status")).toHaveCount(0);
  // Working and stale reports, and applications that don't report, look as before.
  for (const name of ["Training Portal", "Report Scheduler", "Data Validation"]) {
    await expect(tile(name).locator(".cds--tag")).toHaveCount(0);
  }
  // A reported problem warns but does not block opening the application.
  await expect(
    tile("Timesheets").getByRole("button", { name: "Open Timesheets in a new tab" }),
  ).toBeEnabled();
  expect(errors).toEqual([]);
});

test("External application launch announces and opens a new tab", async ({ page }) => {
  const errors = await fixture(page);
  await page.goto("/admin/home");
  const popup = page.waitForEvent("popup");
  await page
    .getByRole("button", { name: "Open Training Portal in a new tab", exact: true })
    .click();
  const tab = await popup;
  await tab.waitForLoadState();
  expect(tab.url()).toBe("https://training.example.invalid/");
  await tab.close();
  expect(errors).toEqual([]);
});

for (const [mode, width] of [
  ["populated", 1440],
  ["empty", 1440],
  ["unavailable", 1440],
  ["populated", 390],
]) {
  test(`Failed sign-ins tile handles ${mode} history at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 1000 });
    const errors = await fixture(page, {
      ...admin,
      permissions: [...admin.permissions, "audit:read"],
    });
    let requestWindow;
    let failed = mode === "unavailable";
    await page.route("**/api/v1/admin/auth/failed-signins?*", async (route) => {
      const url = new URL(route.request().url());
      requestWindow = { from: url.searchParams.get("from"), to: url.searchParams.get("to") };
      if (failed)
        return route.fulfill({
          status: 503,
          json: { success: false, error: { message: "Unavailable" } },
        });
      return route.fulfill({
        json: {
          success: true,
          data: {
            ...requestWindow,
            count: mode === "populated" ? 25 : 0,
            items:
              mode === "populated"
                ? [
                    {
                      id: "failed-1",
                      createdAt: requestWindow.from,
                      username: "Unknown user",
                      clientId: "dashboard-web",
                      ip: "192.0.2.10",
                    },
                  ]
                : [],
          },
        },
      });
    });
    await page.goto("/admin/home");
    const tile = page.locator(".home-failed-signins");
    const details = tile.getByRole("button", { name: "Failed sign-ins (24h)", exact: true });
    if (mode === "unavailable") {
      await expect(tile.locator(".moh-stat-tile__value")).toHaveText("—");
      await expect(details).toBeDisabled();
      failed = false;
      await tile.getByRole("button", { name: "Retry", exact: true }).click();
    }
    await expect(tile.locator(".moh-stat-tile__value")).toHaveText(
      mode === "populated" ? "25" : "0",
    );
    expect(new Date(requestWindow.to) - new Date(requestWindow.from)).toBe(24 * 60 * 60 * 1000);
    await details.click();
    const panel = page.getByRole("dialog", { name: "Failed sign-ins (24h)", exact: true });
    if (mode === "populated") {
      await expect(
        panel.getByText("Showing 1 of 25 failed attempts, most recent first."),
      ).toBeVisible();
      await expect(panel.getByRole("table", { name: "Recent failed sign-ins" })).toBeVisible();
      await expect(panel.getByRole("cell", { name: "192.0.2.10", exact: true })).toBeVisible();
      await expect(panel.getByRole("cell", { name: "Unknown user", exact: true })).toBeVisible();
    } else {
      await expect(
        panel.getByRole("heading", { name: "No failed sign-ins", exact: true }),
      ).toBeVisible();
    }
    await page.screenshot({
      path: testInfo.outputPath("failed-signins-panel.png"),
      fullPage: true,
    });
    expect(errors).toEqual([]);
  });
}

test("Overview does not request failed sign-ins without audit access", async ({ page }) => {
  let requested = false;
  await fixture(page);
  await page.route("**/api/v1/admin/auth/failed-signins?*", async (route) => {
    requested = true;
    await route.abort();
  });
  await page.goto("/admin/home");
  await expect(page.getByRole("heading", { name: "Admin Overview", exact: true })).toBeVisible();
  await expect(page.locator(".home-failed-signins")).toHaveCount(0);
  expect(requested).toBe(false);
});

for (const [name, invalidData] of [
  ["null", null],
  ["array", []],
  ["missing count", { items: [] }],
  [
    "invalid attempt",
    { count: 1, from: "2026-12-13T12:00:00Z", to: "2026-12-14T12:00:00Z", items: [null] },
  ],
]) {
  test(`Malformed sign-in history (${name}) keeps the dashboard usable and can recover`, async ({
    page,
  }) => {
    const errors = await fixture(page, {
      ...admin,
      permissions: [...admin.permissions, "audit:read"],
    });
    let invalid = true;
    await page.route("**/api/v1/admin/auth/failed-signins?*", async (route) => {
      const url = new URL(route.request().url());
      const data = invalid
        ? invalidData
        : {
            count: 0,
            from: url.searchParams.get("from"),
            to: url.searchParams.get("to"),
            items: [],
          };
      await route.fulfill({ json: { success: true, data } });
    });
    await page.goto("/admin/home");
    const main = page.locator("#main-content");
    await expect(main.getByRole("heading", { name: "Admin Overview", exact: true })).toBeVisible();
    const tile = main.locator(".home-failed-signins");
    await expect(tile.locator(".moh-stat-tile__value")).toHaveText("—");
    const details = tile.getByRole("button", { name: "Failed sign-ins (24h)", exact: true });
    await expect(details).toBeDisabled();
    invalid = false;
    await tile.getByRole("button", { name: "Retry", exact: true }).click();
    await expect(tile.locator(".moh-stat-tile__value")).toHaveText("0");
    await expect(details).toBeEnabled();
    expect(errors).toEqual([]);
  });
}
