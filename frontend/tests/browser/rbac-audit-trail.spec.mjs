import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "rbac-admin",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "rbac:read", "rbac:write", "systems:read"],
  systems: [],
  accessibleSystems: [],
  emailVerified: true,
  requirePwdChange: false,
};

const system = {
  clientId: "alerts",
  displayName: "Alerts Manager",
  enabled: true,
  lifecycleStatus: "active",
};

const event = {
  id: "9d1f0e52-0000-4000-8000-000000000001",
  actorUserId: "",
  action: "rbac.sync_applied",
  resourceType: "sync",
  resourceId: "live-keycloak",
  systemClientId: "",
  roleName: "",
  permissionKey: "",
  details: { systemsSynced: 14 },
  createdAt: "2026-12-13 13:33:45+00",
};

async function openAuditTrail(page, answer) {
  const requests = [];
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const url = new URL(route.request().url());
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (url.pathname.endsWith("/auth/me")) return ok({ user: admin });
    if (url.pathname.endsWith("/admin/rbac/systems")) return ok([system]);
    if (url.pathname.endsWith("/admin/rbac/systems/alerts"))
      return ok({ ...system, roles: [], accessRoles: [] });
    if (url.pathname.endsWith("/admin/rbac/audit")) {
      requests.push(url.search);
      return answer(route, url);
    }
    if (url.pathname.includes("unread")) return ok({ count: 0 });
    return ok([]);
  });
  await page.goto("/admin/rbac");
  const main = page.locator("#main-content");
  await main.getByRole("button", { name: /Portal-wide/ }).click();
  await main.getByRole("tab", { name: "Governance", exact: true }).click();
  await main.getByRole("tab", { name: "Audit trail", exact: true }).click();
  return { main, requests };
}

// The filters fill the box in one row, a half-typed date is never sent, and a
// complete one is.
test("Audit trail filters sit in a row and send only complete dates", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const { main, requests } = await openAuditTrail(page, (route) =>
    route.fulfill({ json: { success: true, data: [event] } }),
  );
  await expect(main.getByText("rbac.sync_applied")).toBeVisible();

  // Several fields share the first row instead of one stacked column.
  const actorBox = await main.getByRole("textbox", { name: "Actor user ID" }).boundingBox();
  const permissionBox = await main.getByRole("textbox", { name: "Permission" }).boundingBox();
  expect(Math.abs(actorBox.y - permissionBox.y)).toBeLessThan(4);
  expect(permissionBox.x).toBeGreaterThan(actorBox.x + actorBox.width);

  const from = main.getByRole("textbox", { name: "From" });

  await from.fill("2026-0");
  await expect(main.getByText("Use a date (2026-06-01) or a date and time")).toBeVisible();
  await from.fill("2026-06-01");
  await expect.poll(() => requests.at(-1)).toContain("from=2026-06-01");
  expect(requests.some((search) => search.includes("2026-0&") || search.endsWith("2026-0"))).toBe(
    false,
  );
  expect(errors).toEqual([]);
});

// A failure shows the server's reason, and the table doesn't claim there are no
// events.
test("Audit trail shows why it failed to load", async ({ page }) => {
  const { main } = await openAuditTrail(page, (route) =>
    route.fulfill({
      status: 500,
      json: {
        success: false,
        error: { code: "LIST_RBAC_AUDIT_FAILED", message: "request failed" },
      },
    }),
  );
  await expect(main.getByText("Unable to load RBAC audit trail")).toBeVisible();
  await expect(
    main.getByText("The server could not read the audit trail.", { exact: false }),
  ).toBeVisible();
  await expect(main.getByText("Audit events did not load")).toBeVisible();
  await expect(main.getByText("No RBAC audit events found")).toHaveCount(0);
});

// Up to 100 events come back; the table shows them a page at a time, and a new
// filter starts again at page 1.
test("Audit trail pages through more events than fit on one page", async ({ page }) => {
  const events = Array.from({ length: 13 }, (_, i) => ({
    ...event,
    id: `9d1f0e52-0000-4000-8000-${String(i + 1).padStart(12, "0")}`,
    resourceId: `run-${i + 1}`,
  }));
  const { main } = await openAuditTrail(page, (route) =>
    route.fulfill({ json: { success: true, data: events } }),
  );
  const rows = main.locator("tbody tr");
  await expect(rows).toHaveCount(10);
  await main.getByRole("button", { name: "Next page" }).click();
  await expect(rows).toHaveCount(3);
  await expect(main.getByText("sync: run-13")).toBeVisible();

  await main.getByRole("textbox", { name: "Actor user ID" }).fill("someone");
  await expect(rows).toHaveCount(10);
  await expect(main.getByText("sync: run-1", { exact: true })).toBeVisible();
});
