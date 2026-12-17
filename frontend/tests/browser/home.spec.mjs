// The signed-in Home (/apps/home): maintenance banner, assigned issues, notices
// for the person, recently used applications and their access in plain words.
/* global process, window */
import { URL } from "node:url";
import { test, expect } from "@playwright/test";

const masaka = {
  id: "00000000-0000-0000-0000-0000000000a1",
  name: "Masaka district",
  contextType: "DISTRICT",
  isDefault: true,
  isActive: true,
};

const system = (clientId, displayName, extra) => ({
  clientId,
  displayName,
  roles: [],
  displayInLauncher: true,
  displayInSideNav: true,
  ...extra,
});

const systems = [
  system("data-statistics", "Data & Statistics", {
    launchUrl: "/apps/dwh",
    systemType: "platform",
    launchMode: "internal",
    sortOrder: 10,
  }),
  system("clims", "CLIMS", {
    launchUrl: "https://clims.example.invalid/",
    systemType: "external",
    launchMode: "new_tab",
    sortOrder: 30,
  }),
];

const user = {
  id: "00000000-0000-0000-0000-0000000000b1",
  username: "sarah",
  firstName: "Sarah",
  email: "sarah@example.invalid",
  isAdmin: false,
  isUser: true,
  enabled: true,
  realmRoles: [],
  clientRoles: {},
  permissions: [
    "portal:access",
    "systems:launch",
    "metrics:read",
    "data_quality:read",
    "data_quality:write",
    "issue_tracker:read",
    "issue_tracker:write",
  ],
  systems: systems.map((s) => s.clientId),
  accessibleSystems: systems,
  healthContexts: [masaka],
  activeHealthContext: masaka,
};

const day = 86_400_000;
const iso = (offset) => new Date(Date.now() + offset).toISOString();
const announcement = (id, extra) => ({
  id,
  title: id,
  message: "",
  summary: null,
  level: "INFO",
  tag: null,
  link_url: null,
  link_label: null,
  priority: 0,
  is_pinned: false,
  status: "PUBLISHED",
  publish_at: iso(-2 * day),
  published_at: iso(-2 * day),
  expires_at: null,
  audience_type: "ALL_USERS",
  ...extra,
});

const announcements = [
  announcement("CLIMS scheduled maintenance", {
    tag: "Maintenance",
    level: "WARNING",
    summary: "CLIMS is unavailable Sat 20 Dec, 18:00 – Sun 21 Dec, 06:00.",
  }),
  announcement("Data Validation rule changes", { summary: "New rules apply from 18 Dec." }),
  announcement("Expired notice", { expires_at: iso(-day) }),
];

const issues = [
  {
    issue_id: "1",
    issue_code: "ISS-101",
    issue: "ACT dispensed during ACT stock-out",
    program: "Malaria",
    district: "Masaka",
    status: "open",
    priority: "High",
  },
  { issue_id: "2", issue_code: "ISS-102", issue: "Closed already", status: "resolved" },
];

async function fixture(page, { assigned = issues, notices = announcements, config } = {}) {
  const errors = [];
  if (config) {
    await page.route("**/config.js", async (route) => {
      const response = await route.fetch();
      const body = await response.text();
      await route.fulfill({
        response,
        body: `${body}\nObject.assign(window.__APP_CONFIG__, ${JSON.stringify(config)});`,
      });
    });
  }
  const issueQueries = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const url = new URL(route.request().url());
    const path = url.pathname;
    let data = [];
    if (path.endsWith("/auth/me")) data = { user };
    else if (path.endsWith("/me/health-contexts")) data = { healthContexts: [masaka] };
    else if (path.endsWith("/announcements/me")) data = notices;
    else if (path.endsWith("/issues")) {
      issueQueries.push(url.searchParams.get("assigned_to"));
      data = assigned;
    } else if (path.includes("unread")) data = { count: 0 };
    await route.fulfill({ json: { success: true, data } });
  });
  return { errors, issueQueries };
}

const shot = (page, name) =>
  process.env.HOME_SCREENSHOTS
    ? page.screenshot({ path: `${process.env.HOME_SCREENSHOTS}/${name}.png`, fullPage: true })
    : Promise.resolve();

