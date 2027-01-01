import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const API = "http://127.0.0.1:5417/ssobackend/api/v1";

// The portal's service worker would answer API calls itself once it takes
// over, and page.route never sees requests it makes.
test.use({ serviceWorkers: "block" });

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "console-admin",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  accessibleSystems: [],
  permissions: ["portal:access", "notifications:read", "notifications:write"],
};

const now = Date.now();
const iso = (hoursAgo) => new Date(now - hoursAgo * 3_600_000).toISOString();

const channels = [
  {
    channel: "email",
    configured: true,
    summary: "Set up",
    details: {
      "Admin alerts go to": "admin@moh.go.ug",
      Account: "Primary SMTP",
      Server: "smtp.example.invalid",
    },
    total: 121,
    sent: 121,
    failed: 0,
    pending: 0,
    stuck: 0,
    last_sent_at: iso(1),
  },
  {
    channel: "in_app",
    configured: true,
    summary: "Always on",
    details: {},
    total: 382,
    sent: 0,
    failed: 0,
    pending: 382,
    stuck: 382,
  },
  {
    channel: "sms",
    configured: true,
    summary: "Set up",
    details: { Provider: "africastalking" },
    total: 1,
    sent: 0,
    failed: 1,
    pending: 0,
    stuck: 0,
  },
  {
    channel: "webhook",
    configured: false,
    summary: "Not set up",
    details: {},
    total: 0,
    sent: 0,
    failed: 0,
    pending: 0,
    stuck: 0,
  },
];

// One channel's single delivery, as the activity API sends it.
const single = (delivery) => ({
  count: 1,
  sent: delivery.status === "SENT" ? 1 : 0,
  failed: delivery.status === "FAILED" ? 1 : 0,
  waiting: ["PENDING", "PROCESSING", "RETRY"].includes(delivery.status) ? 1 : 0,
  cancelled: delivery.status === "CANCELLED" ? 1 : 0,
  outcome: delivery.status,
  ...delivery,
});

const activity = [
  {
    notification_id: "n-access",
    type: "ACCOUNT_REQUESTED",
    title: "Account requested",
    message: "Grace Akello (Baylor) asked for a portal account",
    severity: "info",
    category: "Access requests",
    action_needed: true,
    recipient: "admin@moh.go.ug",
    count: 1,
    first_at: iso(2),
    last_at: iso(2),
    deliveries: [
      single({
        id: "d-access-app",
        channel: "in_app",
        status: "PENDING",
        attempts: 0,
        max_attempts: 1,
        updated_at: iso(2),
      }),
      single({
        id: "d-access-mail",
        channel: "email",
        status: "SENT",
        attempts: 1,
        max_attempts: 5,
        updated_at: iso(2),
      }),
    ],
  },
  {
    notification_id: "n-started",
    type: "SYSTEM_STARTUP",
    title: "System started",
    message: "SSO service started successfully",
    severity: "info",
    category: "System event",
    action_needed: false,
    recipient: "",
    recipient_role: "admin",
    count: 3,
    first_at: iso(72),
    last_at: iso(5),
    deliveries: [
      single({
        id: "d-started",
        channel: "in_app",
        status: "SENT",
        attempts: 1,
        max_attempts: 1,
        updated_at: iso(5),
      }),
    ],
  },
  {
    notification_id: "n-clims",
    type: "ACCESS_READY",
    title: "Your access to CLIMS is ready",
    message: "You can now open CLIMS.",
    severity: "info",
    category: "Access requests",
    action_needed: false,
    recipient: "s.nambi@health.go.ug",
    count: 1,
    first_at: iso(30),
    last_at: iso(30),
    deliveries: [
      single({
        id: "d-clims-mail",
        channel: "email",
        status: "SENT",
        attempts: 1,
        max_attempts: 5,
        updated_at: iso(30),
      }),
      single({
        id: "d-clims-sms",
        channel: "sms",
        status: "FAILED",
        last_error: "provider refused",
        attempts: 3,
        max_attempts: 3,
        updated_at: iso(30),
      }),
    ],
  },
];

