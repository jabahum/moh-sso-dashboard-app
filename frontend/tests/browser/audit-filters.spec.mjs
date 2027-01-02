// The Audit logs filters: the date range includes its last day, a partial user
// ID is not sent, actor and module reach the API, the action list follows the
// window, and a refused export says why.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "audit-admin",
  firstName: "Audit",
  email: "audit@example.invalid",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "systems:launch", "audit:read"],
  systems: [],
  accessibleSystems: [],
};

const event = {
  id: "5d2b9e10-1c3a-4f5e-8d7c-6b5a4f3e2d1c",
  createdAt: "2026-12-28T09:30:00Z",
  action: "auth.login",
  username: "jdoe",
  userId: "11111111-2222-3333-4444-555555555555",
  success: false,
  metadata: { success: false, ip: "10.0.0.9" },
};

async function fixture(page, { exportStatus = 200, listFailures = 0 } = {}) {
  let failuresLeft = listFailures;
  const errors = [];
  const listRequests = [];
  const actionRequests = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const url = new URL(route.request().url());
    const path = url.pathname;
    if (path.endsWith("/admin/audit-logs/actions")) {
      actionRequests.push(Object.fromEntries(url.searchParams));
      await route.fulfill({ json: { success: true, data: { actions: [event.action] } } });
      return;
    }
    if (path.endsWith("/admin/audit-logs/systems")) {
      await route.fulfill({ json: { success: true, data: { systems: [] } } });
      return;
    }
    if (path.endsWith("/admin/audit-logs/export")) {
      if (exportStatus === 200) {
        await route.fulfill({ body: "created_at\n", contentType: "text/csv" });
      } else {
        await route.fulfill({
          status: exportStatus,
          json: {
            success: false,
            error: {
              code: "EXPORT_TOO_LARGE",
              message:
                "More than 100000 events match. Narrow the dates or filters and export again.",
            },
          },
        });
      }
      return;
    }
    if (path.endsWith("/admin/audit-logs")) {
      listRequests.push(Object.fromEntries(url.searchParams));
      if (failuresLeft > 0) {
        failuresLeft -= 1;
        await route.fulfill({
          status: 500,
          json: {
            success: false,
            error: { code: "INTERNAL_ERROR", message: "Failed to list audit logs" },
          },
        });
        return;
      }
      await route.fulfill({
        json: { success: true, data: { items: [event], has_more: false, next_cursor: {} } },
      });
      return;
    }
    const data = path.endsWith("/auth/me")
      ? { user: admin }
      : path.includes("unread")
        ? { count: 0 }
        : path.includes("/metrics/overview")
          ? { total_events: 1, total_failures: 1, failed_logins: 1, successful_logins: 0 }
          : [];
    await route.fulfill({ json: { success: true, data } });
  });
  return { errors, listRequests, actionRequests };
}

test("the row menu opens without selecting the row", async ({ page }) => {
  const { errors } = await fixture(page);
  await page.goto("/admin/audit-logs");
  const row = page.getByRole("row").filter({ hasText: "5d2b9e10" });
  await row.getByRole("button", { name: /options|actions/i }).click();
  await expect(page.getByRole("menuitem", { name: "View details" })).toBeVisible();
  expect(errors).toEqual([]);
});

test("the action list follows the window", async ({ page }) => {
  const { errors, actionRequests, listRequests } = await fixture(page);
  await page.goto("/admin/audit-logs");
  await expect.poll(() => listRequests.length).toBeGreaterThan(0);
  await expect.poll(() => actionRequests.at(-1)?.from).toBe(listRequests.at(-1).from);
  expect(actionRequests.at(-1).to).toBe(listRequests.at(-1).to);
  expect(errors).toEqual([]);
});

