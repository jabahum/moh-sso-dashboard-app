import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "bulk-admin",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: [
    "portal:access",
    "systems:read",
    "systems:write",
    "notifications:read",
    "notifications:write",
    "rbac:read",
    "rbac:write",
  ],
  accessibleSystems: [],
};

const API = "http://127.0.0.1:5417/ssobackend/api/v1";

test("systems bulk disable saves each system's full details with only enabled changed", async ({
  page,
}) => {
  const details = {
    alpha: {
      clientId: "alpha",
      displayName: "Alpha",
      description: "Kept description",
      ownerEmail: "owner@example.invalid",
      supportUrl: "https://support.example.invalid",
      launchUrl: "/apps/alpha",
      systemType: "platform",
      launchMode: "internal",
      enabled: true,
      roles: [],
      accessRoles: [],
    },
    beta: {
      clientId: "beta",
      displayName: "Beta",
      launchUrl: "https://beta.example.invalid",
      systemType: "external",
      launchMode: "new_tab",
      enabled: true,
      roles: [],
      accessRoles: [],
    },
    gamma: {
      clientId: "gamma",
      displayName: "Gamma",
      systemType: "platform",
      launchMode: "internal",
      enabled: true,
      roles: [],
      accessRoles: [],
    },
  };
  const saves = [];
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const fulfill = (data) => route.fulfill({ json: { success: true, data } });
    if (path.endsWith("/auth/me")) return fulfill({ user: admin });
    if (path.includes("unread")) return fulfill({ count: 0 });
    // The list deliberately omits description/owner/support fields.
    if (path.endsWith("/admin/rbac/systems"))
      return fulfill(
        Object.values(details).map(
          ({ clientId, displayName, enabled, systemType, launchMode }) => ({
            clientId,
            displayName,
            enabled,
            systemType,
            launchMode,
          }),
        ),
      );
    const id = path.match(/\/admin\/rbac\/systems\/([^/]+)$/)?.[1];
    if (id && request.method() === "PUT") {
      const body = request.postDataJSON();
      saves.push({ id, body });
      details[id] = { ...details[id], ...body };
      return fulfill(details[id]);
    }
    if (id) return fulfill(details[id]);
    return fulfill([]);
  });

  await page.goto("/admin/systems");
  const main = page.locator("#main-content");
  await expect(main.getByText("Alpha", { exact: true })).toBeVisible();

  const rowFor = (name) =>
    main.getByRole("row").filter({ has: page.getByText(name, { exact: true }) });
  await rowFor("Alpha").locator("label.cds--checkbox-label").click();
  await rowFor("Beta").locator("label.cds--checkbox-label").click();

  const bar = page.getByRole("group", { name: "System bulk actions" });
  await expect(bar.getByText("2 items selected")).toBeVisible();
  await expect(bar.getByRole("button", { name: "Enable", exact: true })).toBeDisabled();
  await bar.getByRole("button", { name: "Disable", exact: true }).click();

  await expect.poll(() => saves.length).toBe(2);
  const alphaSave = saves.find((save) => save.id === "alpha").body;
  expect(alphaSave.enabled).toBe(false);
  expect(alphaSave.description).toBe("Kept description");
  expect(alphaSave.ownerEmail).toBe("owner@example.invalid");
  expect(alphaSave.supportUrl).toBe("https://support.example.invalid");
  expect(saves.map((save) => save.id).sort()).toEqual(["alpha", "beta"]);
  await expect(bar).toHaveCount(0);

  // Select-all selects every row; Cancel clears the selection.
  await main.locator("thead label.cds--checkbox-label").click();
  await expect(bar.getByText("3 items selected")).toBeVisible();
  await bar.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(bar).toHaveCount(0);
  await expect(main.locator("tbody input[type=checkbox]:checked")).toHaveCount(0);
});

test("systems bulk enable reports the systems that stay off", async ({ page }) => {
  // "reports" is active and switches on; "pilot" is still under review and the
  // server keeps it off.
  const details = {
    reports: { clientId: "reports", displayName: "Reports", lifecycleStatus: "active" },
    pilot: { clientId: "pilot", displayName: "Pilot", lifecycleStatus: "configured" },
  };
  for (const detail of Object.values(details))
    Object.assign(detail, {
      systemType: "platform",
      launchMode: "internal",
      enabled: false,
      roles: [],
      accessRoles: [],
    });
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const fulfill = (data) => route.fulfill({ json: { success: true, data } });
    if (path.endsWith("/auth/me")) return fulfill({ user: admin });
    if (path.includes("unread")) return fulfill({ count: 0 });
    if (path.endsWith("/admin/rbac/systems")) return fulfill(Object.values(details));
    const id = path.match(/\/admin\/rbac\/systems\/([^/]+)$/)?.[1];
    if (id && request.method() === "PUT") {
      const body = request.postDataJSON();
      details[id] = {
        ...details[id],
        ...body,
        enabled: details[id].lifecycleStatus === "active" && body.enabled,
      };
      return fulfill(details[id]);
    }
    if (id) return fulfill(details[id]);
    return fulfill([]);
  });
  await page.goto("/admin/systems");
  const main = page.locator("#main-content");
  await expect(main.getByText("Pilot", { exact: true })).toBeVisible();
  await main.locator("thead label.cds--checkbox-label").click();
  const bar = page.getByRole("group", { name: "System bulk actions" });
  await bar.getByRole("button", { name: "Enable", exact: true }).click();
  await expect(page.getByText("Some systems stay off")).toBeVisible();
  await expect(page.getByText(/1 system\(s\) enabled\. 1 are not active yet/)).toBeVisible();
  await expect(page.getByText("Systems enabled", { exact: true })).toHaveCount(0);
});

