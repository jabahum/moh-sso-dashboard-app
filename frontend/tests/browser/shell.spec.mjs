import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const navigation = JSON.stringify([
  {
    id: "validation",
    label: "Data Validation",
    path: "/apps/dwh/data-validation",
    permission: "data_quality:read",
  },
  {
    id: "visualizer",
    label: "Data Visualizer",
    path: "/apps/dwh/data-visualizer",
    permission: "documents:read",
  },
]);
const user = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "shell-reviewer",
  firstName: "Portal",
  lastName: "Reviewer",
  email: "reviewer@example.invalid",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: [
    "portal:access",
    "systems:launch",
    "users:read",
    "clients:read",
    "data_quality:read",
    "documents:read",
  ],
  systems: ["data-statistics", "settings"],
  accessibleSystems: [
    {
      clientId: "data-statistics",
      displayName: "Data & Statistics",
      launchUrl: "/apps/dwh/data-validation",
      navigation,
      systemType: "platform",
      displayInLauncher: true,
      displayInSideNav: true,
      roles: [],
    },
    {
      clientId: "settings",
      displayName: "Settings",
      launchUrl: "/apps/settings/profile",
      systemType: "platform",
      displayInLauncher: true,
      displayInSideNav: false,
      roles: [],
    },
  ],
  emailVerified: true,
  requirePwdChange: false,
};

const groupedNavigation = [
  ["dashboards", "Dashboards", "report_browser:read"],
  ["data-validation", "Data Validation", "data_quality:read"],
  ["data-visualizer", "Data Visualizer", "documents:read"],
  ["documents", "Document Management", "documents:read"],
  ["surveillance", "Surveillance", "surveillance:read"],
  ["issue-tracker", "Issue Tracker", "issue_tracker:read"],
  ["report-scheduler", "Report Scheduler", "report_scheduler:read"],
].map(([id, label, permission], order) => ({
  id,
  label,
  path: `/apps/dwh/${id}`,
  permission,
  order,
  displayInLauncher: true,
}));
const groupedUser = {
  ...user,
  isAdmin: false,
  realmRoles: ["user"],
  permissions: [
    ...user.permissions,
    "report_browser:read",
    "surveillance:read",
    "issue_tracker:read",
    "report_scheduler:read",
  ],
  accessibleSystems: [
    {
      ...user.accessibleSystems[0],
      category: "platform",
      displayInLauncher: false,
      navigation: JSON.stringify([
        ...groupedNavigation,
        // The same destination must not be repeated in another section.
        { ...groupedNavigation[1], id: "validation-shortcut", category: "support" },
        {
          id: "custom-reference",
          label: "Reference Library",
          path: "/apps/reference-registers/library",
          category: "documents-support",
          displayInLauncher: true,
        },
      ]),
    },
    { ...user.accessibleSystems[1], category: "services" },
    {
      clientId: "administration-tools",
      displayName: "Administration tools",
      category: "administration",
      displayInLauncher: false,
      navigation: JSON.stringify([
        {
          id: "users",
          label: "User Management",
          path: "/admin/users",
          permission: "users:read",
          displayInLauncher: true,
        },
        {
          id: "roles",
          label: "Roles & Permissions",
          path: "/admin/rbac",
          permission: "rbac:read",
          displayInLauncher: true,
        },
      ]),
      roles: [],
    },
    {
      clientId: "research-library",
      displayName: "Research Library",
      category: "research",
      launchUrl: "https://research.example.invalid/",
      launchMode: "new_tab",
      systemType: "external",
      displayInLauncher: true,
      roles: [],
    },
    {
      clientId: "legacy-service",
      displayName: "Legacy Service",
      category: "external",
      launchUrl: "https://legacy.example.invalid/",
      launchMode: "same_tab",
      systemType: "external",
      displayInLauncher: true,
      roles: [],
    },
  ],
};