function rulesFixture() {
  return [
    {
      type: "SYSTEM_STARTUP",
      label: "System started",
      category: "System event",
      severity: "info",
      action_needed: false,
      admin_email: "always",
      suggested_admin_email: "off",
      repeat_count: 3,
      repeat_window_minutes: 60,
      customized: true,
      updated_by: "someone",
      last_week: 12,
      last_sent_at: iso(5),
    },
    {
      type: "ACCOUNT_REQUESTED",
      label: "Account requested",
      category: "Access requests",
      severity: "info",
      action_needed: true,
      admin_email: "always",
      suggested_admin_email: "always",
      repeat_count: 3,
      repeat_window_minutes: 60,
      customized: false,
      last_week: 4,
      last_sent_at: iso(2),
    },
    {
      type: "BACKUP_FAILED",
      label: "Backup failed",
      category: "System event",
      severity: "critical",
      action_needed: true,
      admin_email: "always",
      suggested_admin_email: "always",
      repeat_count: 3,
      repeat_window_minutes: 60,
      customized: false,
      last_week: 0,
    },
  ];
}

async function fixture(page) {
  const state = {
    rules: rulesFixture(),
    activity: globalThis.structuredClone(activity),
    activityQueries: [],
    ruleUpdates: [],
    resets: [],
    retried: [],
    testEmails: [],
  };

  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname;
    const method = request.method();
    const fulfill = (data, status = 200) =>
      route.fulfill({ status, json: { success: true, data } });

    if (path.endsWith("/auth/me")) return fulfill({ user: admin });
    if (path.includes("unread")) return fulfill({ count: 0 });
    if (path.endsWith("/admin/notifications/channels")) return fulfill({ items: channels });
    if (path.endsWith("/admin/notifications/activity")) {
      state.activityQueries.push(Object.fromEntries(url.searchParams));
      return fulfill({ items: state.activity, has_more: false, since: iso(2160) });
    }
    if (path.endsWith("/admin/notifications/rules") && method === "GET")
      return fulfill({ items: state.rules });
    if (path.endsWith("/admin/notifications/rules/reset")) {
      const { types } = request.postDataJSON();
      state.resets.push(types);
      state.rules = state.rules.map((rule) =>
        types.includes(rule.type)
          ? { ...rule, admin_email: rule.suggested_admin_email, customized: false }
          : rule,
      );
      return fulfill({ items: state.rules });
    }
    const ruleType = path.match(/\/admin\/notifications\/rules\/([^/]+)$/)?.[1];
    if (ruleType && method === "PUT") {
      const body = request.postDataJSON();
      state.ruleUpdates.push({ type: decodeURIComponent(ruleType), ...body });
      state.rules = state.rules.map((rule) =>
        rule.type === decodeURIComponent(ruleType)
          ? { ...rule, ...body, customized: body.admin_email !== rule.suggested_admin_email }
          : rule,
      );
      return fulfill({ items: state.rules });
    }
    if (path.endsWith("/admin/notifications/test-email")) {
      state.testEmails.push(request.postDataJSON());
      return fulfill({ notification_id: "n-test", status: "QUEUED" }, 202);
    }
    const retry = path.match(/\/deliveries\/([^/]+)\/retry$/)?.[1];
    if (retry) {
      state.retried.push(retry);
      // The retried delivery is queued again.
      for (const item of state.activity) {
        for (const delivery of item.deliveries) {
          if (delivery.id === retry) {
            Object.assign(delivery, { status: "RETRY", outcome: "RETRY", failed: 0, waiting: 1 });
          }
        }
      }
      return fulfill(null);
    }
    return fulfill([]);
  });

  return state;
}

