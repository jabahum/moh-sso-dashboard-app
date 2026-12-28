// Events connected systems send through the platform API: the list names the
// system and the person, the System and Source filters reach the API, and the
// event panel shows what the system reported.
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

const systemEvent = {
  id: "7f0c1a52-3d4e-4b6f-9a1c-2e3f4a5b6c7d",
  createdAt: "2026-12-28T09:30:00Z",
  action: "clims.requisition.approved",
  username: "jdoe",
  clientId: "clims",
  success: false,
  metadata: {
    source: "application",
    client_id: "clims",
    oauth_client_id: "clims-platform",
    event_id: "req-42:approved",
    occurred_at: "2026-12-28T09:30:00Z",
    received_at: "2026-12-28T09:30:02Z",
    outcome: "failure",
    success: false,
    username: "jdoe",
    resource_type: "requisition",
    resource_id: "REQ-42",
    details: { reason: "Over budget", token: "should-never-show" },
  },
};

async function fixture(page) {
  const errors = [];
  const auditRequests = [];
  const systemRequests = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const url = new URL(route.request().url());
    const path = url.pathname;
    if (path.endsWith("/admin/audit-logs/actions")) {
      await route.fulfill({ json: { success: true, data: { actions: [systemEvent.action] } } });
      return;
    }
    if (path.endsWith("/admin/audit-logs/systems")) {
      systemRequests.push(Object.fromEntries(url.searchParams));
      await route.fulfill({
        json: {
          success: true,
          data: {
            systems: [
              { id: "clims", connected: true },
              { id: "dashboard-web", connected: false },
            ],
          },
        },
      });
      return;
    }
    if (path.endsWith("/admin/audit-logs")) {
      auditRequests.push(Object.fromEntries(url.searchParams));
      await route.fulfill({
        json: { success: true, data: { items: [systemEvent], has_more: false, next_cursor: {} } },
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
  return { errors, auditRequests, systemRequests };
}

test("the list names the system and the person, and the filters reach the API", async ({
  page,
}) => {
  const { errors, auditRequests, systemRequests } = await fixture(page);
  await page.goto("/admin/audit-logs");

  const row = page.getByRole("row").filter({ hasText: "7f0c1a52" });
  await expect(row).toContainText("clims");
  await expect(row).toContainText("jdoe");
  await expect(page.getByRole("columnheader", { name: "System" })).toBeVisible();
  // The system list follows the page's time window.
  await expect.poll(() => systemRequests.at(-1)?.from).toBeTruthy();

  await page.getByRole("combobox", { name: "Source" }).click();
  await page.getByRole("option", { name: "Connected systems" }).click();
  await expect.poll(() => auditRequests.at(-1)?.source).toBe("application");

  await page.getByRole("combobox", { name: "System" }).click();
  await page.getByRole("option", { name: "clims (connected)" }).click();
  await expect.poll(() => auditRequests.at(-1)?.client_id).toBe("clims");
  expect(errors).toEqual([]);
});

test("the panel shows what the connected system reported", async ({ page }) => {
  const { errors, auditRequests } = await fixture(page);
  await page.goto("/admin/audit-logs");
  const row = page.getByRole("row").filter({ hasText: "7f0c1a52" });
  await row.getByRole("checkbox").check({ force: true });
  await row.getByRole("button", { name: /options|actions/i }).click();
  await page.getByRole("menuitem", { name: "View details" }).click();
  const panel = page.locator(".audit-log-panel");
  await expect(panel).toBeVisible();

  const sent = panel.getByRole("region", { name: "Sent by a connected system" });
  await expect(sent.getByText("req-42:approved")).toBeVisible();
  await expect(sent.getByText("requisition REQ-42")).toBeVisible();
  await expect(sent.getByText("clims-platform")).toBeVisible();

  const details = panel.getByRole("region", { name: "Details" });
  await expect(details.getByText("Over budget")).toBeVisible();
  await expect(panel.getByText("should-never-show")).toHaveCount(0);

  await panel.getByRole("button", { name: "Events from this system" }).click();
  await expect(page.getByRole("dialog", { name: "Audit event" })).toHaveCount(0);
  await expect.poll(() => auditRequests.at(-1)?.client_id).toBe("clims");
  expect(errors).toEqual([]);
});
