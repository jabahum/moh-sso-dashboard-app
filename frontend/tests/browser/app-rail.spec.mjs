// The signed-in application rail in the staged portal: the user's applications
// from the registry, the open application's panel, hosted extensions (manifest
// imports such as the Partners Portal) in the rail's extension section, the
// `shell.app-rail` slot, Admin and Help, and the drawer on narrow screens.
/* global process */
import { test, expect } from "@playwright/test";

import { admin, contribute, enabled, fixture } from "./shell-extension-fixture.mjs";

const dataNavigation = JSON.stringify([
  { id: "dashboards", label: "Dashboards", path: "/apps/dwh/dashboards", order: 10 },
  { id: "data-validation", label: "Data Validation", path: "/apps/dwh/data-validation", order: 20 },
  { id: "data-visualizer", label: "Data Visualizer", path: "/apps/dwh/data-visualizer", order: 30 },
  { id: "documents", label: "Document Management", path: "/apps/dwh/documents", order: 40 },
  {
    id: "surveillance",
    label: "Surveillance",
    path: "/apps/dwh/surveillance",
    permission: "surveillance:read",
    order: 50,
  },
  {
    id: "issue-tracking",
    label: "Issue tracking",
    path: "/apps/dwh/issue-tracker",
    order: 60,
    children: [
      { id: "issue-dashboard", label: "Issue Summary", path: "/apps/dwh/issue-tracker/dashboard" },
      {
        id: "registered-issues",
        label: "Registered Issues",
        path: "/apps/dwh/issue-tracker/issues",
      },
    ],
  },
  {
    id: "report-scheduler",
    label: "Report Scheduler",
    path: "/apps/dwh/report-scheduler",
    order: 70,
  },
]);

const system = (clientId, displayName, extra) => ({
  clientId,
  displayName,
  roles: [],
  displayInLauncher: true,
  ...extra,
});

const systems = [
  system("dashboard-web", "Integrated Health Portal", { launchUrl: "/", sortOrder: 0 }),
  system("data-statistics", "Data & Statistics", {
    launchUrl: "/apps/dwh",
    systemType: "platform",
    launchMode: "internal",
    displayInSideNav: true,
    navigation: dataNavigation,
    sortOrder: 10,
  }),
  system("outbreak-management", "Outbreak Management", {
    launchUrl: "/apps/outbreak-management",
    systemType: "platform",
    displayInSideNav: true,
    navigation: JSON.stringify([
      { id: "signals", label: "Signals & Alerts", path: "/apps/outbreak-management/signals" },
    ]),
    sortOrder: 20,
  }),
  system("clims", "CLIMS", {
    launchUrl: "https://clims.example.invalid/",
    systemType: "external",
    launchMode: "new_tab",
    sortOrder: 30,
  }),
  system("digital-timesheets", "Health Workforce Portal", {
    launchUrl: "https://timesheet.example.invalid/",
    systemType: "external",
    launchMode: "new_tab",
    sortOrder: 40,
  }),
  system("partners", "Partners Portal", {
    launchUrl: "/apps/extensions/partners",
    systemType: "platform",
    launchMode: "internal",
    displayInSideNav: true,
    icon: "user",
    navigation: JSON.stringify([
      { id: "partners-home", label: "Partners Portal", path: "/apps/extensions/partners" },
    ]),
    sortOrder: 0,
  }),
];

const user = {
  ...admin,
  permissions: [
    ...admin.permissions,
    "report_browser:read",
    "data_quality:read",
    "documents:read",
    "surveillance:read",
    "issue_tracker:read",
    "report_scheduler:read",
  ],
  systems: systems.map((item) => item.clientId),
  accessibleSystems: systems,
};

const rail = (page) => page.getByRole("navigation", { name: "Applications" });
const panel = (page) => page.getByRole("navigation", { name: "Application navigation" });
const shot = (page, name) =>
  process.env.RAIL_SCREENSHOTS
    ? page.screenshot({ path: `${process.env.RAIL_SCREENSHOTS}/${name}.png` })
    : Promise.resolve();

test("the rail lists the user's applications and the open one's pages", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await fixture(page, { user });
  await page.goto("/apps/dwh/data-validation");

  const labels = await rail(page).locator(".app-rail__label").allTextContents();
  expect(labels).toEqual([
    "Home",
    "Data & Stats",
    "Outbreaks",
    "CLIMS",
    "Workforce",
    "Partners",
    "More apps",
    "Admin",
    "Help",
  ]);
  // The portal's own registry entry is Home, not a second item.
  await expect(rail(page).getByTitle("Integrated Health Portal")).toHaveCount(0);

  const dataStats = rail(page).getByRole("link", { name: "Data & Stats" });
  await expect(dataStats).toHaveAttribute("aria-current", "page");
  await expect(panel(page)).toContainText("Application");
  await expect(panel(page).getByRole("link", { name: "Data Validation" })).toHaveAttribute(
    "aria-current",
    "page",
  );
  // Every application with pages is a folder; the open one starts expanded.
  const folder = (name) => panel(page).getByRole("button", { name, exact: true });
  await expect(folder("Data & Statistics")).toHaveAttribute("aria-expanded", "true");
  await expect(folder("Outbreak Management")).toHaveAttribute("aria-expanded", "false");
  await expect(folder("Partners Portal")).toHaveAttribute("aria-expanded", "false");
  await expect(panel(page).getByRole("link", { name: "Signals & Alerts" })).toBeHidden();
  await folder("Outbreak Management").click();
  await expect(panel(page).getByRole("link", { name: "Signals & Alerts" })).toBeVisible();
  // External systems have no pages here: they stay in the rail.
  await expect(folder("CLIMS")).toHaveCount(0);
  // Sub-pages sit under their group's label.
  await expect(panel(page).getByText("Issue tracking", { exact: true })).toBeVisible();
  await expect(panel(page).getByRole("link", { name: "Registered Issues" })).toBeVisible();

  // The page starts after the rail and the panel.
  const main = await page.locator("#main-content").boundingBox();
  const panelBox = await panel(page).boundingBox();
  expect(main.x).toBeGreaterThanOrEqual(panelBox.x + panelBox.width - 1);
  await shot(page, "rail-data-validation");

  await panel(page).getByRole("link", { name: "Report Scheduler" }).click();
  await expect(page).toHaveURL(/\/apps\/dwh\/report-scheduler$/);
  await expect(panel(page).getByRole("link", { name: "Report Scheduler" })).toHaveAttribute(
    "aria-current",
    "page",
  );
});