async function fixture(page, account = user) {
  const failures = [];
  page.on("pageerror", (error) => failures.push(error.message));
  await page.route("http://127.0.0.1:5417/ssobackend/**", (route) => {
    const path = new URL(route.request().url()).pathname;
    const data = path.endsWith("/auth/me")
      ? { user: account }
      : path.includes("unread")
        ? { count: 0 }
        : [];
    return route.fulfill({ json: { success: true, data } });
  });
  return failures;
}

// The admin navigation, and the user pages' application rail with the open
// application's pages beside it.
for (const [route, navLabel, pagesLabel] of [
  ["/admin/users", "Admin navigation", "Admin navigation"],
  ["/apps/dwh/data-validation", "Applications", "Application navigation"],
]) {
  test(`mobile navigation closes on Escape and route changes: ${navLabel}`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const failures = await fixture(page);
    await page.goto(route);
    const toggle = page.getByRole("button", { name: "Open navigation", exact: true });
    await expect(toggle).toBeVisible();
    await expect(page.getByRole("navigation", { name: navLabel })).toHaveCount(0);
    await toggle.click();
    const nav = page.getByRole("navigation", { name: navLabel });
    await expect(nav).toBeVisible();
    await expect(page.locator("body")).toHaveCSS("overflow", "hidden");
    await page.keyboard.press("Escape");
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    await expect(toggle).toBeFocused();
    await expect(page.locator("body")).not.toHaveCSS("overflow", "hidden");
    await toggle.click();
    const destination = navLabel === "Admin navigation" ? "Clients" : "Data Visualizer";
    const link = page
      .getByRole("navigation", { name: pagesLabel })
      .getByRole("link", { name: destination, exact: true });
    await expect(link).toHaveAttribute(
      "href",
      navLabel === "Admin navigation" ? "/admin/clients" : "/apps/dwh/data-visualizer",
    );
    await link.focus();
    await page.keyboard.press("Enter");
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    await expect(page.locator("body")).not.toHaveCSS("overflow", "hidden");
    expect(failures).toEqual([]);
  });

  test(`desktop navigation preference survives mobile use: ${navLabel}`, async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await fixture(page);
    await page.goto(route);
    await expect(page.getByRole("navigation", { name: navLabel })).toBeVisible();
    await page.setViewportSize({ width: 390, height: 844 });
    const toggle = page.getByRole("button", { name: "Open navigation", exact: true });
    await expect(toggle).toBeVisible();
    await toggle.click();
    await expect(page.locator("body")).toHaveCSS("overflow", "hidden");
    await page.setViewportSize({ width: 1440, height: 900 });
    await expect(page.locator("body")).not.toHaveCSS("overflow", "hidden");
    await expect(page.getByRole("navigation", { name: navLabel })).toBeVisible();
    if (navLabel === "Applications") {
      // The rail and the application panel have no collapsed state on wide
      // screens, so they stay in place whatever happened on a narrow one.
      await expect(page.getByRole("navigation", { name: pagesLabel })).toBeVisible();
      await expect(toggle).toHaveCount(0);
      return;
    }
    await page.getByRole("button", { name: "Collapse navigation", exact: true }).click();
    await page.setViewportSize({ width: 390, height: 844 });
    await expect(toggle).toBeVisible();
    await page.setViewportSize({ width: 1440, height: 900 });
    const rail = page.getByRole("navigation", { name: navLabel });
    await expect(rail).toBeVisible();
    await expect(rail).toHaveClass(/admin-layout__sidenav--collapsed/);
    await expect(
      page.getByRole("button", { name: "Expand navigation", exact: true }),
    ).toBeVisible();
  });

  test(`launcher search and account panel work: ${navLabel}`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const failures = await fixture(page);
    await page.goto(route);
    const launcher = page.getByRole("button", { name: "Open application menu", exact: true });
    await launcher.click();
    const menu = page.getByRole("dialog", { name: "Application menu", exact: true });
    const search = menu.getByRole("searchbox");
    await expect(search).toBeFocused();
    await search.fill("statistics");
    await expect(menu.getByRole("listitem")).toHaveCount(1);
    await expect(menu.getByRole("status")).toContainText("1 application");
    await search.fill("no-matching-service");
    await expect(menu.getByText("No matching applications")).toBeVisible();
    await menu.getByRole("button", { name: "Clear search", exact: true }).click();
    await expect(search).toHaveValue("");
    await expect(search).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(menu).toHaveCount(0);
    await expect(launcher).toBeFocused();
    const profile = page.getByRole("button", { name: "Signed in as shell-reviewer" });
    await profile.click();
    const account = page.getByRole("dialog", { name: "Your account", exact: true });
    await expect(
      account.getByRole("heading", { name: "Portal Reviewer", exact: true }),
    ).toBeVisible();
    await expect(account.getByRole("button", { name: "Profile and settings" })).toBeVisible();
    await expect(account.getByRole("button", { name: "Sign out", exact: true })).toBeVisible();
    await expect(account.getByRole("button", { name: "Maximize panel" })).toHaveCount(0);
    await expect
      .poll(async () => {
        const bounds = await account.boundingBox();
        return bounds
          ? { left: Math.round(bounds.x), right: Math.round(bounds.x + bounds.width) }
          : null;
      })
      .toEqual({ left: 0, right: 390 });
    await page.keyboard.press("Escape");
    await expect(profile).toBeFocused();
    await expect(account).toHaveCount(0);
    for (const panel of await page.locator(".app-side-panel").all()) {
      await expect(panel).toHaveAttribute("inert", "");
    }
    expect(failures).toEqual([]);
  });
}