test("notifications console shows activity, flags stuck deliveries and changes rules", async ({
  page,
}) => {
  const state = await fixture(page);
  await page.goto("/admin/notifications");
  const main = page.locator("#main-content");

  await expect(main.getByRole("heading", { name: "Notifications", exact: true })).toBeVisible();
  const cards = main.getByLabel("Deliveries by channel");
  await expect(cards.getByText("121 sent · 0 failed")).toBeVisible();
  await expect(cards.getByText("0 delivered · 382 stuck in Pending")).toBeVisible();
  await expect(cards.getByText("Not set up")).toBeVisible();

  // Activity: grouped repeats, recipients and channel states.
  const rows = main.locator(".notifications-console__table tbody tr");
  await expect(rows).toHaveCount(3);
  await expect(rows.nth(0)).toContainText("Action needed");
  await expect(rows.nth(0)).toContainText("Email · Sent");
  await expect(rows.nth(0)).toContainText("In-app · Pending");
  await expect(rows.nth(1)).toContainText("×3 in 3 days");
  await expect(rows.nth(1)).toContainText("Admins");
  await expect(state.activityQueries.at(-1)).toMatchObject({
    group: "true",
    limit: "50",
    offset: "0",
  });

  // Retry the failed SMS from its row.
  await rows.nth(2).getByRole("button", { name: "Retry SMS" }).click();
  await expect.poll(() => state.retried).toEqual(["d-clims-sms"]);

  // The banner filters Activity to the stuck channel.
  await main.getByRole("button", { name: "Show pending" }).click();
  await expect
    .poll(() => state.activityQueries.at(-1))
    .toMatchObject({ channel: "in_app", status: "PENDING" });
  await main.getByLabel("Group repeats").uncheck({ force: true });
  await expect.poll(() => state.activityQueries.at(-1)).toMatchObject({ group: "false" });

  // Noisiest: the busiest type differs from the suggestion; apply it.
  const noisiest = main.getByRole("complementary", { name: "Noisiest notifications" });
  await expect(noisiest).toContainText("System started");
  await expect(noisiest).toContainText("Suggested: In-app only");
  await noisiest.getByRole("button", { name: "Apply suggestions" }).click();
  await expect.poll(() => state.resets).toEqual([["SYSTEM_STARTUP"]]);
  await expect(noisiest.getByRole("button", { name: "Apply suggestions" })).toBeDisabled();

  // Rules: email account requests only when they repeat.
  await noisiest.getByRole("button", { name: "All rules" }).click();
  await expect(page).toHaveURL(/tab=rules/);
  await main.getByLabel("Email to admins for Account requested").selectOption("repeated");
  await expect
    .poll(() => state.ruleUpdates.at(-1))
    .toMatchObject({
      type: "ACCOUNT_REQUESTED",
      admin_email: "repeated",
      repeat_count: 3,
      repeat_window_minutes: 60,
    });
  await expect(main.getByRole("button", { name: "Use suggestion" })).toBeVisible();

  // Channels, and a test email to the admin address.
  await main.getByRole("tab", { name: "Channels" }).click();
  await expect(main.locator(".notifications-console__channel")).toHaveCount(4);
  await expect(main.getByText("smtp.example.invalid")).toBeVisible();
  await main.getByRole("button", { name: "Send a test email" }).click();
  await page.getByRole("button", { name: "Send test email" }).click();
  await expect.poll(() => state.testEmails).toEqual([{ to: "admin@moh.go.ug" }]);
});

test("notifications console is read-only without notifications:write", async ({ page }) => {
  await fixture(page);
  admin.permissions = ["portal:access", "notifications:read"];
  try {
    await page.goto("/admin/notifications");
    const main = page.locator("#main-content");
    // Delivery activity shows who was sent what: a note instead of the list.
    await expect(main.getByText("Delivery activity is for notification managers")).toBeVisible();
    await expect(main.locator(".notifications-console__table tbody tr")).toHaveCount(0);
    await expect(main.getByRole("button", { name: "Send a test" })).toHaveCount(0);
    await expect(main.getByRole("button", { name: "Apply suggestions" })).toHaveCount(0);
    await expect(
      main.getByRole("switch", { name: "Email admins about System started" }),
    ).toBeDisabled();
  } finally {
    admin.permissions = ["portal:access", "notifications:read", "notifications:write"];
  }
});

