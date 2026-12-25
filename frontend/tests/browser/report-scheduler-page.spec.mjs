// The Report Scheduler page: summary tiles shared with the admin console, the
// health details panel, and the shortcuts from the tiles and empty states.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const user = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "scheduler-admin",
  enabled: true,
  emailVerified: true,
  isAdmin: true,
  isUser: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: [
    "portal:access",
    "systems:launch",
    "report_scheduler:read",
    "report_scheduler:create",
    "report_scheduler:update",
    "report_scheduler:execute",
    "report_scheduler:history",
  ],
  systems: ["data-statistics"],
  accessibleSystems: [],
};

const schedule = (id, reportName, enabled) => ({
  id,
  healthBiReportId: `bi-${id}`,
  reportName,
  frequency: "weekly",
  timezone: "Africa/Kampala",
  periodStrategy: "previous_week",
  parameters: {},
  outputFormat: "pdf",
  outputConfig: {},
  timing: { timeOfDay: "08:00" },
  healthContext: {},
  recipients: [],
  enabled,
  createdBy: user.id,
  createdAt: "2026-12-20T08:00:00Z",
  updatedAt: "2026-12-20T08:00:00Z",
  nextRunAt: enabled ? "2026-12-28T05:00:00Z" : undefined,
});

const busyOverview = {
  enabledSchedules: 2,
  executions24h: 8,
  completed24h: 6,
  failed24h: 2,
  retryingNow: 1,
  deliveryFailures24h: 1,
  successRate24h: 75,
  executionStatuses: [
    { status: "completed", count: 6 },
    { status: "failed", count: 2 },
  ],
  deliveryStatuses: [{ status: "sent", count: 11 }],
  recentFailures: [],
  workerLastHeartbeatAt: "2026-12-25T16:17:00Z",
  workerHealthy: true,
  generatedAt: "2026-12-25T16:17:30Z",
};

async function schedulerPage(page, { overview, schedules }) {
  const errors = [];
  const executionRequests = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const url = new URL(route.request().url());
    const path = url.pathname.replace(/.*\/api\/v1/, "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path === "/auth/me") return ok({ user });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/report-scheduler")
      return ok({
        name: "Report Scheduler",
        status: "ready",
        schedulingEnabled: true,
        healthBiEnabled: true,
        healthContext: {},
      });
    if (path === "/report-scheduler/overview") return ok(overview);
    if (path === "/report-scheduler/schedules") {
      const enabled = url.searchParams.get("enabled");
      const rows = schedules.filter((row) => enabled === null || String(row.enabled) === enabled);
      return ok(rows);
    }
    if (path === "/report-scheduler/executions") {
      executionRequests.push(Object.fromEntries(url.searchParams));
      return ok([]);
    }
    return ok([]);
  });
  await page.goto("/apps/dwh/report-scheduler");
  const main = page.locator("#main-content");
  await expect(main.getByRole("heading", { name: "Report Scheduler", exact: true })).toBeVisible();
  return { errors, executionRequests, main };
}

test("the summary uses the shared stat tiles and links to failed runs", async ({ page }) => {
  const { errors, executionRequests, main } = await schedulerPage(page, {
    overview: busyOverview,
    schedules: [
      schedule("s1", "Weekly malaria summary", true),
      schedule("s2", "Monthly HMIS completeness", true),
      schedule("s3", "Quarterly TB cohort", false),
    ],
  });

  const tiles = main.getByRole("group", { name: "Scheduler summary" });
  await expect(tiles.locator(".moh-stat-tile")).toHaveCount(4);
  await expect(tiles).toContainText("Healthy");
  await expect(tiles).toContainText("1 paused");
  await expect(tiles).toContainText("2 failed · 1 retrying now");
  await expect(tiles).toContainText("75%");

  await tiles.getByRole("button", { name: "View failed runs" }).click();
  await expect(main.getByRole("tab", { name: "Execution history" })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(main.getByLabel("Execution status")).toHaveValue("failed");
  await expect.poll(() => executionRequests.at(-1)?.status).toBe("failed");

  await tiles.getByRole("button", { name: "View health details" }).click();
  const panel = page.getByRole("dialog", { name: "Scheduler health" });
  await expect(panel).toContainText("Runs by status");
  await expect(panel).toContainText("Completed");
  await expect(panel).toContainText("Deliveries by status");
  expect(errors).toEqual([]);
});

test("with no runs the success rate is not shown as 0%, and empty states offer the next step", async ({
  page,
}) => {
  const { errors, main } = await schedulerPage(page, {
    overview: {
      ...busyOverview,
      enabledSchedules: 0,
      executions24h: 0,
      completed24h: 0,
      failed24h: 0,
      retryingNow: 0,
      deliveryFailures24h: 0,
      successRate24h: 0,
      executionStatuses: [],
      deliveryStatuses: [],
    },
    schedules: [],
  });

  const tiles = main.getByRole("group", { name: "Scheduler summary" });
  await expect(tiles).toContainText("No runs in the last 24 hours");
  await expect(tiles).not.toContainText("0%");
  await expect(tiles.getByRole("button", { name: "View failed runs" })).toHaveCount(0);

  // Create schedule sits in the page header and in the empty table.
  await expect(main.getByRole("button", { name: "Create schedule" })).toHaveCount(2);
  await main.getByLabel("Schedule state").selectOption("paused");
  await expect(main.getByText("No matching schedules")).toBeVisible();
  await main
    .locator(".report-scheduler__empty")
    .getByRole("button", { name: "Clear filters" })
    .click();
  await expect(main.getByLabel("Schedule state")).toHaveValue("all");
  await expect(main.getByRole("button", { name: "Refresh schedules" })).toBeVisible();
  expect(errors).toEqual([]);
});
