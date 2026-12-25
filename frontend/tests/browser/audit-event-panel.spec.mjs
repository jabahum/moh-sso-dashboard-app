// The audit event panel: an API call reads as "GET /api/v1/issues" with its
// outcome, empty fields stay out, secrets stay redacted, and the panel can
// narrow the list to the same person.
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

const actorId = "1046d7e0-e482-406c-ba1d-7665c7918a4d";

const apiCall = {
  id: "3539e636-7be2-4328-82dd-b427ef7f8d33",
  createdAt: "2026-12-25T09:21:00Z",
  action: "API_CALL:/api/v1/issues",
  username: "admin",
  userId: actorId,
  metadata: {
    request_id: "9d484be5-b092-4334-aa12-c7290070192a",
    correlation_id: "9d484be5-b092-4334-aa12-c7290070192a",
    method: "GET",
    status: 500,
    ip: "172.18.0.3",
    latency_ms: 5,
    user_agent:
      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36",
    access_token: "should-never-show",
  },
};

async function fixture(page) {
  const errors = [];
  const auditRequests = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const url = new URL(route.request().url());
    const path = url.pathname;
    if (path.endsWith("/admin/audit-logs/actions")) {
      await route.fulfill({ json: { success: true, data: { actions: [apiCall.action] } } });
      return;
    }
    if (path.endsWith("/admin/audit-logs")) {
      auditRequests.push(Object.fromEntries(url.searchParams));
      await route.fulfill({
        json: { success: true, data: { items: [apiCall], has_more: false, next_cursor: {} } },
      });
      return;
    }
    const data = path.endsWith("/auth/me")
      ? { user: admin }
      : path.includes("unread")
        ? { count: 0 }
        : path.includes("/metrics/overview")
          ? { total_events: 1, total_failures: 1, failed_logins: 0, successful_logins: 0 }
          : [];
    await route.fulfill({ json: { success: true, data } });
  });
  return { errors, auditRequests };
}

async function openEvent(page) {
  await page.goto("/admin/audit-logs");
  const row = page.getByRole("row").filter({ hasText: "3539e636" });
  await row.getByRole("checkbox").check({ force: true });
  await row.getByRole("button", { name: /options|actions/i }).click();
  await page.getByRole("menuitem", { name: "View details" }).click();
  const panel = page.locator(".audit-log-panel");
  await expect(panel).toBeVisible();
  return panel;
}

test("an API call reads as its method and route with its outcome", async ({ page }) => {
  const { errors } = await fixture(page);
  const panel = await openEvent(page);

  await expect(panel.getByRole("heading", { level: 3 })).toHaveText("GET /api/v1/issues");
  await expect(panel.getByText("API call", { exact: true })).toBeVisible();
  await expect(panel.getByLabel("Outcome")).toContainText("500 Server error");
  await expect(panel.getByLabel("Outcome")).toContainText("5 ms");

  const request = panel.getByRole("region", { name: "Request" });
  await expect(request.getByText("/api/v1/issues", { exact: true })).toBeVisible();
  // One request ID; the identical correlation ID is not repeated.
  await expect(request.getByText("Correlation ID")).toHaveCount(0);

  const who = panel.getByRole("region", { name: "Who" });
  await expect(who.getByText("Chrome 158 on macOS")).toBeVisible();
  // No client or location was recorded, so neither takes a row.
  await expect(who.getByText("Client", { exact: true })).toHaveCount(0);
  await expect(who.getByText("Location", { exact: true })).toHaveCount(0);

  // The panel has a single close button: the side panel's own.
  await expect(panel.getByRole("button", { name: "Close" })).toHaveCount(0);

  // Secrets stay out of the other details and the raw metadata.
  await expect(panel.getByText("should-never-show")).toHaveCount(0);
  await panel.getByRole("button", { name: "Raw metadata" }).click();
  await expect(panel.locator(".cds--snippet--multi")).toContainText('"access_token": "[redacted]"');
  await expect(panel.locator(".cds--snippet--multi")).toContainText(
    "Chrome/158.0.0.0 Safari/537.36",
  );

  expect(errors).toEqual([]);
});

test("the panel narrows the list to events by the same person", async ({ page }) => {
  const { errors, auditRequests } = await fixture(page);
  const panel = await openEvent(page);

  await panel.getByRole("button", { name: "Events by this person" }).click();
  await expect(page.getByRole("dialog", { name: "Audit event" })).toHaveCount(0);
  await expect(page.getByRole("searchbox", { name: "User ID" })).toHaveValue(actorId);
  await expect.poll(() => auditRequests.at(-1)?.user_id).toBe(actorId);
  expect(errors).toEqual([]);
});