test("a hosted extension opens from the rail's extension section and its folder", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { errors } = await fixture(page, { user });
  // The runtime manifest of a hosted module whose entry has nothing to load: the
  // page shows its own error state inside the shell.
  await page.route("**/ssobackend/**/applications/partners/manifest", (route) =>
    route.fulfill({
      json: {
        success: true,
        data: {
          launch: {
            mode: "microfrontend",
            route: "/apps/extensions/partners",
            appName: "@moh-extensions/partners",
            entryUrl: "/missing-partners-entry.js",
          },
        },
      },
    }),
  );
  await page.goto("/apps/news");
  await expect(rail(page).getByRole("link", { name: "Home" })).toHaveAttribute(
    "aria-current",
    "page",
  );
  // With no application open, the folders are listed closed under "Workspace".
  await expect(panel(page)).toContainText("Workspace");
  await expect(panel(page).getByRole("button", { expanded: true })).toHaveCount(0);

  const extensions = rail(page).getByLabel("Extensions");
  const partners = extensions.getByRole("link", { name: "Partners" });
  await expect(partners).toHaveAttribute("href", "/apps/extensions/partners");
  await partners.click();
  await expect(page).toHaveURL(/\/apps\/extensions\/partners$/);
  await expect(partners).toHaveAttribute("aria-current", "page");
  // Its folder opens, with its page current.
  await expect(
    panel(page).getByRole("button", { name: "Partners Portal", exact: true }),
  ).toHaveAttribute("aria-expanded", "true");
  await expect(
    panel(page).getByRole("link", { name: "Partners Portal", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  await expect(rail(page)).toBeVisible();
  await shot(page, "rail-partners");
  expect(errors).toEqual([]);
});

test("external applications open in a new tab and More apps lists everything", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await fixture(page, { user });
  await page.goto("/apps/news");

  await page
    .context()
    .route("https://clims.example.invalid/**", (route) => route.fulfill({ body: "CLIMS" }));
  const popup = page.waitForEvent("popup");
  await rail(page).getByRole("button", { name: "CLIMS" }).click();
  expect((await popup).url()).toContain("clims.example.invalid");

  await rail(page).getByRole("button", { name: "More apps" }).click();
  await expect(page.getByRole("heading", { name: "All applications" })).toBeVisible();
});

test("modules can add applications to the rail through shell.app-rail", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await fixture(page, { user, config: enabled });
  await page.goto("/apps/news");
  await contribute(page, "shell.app-rail", [
    { id: "rail-test.reports", title: "Reports", text: "Reports", to: "/apps/dwh/dashboards" },
  ]);

  const slot = rail(page).getByRole("region", { name: "Extension applications" });
  await slot.getByRole("button", { name: "Reports" }).click();
  await expect(page).toHaveURL(/\/apps\/dwh\/dashboards$/);
  await expect(rail(page).getByRole("link", { name: "Data & Stats" })).toHaveAttribute(
    "aria-current",
    "page",
  );
});

test("on a narrow screen the rail and the panel open as a drawer", async ({ page }) => {
  await page.setViewportSize({ width: 800, height: 900 });
  await fixture(page, { user });
  await page.goto("/apps/dwh/dashboards");

  await expect(rail(page)).not.toBeInViewport();
  const main = await page.locator("#main-content").boundingBox();
  expect(main.x).toBeLessThan(8);

  await page
    .getByRole("banner")
    .getByRole("button", { name: /navigation|menu/i })
    .first()
    .click();
  await expect(rail(page)).toBeInViewport();
  await expect(panel(page)).toBeVisible();
  await shot(page, "rail-drawer");

  await panel(page).getByRole("link", { name: "Document Management" }).click();
  await expect(page).toHaveURL(/\/apps\/dwh\/documents$/);
  await expect(rail(page)).not.toBeInViewport();
});

test("a user without the admin role has no Admin item", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await fixture(page, { user: { ...user, isAdmin: false, realmRoles: [] } });
  await page.goto("/apps/news");
  await expect(rail(page).getByRole("link", { name: "Help" })).toBeVisible();
  await expect(rail(page).getByRole("link", { name: "Admin" })).toHaveCount(0);
});
