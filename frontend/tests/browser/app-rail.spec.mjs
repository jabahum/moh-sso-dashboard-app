// The signed-in application rail in the staged portal: the user's applications
// from the registry, the open application's panel, hosted extensions (manifest
// imports such as the Partners Portal) in the rail's extension section, the
// `shell.app-rail` slot, Admin and Help, and the drawer on narrow screens.
/* global process */
import { test, expect } from "@playwright/test";

import { admin, contribute, enabled, fixture } from "./shell-extension-fixture.mjs";

const dataNavigation = JSON.stringify([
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
  system("case-registers", "Case Registers", {
    launchUrl: "/apps/case-registers",
    systemType: "platform",
    displayInSideNav: true,
    navigation: JSON.stringify([
      {
        id: "external-referrals",
        label: "External Referrals",
        path: "/apps/case-registers/external-referrals",
      },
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
    "Cases",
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
  // Only the open application's pages: other applications stay in the rail.
  await expect(panel(page)).toContainText("Data & Statistics");
  // Groups are folders: top-level ones start open.
  await expect(panel(page).getByRole("button", { name: "Issue tracking" })).toHaveAttribute(
    "aria-expanded",
    "true",
  );
  await expect(panel(page).getByRole("link", { name: "Signals & Alerts" })).toHaveCount(0);
  await expect(panel(page).getByRole("link", { name: "Partners Portal" })).toHaveCount(0);
  // Sub-pages sit under their group's label.
  await expect(panel(page).getByRole("link", { name: "Registered Issues" })).toBeVisible();
  await panel(page).getByRole("button", { name: "Issue tracking" }).click();
  await expect(panel(page).getByRole("button", { name: "Issue tracking" })).toHaveAttribute(
    "aria-expanded",
    "false",
  );
  await expect(panel(page).getByRole("link", { name: "Registered Issues" })).toHaveCount(0);
  await panel(page).getByRole("button", { name: "Issue tracking" }).click();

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

test("a system's rail placement decides where the rail shows it", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const placed = {
    partners: "main",
    clims: "more",
    "digital-timesheets": "hidden",
  };
  const placedSystems = [
    ...systems.map((item) =>
      placed[item.clientId] ? { ...item, railPlacement: placed[item.clientId] } : item,
    ),
    // Off in the launcher, so "auto" leaves it out; placed in the extensions section.
    system("reports", "Reports Portal", {
      launchUrl: "https://reports.example.invalid/",
      systemType: "external",
      launchMode: "new_tab",
      displayInLauncher: false,
      railPlacement: "extensions",
      sortOrder: 50,
    }),
  ];
  await fixture(page, {
    user: {
      ...user,
      systems: placedSystems.map((item) => item.clientId),
      accessibleSystems: placedSystems,
    },
  });
  await page.goto("/apps/news");

  const labels = await rail(page).locator(".app-rail__label").allTextContents();
  // Partners joins the main applications (sort order 0 puts it first), CLIMS
  // waits under More apps, Workforce is hidden, Reports is an extension.
  expect(labels).toEqual([
    "Home",
    "Partners",
    "Data & Stats",
    "Cases",
    "Reports",
    "More apps",
    "Admin",
    "Help",
  ]);
  const extensions = rail(page).getByLabel("Extensions");
  await expect(extensions.getByRole("button", { name: "Reports" })).toBeVisible();
  await expect(extensions.getByRole("link", { name: "Partners" })).toHaveCount(0);
});

test("Health BI sits directly above Data & Statistics, which has no Dashboards page", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const healthBi = system("datawarehouse-report-browser", "Health BI", {
    launchUrl: "/apps/extensions/datawarehouse-report-browser",
    systemType: "platform",
    launchMode: "internal",
    displayInSideNav: true,
    icon: "dashboard",
    navigation: JSON.stringify([
      {
        id: "health-bi-home",
        label: "Health BI",
        path: "/apps/extensions/datawarehouse-report-browser",
      },
    ]),
    // A sort order after Data & Statistics, as a manifest import gives it.
    sortOrder: 50,
  });
  // A registry not yet reseeded still stores the old Dashboards page.
  const staleData = systems.map((item) =>
    item.clientId === "data-statistics"
      ? {
          ...item,
          navigation: JSON.stringify([
            { id: "dashboards", label: "Dashboards", path: "/apps/dwh/dashboards", order: 10 },
            ...JSON.parse(dataNavigation),
          ]),
        }
      : item,
  );
  const accessibleSystems = [...staleData, healthBi];
  await fixture(page, {
    user: {
      ...user,
      systems: accessibleSystems.map((item) => item.clientId),
      accessibleSystems,
    },
  });

  // The Data & Statistics item leads to its first page, not to Health BI.
  await page.goto("/apps/dwh");
  await expect(page).toHaveURL(/\/apps\/dwh\/data-validation$/);
  const labels = await rail(page).locator(".app-rail__label").allTextContents();
  expect(labels.slice(0, 4)).toEqual(["Home", "Health BI", "Data & Stats", "Cases"]);
  await expect(panel(page).getByRole("link", { name: "Dashboards" })).toHaveCount(0);
  await expect(panel(page).getByRole("link", { name: "Data Validation" })).toBeVisible();
});

test("a hosted extension opens from the rail's extension section with its pages", async ({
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
  // Home belongs to no application: the rail stands alone and the content sits
  // right beside it.
  await expect(panel(page)).toHaveCount(0);
  const homeContent = await page.locator("#main-content").boundingBox();
  const railBox = await rail(page).boundingBox();
  expect(homeContent.x).toBeLessThan(railBox.x + railBox.width + 8);

  const extensions = rail(page).getByLabel("Extensions");
  const partners = extensions.getByRole("link", { name: "Partners" });
  await expect(partners).toHaveAttribute("href", "/apps/extensions/partners");
  await partners.click();
  await expect(page).toHaveURL(/\/apps\/extensions\/partners$/);
  await expect(partners).toHaveAttribute("aria-current", "page");
  // The panel switches to its pages, with its page current.
  await expect(panel(page).getByRole("link", { name: "Data Validation" })).toHaveCount(0);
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
    { id: "rail-test.reports", title: "Reports", text: "Reports", to: "/apps/dwh/data-validation" },
  ]);

  const slot = rail(page).getByRole("region", { name: "Extension applications" });
  await slot.getByRole("button", { name: "Reports" }).click();
  await expect(page).toHaveURL(/\/apps\/dwh\/data-validation$/);
  await expect(rail(page).getByRole("link", { name: "Data & Stats" })).toHaveAttribute(
    "aria-current",
    "page",
  );
});

test("on a narrow screen the rail and the panel open as a drawer", async ({ page }) => {
  await page.setViewportSize({ width: 800, height: 900 });
  await fixture(page, { user });
  await page.goto("/apps/dwh/data-validation");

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
