// Notification deliveries is the one log for every channel. An email delivery
// shows what happened to its email in the outbox, filters live in the address,
// and deliveries and outbox emails link to each other.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "delivery-admin",
  firstName: "Delivery",
  email: "delivery-admin@example.invalid",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: [
    "portal:access",
    "systems:launch",
    "notifications:read",
    "notifications:write",
    "email:read",
    "email:send",
    "email:manage",
  ],
  systems: [],
  accessibleSystems: [],
};

const notificationId = "11111111-1111-4111-8111-111111111111";

const delivery = (id, channel, status, extra = {}) => ({
  id,
  notification_id: notificationId,
  channel,
  status,
  outcome: status,
  recipient: channel === "email" ? { email: "reviewer@example.org" } : { user_id: "u-1" },
  attempts: 1,
  max_attempts: 5,
  created_at: "2026-12-24T09:17:00Z",
  updated_at: "2026-12-24T09:17:00Z",
  ...extra,
});

// Handed to the outbox (SENT), but the email itself failed.
const failedEmail = delivery("d-email", "email", "SENT", {
  outcome: "FAILED",
  provider: "email_queue",
  email: {
    outbox_id: "o-failed",
    status: "FAILED",
    attempts: 5,
    max_attempts: 5,
    last_error: "smtp: connection refused",
  },
});
const inApp = delivery("d-inapp", "in_app", "SENT", { provider: "portal_inbox" });

const outboxEmail = {
  id: "o-failed",
  message: {
    to: [{ email: "reviewer@example.org" }],
    subject: "Weekly report",
    text_body: "Weekly report body",
    metadata: {
      source: "notification-delivery-worker",
      notification_id: notificationId,
      delivery_id: "d-email",
    },
  },
  status: "FAILED",
  attempts: 5,
  max_attempts: 5,
  last_error: "smtp: connection refused",
  created_at: "2026-12-24T09:17:00Z",
  updated_at: "2026-12-24T09:20:00Z",
};

async function fixture(page, { permissions = admin.permissions } = {}) {
  const errors = [];
  const requests = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const url = new URL(route.request().url());
    const path = url.pathname;
    requests.push({ path, params: Object.fromEntries(url.searchParams) });
    const fulfill = (data) => route.fulfill({ json: { success: true, data } });
    if (path.endsWith("/auth/me")) return fulfill({ user: { ...admin, permissions } });
    if (path.includes("unread")) return fulfill({ count: 0 });
    if (path.endsWith("/deliveries/metrics"))
      return fulfill({
        items: [
          { channel: "email", provider: "email_queue", total: 1, sent: 0, failed: 1, retry: 0 },
          { channel: "in_app", provider: "portal_inbox", total: 1, sent: 1, failed: 0, retry: 0 },
        ],
      });
    if (path.endsWith("/admin/notifications/deliveries")) {
      const items = [failedEmail, inApp].filter(
        (item) =>
          (!url.searchParams.get("channel") || item.channel === url.searchParams.get("channel")) &&
          (!url.searchParams.get("status") || item.outcome === url.searchParams.get("status")),
      );
      return fulfill({ items, total: items.length, limit: 20, offset: 0 });
    }
    if (path.endsWith("/emails/o-failed")) return fulfill(outboxEmail);
    if (path.endsWith("/emails/status/FAILED")) return fulfill([outboxEmail]);
    if (path.endsWith("/emails")) return fulfill([outboxEmail]);
    return fulfill([]);
  });
  return { errors, requests };
}

const deliveryRequests = (requests) =>
  requests.filter((request) => request.path.endsWith("/admin/notifications/deliveries"));

