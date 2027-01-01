/* global setTimeout */
// Outbox row actions are always offered, bulk retry runs one email at a time
// and stops when the server says to slow down, and the send, retry and delete
// controls follow the user's email permissions.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const user = (permissions) => ({
  id: "00000000-0000-0000-0000-000000000002",
  username: "outbox-admin",
  firstName: "Outbox",
  email: "outbox-admin@example.invalid",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "systems:launch", "email:read", ...permissions],
  systems: [],
  accessibleSystems: [],
});

const email = (id, subject, status) => ({
  id,
  message: { to: [{ email: `${id}@example.org` }], subject, text_body: `${subject} body` },
  status,
  attempts: status === "FAILED" ? 5 : 1,
  max_attempts: 5,
  created_at: "2026-12-24T09:17:00Z",
  updated_at: "2026-12-24T09:17:00Z",
});

const emails = [
  email("e-1", "District report one", "FAILED"),
  email("e-2", "District report two", "FAILED"),
  email("e-3", "District report three", "FAILED"),
  email("e-4", "Weekly bulletin", "SENT"),
];

async function fixture(page, permissions) {
  const errors = [];
  const retries = [];
  let inFlight = 0;
  let mostInFlight = 0;
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (request.method() === "POST" && path.endsWith("/retry")) {
      retries.push(path);
      inFlight += 1;
      mostInFlight = Math.max(mostInFlight, inFlight);
      await new Promise((resolve) => setTimeout(resolve, 150));
      inFlight -= 1;
      if (retries.length >= 2) {
        await route.fulfill({
          status: 429,
          json: { error: { code: "RATE_LIMITED", message: "Too many requests" } },
        });
        return;
      }
      await route.fulfill({
        status: 202,
        json: { success: true, data: { message: "email re-queued successfully" } },
      });
      return;
    }
    if (request.method() !== "GET") {
      await route.fulfill({ json: { success: true, data: { message: "ok" } } });
      return;
    }
    const data = path.endsWith("/auth/me")
      ? { user: user(permissions) }
      : path.endsWith("/emails")
        ? emails
        : path.includes("unread")
          ? { count: 0 }
          : [];
    await route.fulfill({ json: { success: true, data } });
  });
  return { errors, retries, mostInFlight: () => mostInFlight };
}

const row = (page, subject) => page.getByRole("row").filter({ hasText: subject });

test("row actions are offered without ticking the row", async ({ page }) => {
  const { errors } = await fixture(page, ["email:send", "email:manage"]);
  await page.goto("/admin/emails");

  const failed = row(page, "District report one");
  await expect(failed.getByRole("checkbox")).not.toBeChecked();
  await failed.locator("button.cds--overflow-menu").click();
  await expect(page.getByRole("menuitem", { name: "View details", exact: true })).toBeVisible();
  await expect(page.getByRole("menuitem", { name: "Retry", exact: true })).toBeVisible();
  await expect(page.getByRole("menuitem", { name: "Delete", exact: true })).toBeVisible();
  await page.keyboard.press("Escape");

  await expect(row(page, "Weekly bulletin").locator("button.cds--overflow-menu")).toBeVisible();
  expect(errors).toEqual([]);
});

test("bulk retry sends one request at a time and stops at the rate limit", async ({ page }) => {
  const { errors, retries, mostInFlight } = await fixture(page, ["email:send", "email:manage"]);
  await page.goto("/admin/emails");

  for (const subject of ["District report one", "District report two", "District report three"]) {
    await row(page, subject).getByRole("checkbox").check({ force: true });
  }
  await page.getByRole("button", { name: "Retry", exact: true }).click();

  await expect(page.getByText("1 of 3 done; try the rest in a minute.")).toBeVisible();
  // The first was re-queued, the second refused, and the third never sent.
  expect(retries).toEqual([
    "/ssobackend/api/v1/emails/e-1/retry",
    "/ssobackend/api/v1/emails/e-2/retry",
  ]);
  expect(mostInFlight()).toBe(1);
  expect(errors).toEqual([]);
});

test("send, retry and delete are hidden without the permissions for them", async ({ page }) => {
  const { errors } = await fixture(page, []);
  await page.goto("/admin/emails");

  await expect(page.getByText("District report one")).toBeVisible();
  await expect(page.getByRole("button", { name: "Send email", exact: true })).toHaveCount(0);
  await expect(page.locator("#main-content").getByRole("checkbox")).toHaveCount(0);

  await row(page, "District report one").locator("button.cds--overflow-menu").click();
  await expect(page.getByRole("menuitem", { name: "View details", exact: true })).toBeVisible();
  await expect(page.getByRole("menuitem", { name: "Retry", exact: true })).toHaveCount(0);
  await expect(page.getByRole("menuitem", { name: "Delete", exact: true })).toHaveCount(0);

  await page.getByRole("menuitem", { name: "View details", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Email details" });
  await expect(panel).toBeVisible();
  await expect(panel.getByRole("button", { name: "Retry sending" })).toHaveCount(0);
  await expect(panel.getByRole("button", { name: "Delete record" })).toHaveCount(0);
  expect(errors).toEqual([]);
});