test("the date range includes its last day", async ({ page }) => {
  const { errors, listRequests } = await fixture(page);
  await page.goto("/admin/audit-logs");
  await expect.poll(() => listRequests.length).toBeGreaterThan(0);
  await page.getByLabel("From date").click();
  const calendar = page.locator(".flatpickr-calendar.open");
  const days = calendar.locator(".flatpickr-day:not(.prevMonthDay):not(.nextMonthDay)");
  await days.filter({ hasText: /^10$/ }).click();
  await days.filter({ hasText: /^11$/ }).click();
  // Two days picked: the window covers both, ending at the start of the 12th.
  await expect
    .poll(() => {
      const last = listRequests.at(-1);
      return (Date.parse(last.to) - Date.parse(last.from)) / 86400000;
    })
    .toBe(2);
  // The picker shows the picked days, and showing them does not move the window.
  await expect(page.getByLabel("To date")).toHaveValue(/\/11\//);
  const settled = listRequests.length;
  await page.waitForTimeout(500);
  expect(listRequests.length).toBe(settled);
  expect(errors).toEqual([]);
});

test("a partial user ID is not sent, and a full one is", async ({ page }) => {
  const { errors, listRequests } = await fixture(page);
  await page.goto("/admin/audit-logs");
  await expect.poll(() => listRequests.length).toBeGreaterThan(0);
  const userId = page.getByRole("searchbox", { name: "User ID" });
  await userId.fill("11111111-2222");
  await page.waitForTimeout(500);
  expect(listRequests.some((request) => request.user_id)).toBe(false);
  await expect(page.getByText("Failed to load audit logs")).toHaveCount(0);
  await userId.fill(event.userId);
  await expect.poll(() => listRequests.at(-1)?.user_id).toBe(event.userId);
  expect(errors).toEqual([]);
});

test("actor and module filters reach the API", async ({ page }) => {
  const { errors, listRequests } = await fixture(page);
  await page.goto("/admin/audit-logs");
  await page.getByRole("searchbox", { name: "Actor" }).fill("jdo");
  await expect.poll(() => listRequests.at(-1)?.actor).toBe("jdo");
  await page.getByRole("combobox", { name: "Module" }).fill("auth");
  await expect.poll(() => listRequests.at(-1)?.module).toBe("auth");
  expect(errors).toEqual([]);
});

test("a refused export shows the server's reason", async ({ page }) => {
  const { errors } = await fixture(page, { exportStatus: 400 });
  await page.goto("/admin/audit-logs");
  await page.locator(".audit-log-filters .cds--overflow-menu").click();
  await page.getByRole("menuitem", { name: "Export filtered CSV" }).click();
  await expect(page.getByText("Audit export failed")).toBeVisible();
  await expect(page.getByText(/More than 100000 events match/)).toBeVisible();
  expect(errors).toEqual([]);
});

test("retry moves the window's end forward", async ({ page }) => {
  const { errors, listRequests } = await fixture(page, { listFailures: 1 });
  await page.goto("/admin/audit-logs");
  await page.getByRole("button", { name: "Retry" }).click();
  await expect.poll(() => listRequests.length).toBeGreaterThan(1);
  expect(Date.parse(listRequests.at(-1).to)).toBeGreaterThan(Date.parse(listRequests[0].to));
  await expect(page.getByRole("row").filter({ hasText: "5d2b9e10" })).toBeVisible();
  expect(errors).toEqual([]);
});

test("the IP filter waits for typing to pause", async ({ page }) => {
  const { errors, listRequests } = await fixture(page);
  await page.goto("/admin/audit-logs");
  await expect.poll(() => listRequests.length).toBeGreaterThan(0);
  await page
    .getByRole("searchbox", { name: "IP address" })
    .pressSequentially("10.0.0.9", { delay: 20 });
  await expect.poll(() => listRequests.at(-1)?.ip).toBe("10.0.0.9");
  expect(listRequests.filter((request) => request.ip).length).toBe(1);
  expect(errors).toEqual([]);
});

test("a user ID in the link filters the list", async ({ page }) => {
  const { errors, listRequests } = await fixture(page);
  await page.goto(`/admin/audit-logs?user_id=${event.userId}`);
  await expect.poll(() => listRequests.at(-1)?.user_id).toBe(event.userId);
  await expect(page.getByRole("searchbox", { name: "User ID" })).toHaveValue(event.userId);
  expect(errors).toEqual([]);
});