test("an email delivery shows that its email failed, not that it was handed off", async ({
  page,
}) => {
  const { errors } = await fixture(page);
  await page.goto("/admin/notifications/deliveries");
  const main = page.locator("#main-content");

  const emailRow = main.getByRole("row").filter({ hasText: "reviewer@example.org" });
  await expect(emailRow.getByText("Failed", { exact: true })).toBeVisible();

  await emailRow.locator("button.cds--overflow-menu").click();
  await page.getByRole("menuitem", { name: "View details", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Delivery: Email" });
  const email = panel.getByRole("region", { name: "Email" });
  await expect(email).toContainText("The email could not be sent.");
  await expect(email).toContainText("smtp: connection refused");
  expect(errors).toEqual([]);
});

test("filters come from the address and a summary tile narrows to its channel", async ({
  page,
}) => {
  const { errors, requests } = await fixture(page);
  await page.goto("/admin/notifications/deliveries?channel=email&status=FAILED");
  const main = page.locator("#main-content");

  await expect(main.getByRole("combobox", { name: "Channel" })).toHaveValue("email");
  await expect(main.getByRole("combobox", { name: "Status" })).toHaveValue("FAILED");
  await expect
    .poll(() => deliveryRequests(requests).at(-1)?.params)
    .toMatchObject({ channel: "email", status: "FAILED" });

  // Clearing a filter updates the address.
  await main.getByRole("combobox", { name: "Status" }).selectOption("");
  await expect(page).toHaveURL(/\/admin\/notifications\/deliveries\?channel=email$/);

  // The In-app tile links to that channel's deliveries.
  await main.getByRole("link", { name: /^In-app/ }).click();
  await expect(page).toHaveURL(/channel=in_app/);
  await expect(main.getByRole("combobox", { name: "Channel" })).toHaveValue("in_app");
  await expect(main.locator("tbody tr")).toHaveCount(1);
  expect(errors).toEqual([]);
});

test("a delivery opens its email in the outbox, and the email links back", async ({ page }) => {
  const { errors } = await fixture(page);
  await page.goto("/admin/notifications/deliveries");
  const main = page.locator("#main-content");

  const emailRow = main.getByRole("row").filter({ hasText: "reviewer@example.org" });
  await emailRow.locator("button.cds--overflow-menu").click();
  await page.getByRole("menuitem", { name: "View email", exact: true }).click();

  // The outbox opens with that email's details, then drops ?email= from the address.
  const details = page.getByRole("dialog", { name: "Email details" });
  await expect(details).toBeVisible();
  await expect(details.getByText("Weekly report").first()).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/emails$/);

  await details.getByRole("button", { name: "View the notification's deliveries" }).click();
  await expect(page).toHaveURL(
    new RegExp(`/admin/notifications/deliveries\\?search=${notificationId}`),
  );
  await expect(page.locator("#main-content").getByRole("searchbox")).toHaveValue(notificationId);
  expect(errors).toEqual([]);
});

test("the outbox opens on the status in its address", async ({ page }) => {
  const { errors, requests } = await fixture(page);
  await page.goto("/admin/emails?status=failed");

  await expect
    .poll(() => requests.some((request) => request.path.endsWith("/emails/status/FAILED")))
    .toBe(true);
  await expect(page.locator("#main-content").getByText("Weekly report").first()).toBeVisible();
  await expect(page).toHaveURL(/status=failed/);
  expect(errors).toEqual([]);
});

test("without email:read the log offers no way into the outbox", async ({ page }) => {
  const { errors, requests } = await fixture(page, {
    permissions: admin.permissions.filter((permission) => !permission.startsWith("email:")),
  });
  await page.goto("/admin/notifications/deliveries");
  const main = page.locator("#main-content");

  const emailRow = main.getByRole("row").filter({ hasText: "reviewer@example.org" });
  await expect(emailRow.getByText("Failed", { exact: true })).toBeVisible();
  await expect(main.getByRole("button", { name: "Email outbox", exact: true })).toHaveCount(0);
  // Managing deliveries is still allowed.
  await expect(main.getByRole("button", { name: "Send test SMS", exact: true })).toBeVisible();

  await emailRow.locator("button.cds--overflow-menu").click();
  await expect(page.getByRole("menuitem", { name: "View email", exact: true })).toHaveCount(0);
  await expect(page.getByRole("menuitem", { name: "Retry delivery", exact: true })).toBeVisible();
  await page.getByRole("menuitem", { name: "View details", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Delivery: Email" });
  await expect(panel.getByRole("region", { name: "Email" })).toContainText(
    "smtp: connection refused",
  );
  await expect(panel.getByRole("button", { name: "Open in email outbox" })).toHaveCount(0);
  expect(requests.some((request) => request.path.includes("/emails"))).toBe(false);
  expect(errors).toEqual([]);
});

test("without notifications:write the delivery log and its actions stay closed", async ({
  page,
}) => {
  const { errors, requests } = await fixture(page, {
    permissions: admin.permissions.filter((permission) => permission !== "notifications:write"),
  });
  await page.goto("/admin/notifications/deliveries");
  const main = page.locator("#main-content");

  await expect(main.getByRole("heading", { name: "Notification Deliveries" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Send test SMS" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Retry" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Cancel deliveries" })).toHaveCount(0);
  expect(deliveryRequests(requests)).toEqual([]);
  expect(errors).toEqual([]);
});

test("bulk retries go one at a time and stop at the rate limit", async ({ page }) => {
  const failed = [1, 2, 3, 4].map((n) =>
    delivery(`d-fail-${n}`, "sms", "FAILED", { recipient: { phone: `+25677000000${n}` } }),
  );
  const retried = [];
  let inFlight = 0;
  let mostInFlight = 0;
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    const fulfill = (data) => route.fulfill({ json: { success: true, data } });
    if (path.endsWith("/auth/me")) return fulfill({ user: admin });
    if (path.includes("unread")) return fulfill({ count: 0 });
    if (path.endsWith("/deliveries/metrics")) return fulfill({ items: [] });
    if (path.endsWith("/admin/notifications/deliveries"))
      return fulfill({ items: failed, total: failed.length, limit: 20, offset: 0 });
    const id = path.match(/\/deliveries\/([^/]+)\/retry$/)?.[1];
    if (id) {
      inFlight++;
      mostInFlight = Math.max(mostInFlight, inFlight);
      await new Promise((resolve) => globalThis.setTimeout(resolve, 50));
      inFlight--;
      if (retried.length === 2) {
        return route.fulfill({
          status: 429,
          json: { success: false, error: { code: "RATE_LIMITED", message: "Too many requests" } },
        });
      }
      retried.push(id);
      return fulfill(null);
    }
    return fulfill([]);
  });

  await page.goto("/admin/notifications/deliveries");
  const main = page.locator("#main-content");
  await expect(main.locator("tbody tr")).toHaveCount(4);
  await main.getByRole("checkbox", { name: /select all/i }).check({ force: true });
  await main.getByRole("button", { name: "Retry", exact: true }).click();

  await expect(page.getByText("2 of 4 done; try the rest in a minute.")).toBeVisible();
  expect(retried).toEqual(["d-fail-1", "d-fail-2"]);
  expect(mostInFlight).toBe(1);
  expect(errors).toEqual([]);
});

test("the delivery search waits for typing to pause", async ({ page }) => {
  const { errors, requests } = await fixture(page);
  await page.goto("/admin/notifications/deliveries");
  const main = page.locator("#main-content");
  await expect(main.locator("tbody tr")).toHaveCount(2);
  const before = deliveryRequests(requests).length;

  await main.getByRole("searchbox").pressSequentially("reviewer", { delay: 20 });
  await expect
    .poll(() => deliveryRequests(requests).at(-1)?.params)
    .toMatchObject({ search: "reviewer" });
  expect(deliveryRequests(requests).length - before).toBe(1);
  await expect(page).toHaveURL(/search=reviewer/);
  expect(errors).toEqual([]);
});