test("notifications rules page through more types than fit on one page", async ({ page }) => {
  const state = await fixture(page);
  const [template] = rulesFixture();
  state.rules = Array.from({ length: 13 }, (_, i) => ({
    ...template,
    type: `TYPE_${i + 1}`,
    label: `Type ${i + 1}`,
    customized: false,
  }));
  await page.goto("/admin/notifications?tab=rules");
  const main = page.locator("#main-content");
  const rows = main.locator(".notifications-console__table tbody tr");

  await expect(rows).toHaveCount(10);
  await main.getByRole("button", { name: "Next page" }).click();
  await expect(rows).toHaveCount(3);
  await expect(main.getByText("Type 13", { exact: true })).toBeVisible();

  // A search goes back to the first page of what matches.
  await main.getByRole("searchbox").fill("Type 1");
  await expect(rows).toHaveCount(5);
  await expect(main.getByRole("button", { name: "Next page" })).toHaveCount(0);
});

test("activity sums an announcement's deliveries and the detail panel follows a retry", async ({
  page,
}) => {
  const state = await fixture(page);
  state.activity.unshift({
    notification_id: "n-announcement",
    type: "ANNOUNCEMENT_PUBLISHED",
    title: "Clinic hours change",
    message: "Clinics open at 8:00 from Monday.",
    severity: "info",
    category: "Announcements",
    action_needed: false,
    recipient: "a@health.go.ug",
    count: 1,
    first_at: iso(1),
    last_at: iso(1),
    deliveries: [
      {
        channel: "email",
        outcome: "FAILED",
        count: 1200,
        sent: 1100,
        failed: 3,
        waiting: 97,
        cancelled: 0,
        updated_at: iso(1),
      },
    ],
  });
  await page.goto("/admin/notifications");
  const main = page.locator("#main-content");
  const rows = main.locator(".notifications-console__table tbody tr");
  await expect(rows).toHaveCount(4);

  // Twelve hundred emails are one summed chip, with no per-delivery retry.
  await expect(rows.nth(0)).toContainText("Email ×1,200 · 3 failed");
  await expect(rows.nth(0).getByRole("button", { name: /^Retry/ })).toHaveCount(0);
  await rows.nth(0).getByRole("button", { name: "Clinic hours change" }).click();
  const announcement = page.getByRole("dialog", { name: "Clinic hours change" });
  await expect(announcement).toContainText("1,200 deliveries: 1,100 sent · 3 failed · 97 waiting");
  await announcement.getByRole("link", { name: "Open in Deliveries" }).click();
  await expect(page).toHaveURL(/\/admin\/notifications\/deliveries\?search=n-announcement/);

  // Back on the console, a retry from the detail panel shows the new state.
  await page.goto("/admin/notifications");
  await rows.nth(3).getByRole("button", { name: "Your access to CLIMS is ready" }).click();
  const panel = page.getByRole("dialog", { name: "Your access to CLIMS is ready" });
  await expect(panel).toContainText("SMS · Failed");
  await panel.getByRole("button", { name: "Retry SMS" }).click();
  await expect.poll(() => state.retried).toEqual(["d-clims-sms"]);
  await expect(panel).toContainText("SMS · Retry");
  await expect(panel).not.toContainText("SMS · Failed");
});

test("activity pages forward without counting every match", async ({ page }) => {
  const state = await fixture(page);
  await page.route(`${API}/admin/notifications/activity**`, async (route) => {
    const url = new URL(route.request().url());
    state.activityQueries.push(Object.fromEntries(url.searchParams));
    const offset = Number(url.searchParams.get("offset"));
    return route.fulfill({
      json: {
        success: true,
        data: {
          items: offset === 0 ? activity : activity.slice(0, 1),
          has_more: offset === 0,
          since: iso(2160),
        },
      },
    });
  });
  await page.goto("/admin/notifications");
  const main = page.locator("#main-content");
  const rows = main.locator(".notifications-console__table tbody tr");
  await expect(rows).toHaveCount(3);
  await main.getByRole("button", { name: "Next page" }).click();
  await expect.poll(() => state.activityQueries.at(-1)).toMatchObject({ offset: "50" });
  await expect(rows).toHaveCount(1);
  await expect(main.getByRole("button", { name: "Next page" })).toBeDisabled();
});