test("mobile navigation hands focus to the launcher", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await fixture(page);
  await page.goto("/admin/users");
  await page.getByRole("button", { name: "Open navigation", exact: true }).click();
  await page.getByRole("button", { name: "Open application menu", exact: true }).click();
  await expect(page.getByRole("navigation", { name: "Admin navigation" })).toHaveCount(0);
  await expect(
    page.getByRole("dialog", { name: "Application menu" }).getByRole("searchbox"),
  ).toBeFocused();
});

test("public shell has a visible sign-in action on a narrow screen", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 740 });
  await fixture(page, null);
  await page.goto("/");
  // The news landing intro repeats this action; the header one must stay reachable.
  const signIn = page
    .getByRole("banner", { name: "MOH Integrated Health Portal" })
    .getByRole("button", { name: "Sign in", exact: true });
  await expect(signIn).toBeVisible();
  await expect(signIn).toContainText("Sign in");
  const box = await signIn.boundingBox();
  expect(Math.round(box.x + box.width)).toBeLessThanOrEqual(320);
  await expect(page.getByRole("heading", { name: "News & Updates" })).toBeVisible();
});

for (const width of [390, 1440]) {
  test(`application groups preserve order, search and launch at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const failures = await fixture(page, groupedUser);
    await page.goto("/apps/dwh/data-validation");
    await page.getByRole("button", { name: "Open application menu", exact: true }).click();
    const menu = page.getByRole("dialog", { name: "Application menu", exact: true });
    const bounds = await menu.boundingBox();
    expect(Math.round(bounds.x)).toBeGreaterThanOrEqual(0);
    expect(Math.round(bounds.x + bounds.width)).toBeLessThanOrEqual(width);
    expect(Math.round(bounds.y + bounds.height)).toBeLessThanOrEqual(900);
    await expect(menu.locator(".app-grid-group__title")).toHaveText([
      "Data & Reporting4",
      "Surveillance1",
      "Documents & Support3",
      "Services & Utilities1",
      "Administration1",
      "Research1",
      "Other applications1",
    ]);
    const reports = menu.getByRole("list", { name: "Data & Reporting", exact: true });
    await expect(reports.getByRole("link")).toHaveText([
      "Dashboards",
      "Data Validation",
      "Data Visualizer",
      "Report Scheduler",
    ]);
    await expect(menu.getByRole("link", { name: "Open Data Validation", exact: true })).toHaveCount(
      1,
    );
    await expect(
      menu.getByRole("link", { name: "Open Roles & Permissions", exact: true }),
    ).toHaveCount(0);
    await expect(menu.getByRole("status")).toHaveText("12 applications available");
    const lastApp = menu.getByRole("link", { name: "Open Legacy Service", exact: true });
    await lastApp.scrollIntoViewIfNeeded();
    await expect(lastApp).toBeVisible();
    expect(await page.evaluate(() => globalThis.window.scrollY)).toBe(0);
    await expect(
      menu
        .getByRole("list", { name: "Documents & Support", exact: true })
        .getByRole("link", { name: "Open Reference Library", exact: true }),
    ).toBeVisible();
    const search = menu.getByRole("searchbox");
    await search.fill("documents & support");
    await expect(menu.getByRole("listitem")).toHaveCount(3);
    await expect(menu.locator(".app-grid-group")).toHaveCount(1);
    await search.fill("visualizer");
    await expect(menu.getByRole("listitem")).toHaveCount(1);
    const link = menu.getByRole("link", { name: "Open Data Visualizer", exact: true });
    await link.focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/apps\/dwh\/data-visualizer$/);
    await expect(menu).toHaveCount(0);
    expect(failures).toEqual([]);
  });
}

test("permission filtering hides unavailable groups and their search results", async ({ page }) => {
  await fixture(page, {
    ...groupedUser,
    permissions: groupedUser.permissions.filter(
      (permission) =>
        !["documents:read", "issue_tracker:read", "users:read", "surveillance:read"].includes(
          permission,
        ),
    ),
    accessibleSystems: groupedUser.accessibleSystems.map((system) =>
      system.clientId === "data-statistics"
        ? { ...system, navigation: JSON.stringify(groupedNavigation) }
        : system,
    ),
  });
  await page.goto("/apps/dwh/data-validation");
  await page.getByRole("button", { name: "Open application menu", exact: true }).click();
  const menu = page.getByRole("dialog", { name: "Application menu", exact: true });
  for (const label of ["Documents & Support", "Administration", "Surveillance"]) {
    await expect(menu.getByRole("region", { name: label, exact: true })).toHaveCount(0);
  }
  await menu.getByRole("searchbox").fill("documents & support");
  await expect(menu.getByText("No matching applications")).toBeVisible();
  await expect(menu.getByRole("status")).toContainText("0 applications");
  await menu.getByRole("button", { name: "Clear search", exact: true }).click();
  await expect(menu.getByRole("region", { name: "Data & Reporting", exact: true })).toBeVisible();
});

test("grouped external applications retain their new-tab launch behavior", async ({ page }) => {
  await page.addInitScript(() => {
    globalThis.window.open = (...args) => {
      globalThis.window.__lastOpenedApplication = args;
      return null;
    };
  });
  await fixture(page, groupedUser);
  await page.goto("/apps/dwh/data-validation");
  await page.getByRole("button", { name: "Open application menu", exact: true }).click();
  const menu = page.getByRole("dialog", { name: "Application menu", exact: true });
  await menu.getByRole("searchbox").fill("research");
  await menu.getByRole("link", { name: "Open Research Library in a new tab", exact: true }).click();
  expect(await page.evaluate(() => globalThis.window.__lastOpenedApplication)).toEqual([
    "https://research.example.invalid/",
    "_blank",
    "noopener,noreferrer",
  ]);
  await expect(page).toHaveURL(/\/apps\/dwh\/data-validation$/);
  await expect(menu).toHaveCount(0);
});

test("the application panel is a tree whose levels line up", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1000 });
  await fixture(page, {
    ...user,
    accessibleSystems: [
      {
        ...user.accessibleSystems[0],
        navigation: JSON.stringify([
          ...JSON.parse(navigation),
          {
            id: "issue-tracking",
            label: "Issue Tracking",
            children: [
              {
                id: "issue-summary",
                label: "Issue Summary",
                path: "/apps/dwh/issue-tracker/dashboard",
              },
            ],
          },
          {
            id: "self-service",
            label: "Self Service",
            children: [
              { id: "timesheet", label: "My Timesheet", path: "/apps/self-service/timesheet" },
              {
                id: "requests",
                label: "eService Requests",
                children: [
                  {
                    id: "service-access",
                    label: "Service Access",
                    path: "/apps/self-service/service-access",
                  },
                  {
                    id: "equipment",
                    label: "Equipment Request",
                    path: "/apps/self-service/equipment",
                  },
                ],
              },
            ],
          },
        ]),
      },
    ],
  });
  await page.goto("/apps/dwh/data-validation");
  const nav = page.getByRole("navigation", { name: "Application navigation" });
  const page_ = (name) => nav.getByRole("link", { name, exact: true });
  const folder = (name) => nav.getByRole("button", { name, exact: true });
  const labelX = async (row) => (await row.locator(".app-nav-tree__label").boundingBox()).x;
  const iconX = async (row) => (await row.locator(".app-nav-tree__icon").boundingBox()).x;
  // Top-level folders start open; deeper ones open when asked.
  await expect(folder("eService Requests")).toHaveAttribute("aria-expanded", "false");
  await folder("eService Requests").click();
  const levels = [
    [page_("Data Validation"), folder("Issue Tracking"), folder("Self Service")],
    [page_("Issue Summary"), page_("My Timesheet"), folder("eService Requests")],
    [page_("Service Access"), page_("Equipment Request")],
  ];
  // Every row of a level shares its icon and label columns, folders and pages alike,
  // and each level indents by one column: a folder's items sit under its icon.
  const columns = [];
  for (const rows of levels) {
    const [first] = rows;
    const label = await labelX(first);
    const icon = await iconX(first);
    for (const row of rows) {
      expect(Math.abs((await labelX(row)) - label)).toBeLessThan(1);
      expect(Math.abs((await iconX(row)) - icon)).toBeLessThan(1);
    }
    columns.push({ label, icon });
  }
  for (let level = 1; level < columns.length; level += 1) {
    expect(Math.abs(columns[level].label - columns[level - 1].label - 20)).toBeLessThan(1);
  }
  const bounds = await nav.boundingBox();
  for (const row of levels.flat()) {
    const box = await row.boundingBox();
    expect(box.x + box.width).toBeLessThanOrEqual(bounds.x + bounds.width + 1);
  }
});

for (const sidePanelDocking of [true, false]) {
  test(`account panel respects desktop docking configuration (${sidePanelDocking})`, async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.emulateMedia({ reducedMotion: "reduce" });
    await fixture(page);
    await page.route("**/config.js", async (route) => {
      const response = await route.fetch();
      const body = await response.text();
      await route.fulfill({
        response,
        body: `${body}\nwindow.__APP_CONFIG__.sidePanelDocking = ${sidePanelDocking};`,
      });
    });
    await page.goto("/apps/dwh/data-validation");

    const main = page.locator(".user-layout #main-content");
    const profile = page.getByRole("button", { name: "Signed in as shell-reviewer" });
    await expect(main).toBeVisible();
    const initialWidth = (await main.boundingBox()).width;
    await profile.click();

    const panel = page.getByRole("dialog", { name: "Your account", exact: true });
    await expect(panel.getByRole("button", { name: "Close panel", exact: true })).toBeFocused();
    if (sidePanelDocking) {
      await expect(panel).not.toHaveAttribute("aria-modal", "true");
      const content = await main.boundingBox();
      expect(content.width).toBeLessThan(initialWidth);
      expect(content.x + content.width).toBeLessThanOrEqual((await panel.boundingBox()).x);
    } else {
      await expect(panel).toHaveAttribute("aria-modal", "true");
      expect((await main.boundingBox()).width).toBe(initialWidth);
    }

    await page.keyboard.press("Escape");
    await expect(profile).toBeFocused();
    expect((await main.boundingBox()).width).toBe(initialWidth);
  });
}

test("collapsed admin navigation keeps an accessible icon rail and restores its width", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const failures = await fixture(page);
  await page.goto("/admin");
  const nav = page.getByRole("navigation", { name: "Admin navigation" });
  const expanded = await nav.boundingBox();
  await nav.getByRole("button", { name: "Collapse navigation", exact: true }).click();
  await expect(nav).toBeVisible();
  await expect(nav).toHaveClass(/admin-layout__sidenav--collapsed/);
  await expect(nav).toHaveCSS("width", "76px");
  await expect(page.locator(".admin-layout__brand-logo")).toBeVisible();
  await expect(page.locator(".admin-layout__brand-logo")).toHaveCount(1);
  await expect(nav.locator("img")).toHaveCount(0);
  const arrow = await nav
    .getByRole("button", { name: "Expand navigation", exact: true })
    .boundingBox();
  const collapsedBounds = await nav.boundingBox();
  expect(arrow.y + arrow.height).toBeGreaterThanOrEqual(
    collapsedBounds.y + collapsedBounds.height - 2,
  );
  const clients = nav.getByRole("link", { name: "Clients", exact: true });
  await expect(clients).toHaveAttribute("title", "Clients");
  await expect(clients.locator("svg")).toBeVisible();
  await clients.focus();
  await expect(clients).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/admin\/clients$/);
  await expect(clients).toHaveAttribute("aria-current", "page");
  await expect(nav).toHaveCSS("width", "76px");
  await page.reload();
  await expect(nav).toHaveCSS("width", "76px");
  const rail = await nav.boundingBox();
  const content = await page.locator(".admin-layout__content-shell").boundingBox();
  expect(rail.x).toBe(0);
  expect(content.x).toBeGreaterThanOrEqual(rail.width);
  await page.screenshot({ path: "/tmp/moh-admin-icon-rail.png" });
  await nav.getByRole("button", { name: "Expand navigation", exact: true }).click();
  await expect(nav).not.toHaveClass(/admin-layout__sidenav--collapsed/);
  await expect.poll(async () => (await nav.boundingBox()).width).toBe(expanded.width);
  await expect(nav.locator(".admin-layout__sidenav-heading")).toBeVisible();
  expect(failures).toEqual([]);
});

test("application panel lists permitted nested pages and keeps the rail beside them", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const account = {
    ...user,
    accessibleSystems: [
      {
        ...user.accessibleSystems[0],
        navigation: JSON.stringify([
          ...JSON.parse(navigation),
          {
            id: "reference",
            label: "Reference",
            children: [
              {
                id: "reference-library",
                label: "Reference Library",
                path: "/apps/reference-registers/library",
                permission: "documents:read",
              },
              {
                id: "private-reference",
                label: "Restricted Reference",
                path: "/apps/reference-registers/private",
                permission: "ungranted:read",
              },
            ],
          },
        ]),
      },
    ],
  };
  const failures = await fixture(page, account);
  await page.goto("/apps/dwh/data-validation");
  const rail = page.getByRole("navigation", { name: "Applications" });
  const nav = page.getByRole("navigation", { name: "Application navigation" });
  await expect(rail.getByRole("link", { name: "Data & Stats" })).toHaveAttribute(
    "aria-current",
    "page",
  );
  // Nested pages the user may open are listed under their group; others are not.
  await expect(nav.getByText("Reference", { exact: true })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Reference Library", exact: true })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Restricted Reference", exact: true })).toHaveCount(0);
  const destination = nav.getByRole("link", { name: "Data Visualizer", exact: true });
  await destination.focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/apps\/dwh\/data-visualizer$/);
  await expect(destination).toHaveAttribute("aria-current", "page");
  await expect(rail).toHaveCSS("width", "88px");
  const panel = await nav.boundingBox();
  const content = await page.locator(".user-layout__content-shell").boundingBox();
  expect(content.x).toBeGreaterThanOrEqual(panel.x + panel.width - 1);
  await expect(rail.locator("img")).toHaveCount(0);
  await page.reload();
  await expect(destination).toHaveAttribute("aria-current", "page");
  expect(failures).toEqual([]);
});