test("deliveries bulk retry only retries rows the row menu allows", async ({ page }) => {
  const deliveries = [
    { id: "failed-1", status: "FAILED", recipient: { email: "a@example.invalid" } },
    { id: "sent-1", status: "SENT", recipient: { email: "b@example.invalid" } },
    { id: "failed-2", status: "FAILED", recipient: { email: "c@example.invalid" } },
  ].map((delivery) => ({
    notification_id: "notice-1",
    channel: "email",
    attempts: 1,
    max_attempts: 5,
    created_at: "2026-11-04T06:55:28Z",
    updated_at: "2026-11-04T06:55:28Z",
    ...delivery,
  }));
  const retried = [];
  const cancelled = [];
  await page.route(`${API}/**`, async (route) => {
    const path = new URL(route.request().url()).pathname;
    const fulfill = (data) => route.fulfill({ json: { success: true, data } });
    if (path.endsWith("/auth/me")) return fulfill({ user: admin });
    if (path.includes("unread")) return fulfill({ count: 0 });
    const retry = path.match(/\/deliveries\/([^/]+)\/retry$/)?.[1];
    if (retry) {
      retried.push(retry);
      return fulfill(null);
    }
    const cancel = path.match(/\/deliveries\/([^/]+)\/cancel$/)?.[1];
    if (cancel) {
      cancelled.push(cancel);
      return fulfill(null);
    }
    if (path.endsWith("/deliveries/metrics")) return fulfill({ items: [] });
    if (path.endsWith("/admin/notifications/deliveries"))
      return fulfill({ items: deliveries, total: deliveries.length, limit: 20, offset: 0 });
    return fulfill([]);
  });

  await page.goto("/admin/notifications/deliveries");
  const main = page.locator("#main-content");
  await expect(main.locator("tbody tr")).toHaveCount(3);

  await main.locator("thead label.cds--checkbox-label").click();
  const bar = page.getByRole("group", { name: "Delivery bulk actions" });
  await expect(bar.getByText("3 items selected")).toBeVisible();
  // None of the selected rows can be cancelled (FAILED and SENT are final for cancel).
  await expect(bar.getByRole("button", { name: "Cancel deliveries", exact: true })).toBeDisabled();
  await bar.getByRole("button", { name: "Retry", exact: true }).click();

  await expect.poll(() => retried.sort()).toEqual(["failed-1", "failed-2"]);
  expect(cancelled).toEqual([]);
  await expect(bar).toHaveCount(0);
});

test("systems list pages through more systems than fit on one page", async ({ page }) => {
  const systems = Array.from({ length: 13 }, (_, index) => {
    const n = String(index + 1).padStart(2, "0");
    return {
      clientId: `system-${n}`,
      displayName: `System ${n}`,
      enabled: true,
      systemType: "platform",
      launchMode: "internal",
    };
  });
  await page.route(`${API}/**`, async (route) => {
    const path = new URL(route.request().url()).pathname;
    const fulfill = (data) => route.fulfill({ json: { success: true, data } });
    if (path.endsWith("/auth/me")) return fulfill({ user: admin });
    if (path.includes("unread")) return fulfill({ count: 0 });
    if (path.endsWith("/admin/rbac/systems")) return fulfill(systems);
    return fulfill([]);
  });

  await page.goto("/admin/systems");
  const main = page.locator("#main-content");
  const bodyRows = main.locator("tbody tr");
  await expect(main.getByText("System 01", { exact: true })).toBeVisible();
  await expect(bodyRows).toHaveCount(10);
  await expect(main.getByText("System 11", { exact: true })).toHaveCount(0);

  await main.getByRole("button", { name: "Next page" }).click();
  await expect(bodyRows).toHaveCount(3);
  await expect(main.getByText("System 13", { exact: true })).toBeVisible();

  // A new search starts again from the first page.
  await main.getByPlaceholder(/Search by system/).fill("System 1");
  await expect(bodyRows).toHaveCount(4);
  await expect(main.getByText("System 01", { exact: true })).toHaveCount(0);
  await expect(main.getByText("System 10", { exact: true })).toBeVisible();
});