for (const width of [1440, 390]) {
  test(`home shows what needs the person, notices and access at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.addInitScript(
      (entries) => window.localStorage.setItem("moh.home.recentApps", JSON.stringify(entries)),
      [{ id: "clims", at: Date.now() - 60_000 }],
    );
    const { errors, issueQueries } = await fixture(page);
    await page.goto("/apps");

    await expect(page).toHaveURL(/\/apps\/home$/);
    await expect(page.getByRole("heading", { level: 1 })).toContainText("Sarah");
    await expect(page.getByText("1 thing needs you today.")).toBeVisible();

    const banner = page.getByRole("status").filter({ hasText: "CLIMS scheduled maintenance" });
    await expect(banner).toBeVisible();

    const action = page.getByRole("listitem").filter({ hasText: "Issue assigned to you" });
    await expect(action).toHaveCount(1);
    await expect(action).toContainText("ACT dispensed during ACT stock-out");
    await expect(action.getByText("High priority")).toBeVisible();
    await expect(action.getByRole("link", { name: "Open issue" })).toHaveAttribute(
      "href",
      /\/apps\/dwh\/issue-tracker\/issues\?issueCode=ISS-101$/,
    );
    expect(issueQueries).toContain(user.email);

    await expect(page.getByRole("link", { name: "Data Validation rule changes" })).toBeVisible();
    await expect(page.getByText("Expired notice")).toHaveCount(0);
    await expect(page.getByRole("link", { name: "All announcements" })).toHaveAttribute(
      "href",
      /\/apps\/news$/,
    );

    await expect(page.getByRole("button", { name: /CLIMS\s*Opened today/ })).toBeVisible();

    const access = page.getByRole("complementary", { name: "Your applications and access" });
    await expect(access.getByText("Masaka district")).toBeVisible();
    for (const ability of [
      "View Masaka dashboards",
      "Run and review data checks",
      "Report and track issues",
      "Open CLIMS",
    ]) {
      await expect(access.getByRole("listitem").filter({ hasText: ability })).toBeVisible();
    }

    // One account button: the initials avatar, named as the old icon button was.
    const account = page.getByRole("button", { name: "Signed in as sarah" });
    await expect(account).toHaveCount(1);
    await expect(account).toHaveText("SA");
    if (width === 1440) {
      await expect(page.getByText("Context", { exact: true })).toBeVisible();
      await expect(
        page.getByRole("navigation", { name: "Applications" }).getByRole("link", { name: "Home" }),
      ).toHaveAttribute("aria-current", "page");
    }
    await shot(page, `home-${width}`);
    expect(errors).toEqual([]);
  });
}

test("home is calm when nothing is assigned and nothing was used yet", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { errors } = await fixture(page, { assigned: [] });
  await page.goto("/apps/home");
  await expect(page.getByText("Nothing needs your action right now.")).toBeVisible();
  await expect(page.getByText(/You're all caught up/)).toBeVisible();
  await expect(page.getByText("Applications you open will appear here.")).toBeVisible();
  await shot(page, "home-empty");
  expect(errors).toEqual([]);
});

test("sample data fills the panels the portal has no data for yet", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { errors } = await fixture(page, {
    assigned: [],
    notices: [],
    config: { homeSampleData: true },
  });
  await page.goto("/apps/home");

  await expect(page.getByRole("status")).toContainText("CLIMS will be unavailable");
  await expect(page.getByText("3 things need you today.")).toBeVisible();

  const rows = page.getByRole("region", { name: "Needs your action" }).getByRole("listitem");
  await expect(rows).toHaveCount(3);
  await expect(rows.nth(0)).toContainText("Flagged records in Masaka district");
  await expect(rows.nth(0)).toContainText("Overdue");
  await expect(rows.nth(0).getByRole("link", { name: "Review flags" })).toBeVisible();
  await expect(rows.nth(1)).toContainText("Due in 2 days");
  await expect(rows.nth(2)).toContainText("Approved, not active yet");

  await expect(page.getByText("Affects: CLIMS")).toBeVisible();
  await expect(page.getByText("Affects: Data & Statistics")).toBeVisible();
  await expect(page.getByRole("button", { name: /CLIMS\s*Maintenance on/ })).toBeVisible();

  const access = page.getByRole("complementary", { name: "Your applications and access" });
  await expect(access.getByText("Partner Portal, approved, not switched on yet")).toBeVisible();
  await expect(access.getByRole("link", { name: "Request more access" })).toBeVisible();
  await shot(page, "home-sample");
  expect(errors).toEqual([]);
});

test("without the switch no sample data is shown", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await fixture(page, { assigned: [], notices: [] });
  await page.goto("/apps/home");
  await expect(page.getByText("You're all caught up", { exact: false })).toBeVisible();
  await expect(page.getByText("Flagged records in Masaka district")).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Request more access" })).toHaveCount(0);
});
