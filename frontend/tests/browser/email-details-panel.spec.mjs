// Email details open in the side panel, not a dialog over the page. A failed
// email can be retried from there; any email record can be deleted.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "email-admin",
  firstName: "Email",
  email: "email-admin@example.invalid",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "systems:launch", "email:read", "email:send", "email:manage"],
  systems: [],
  accessibleSystems: [],
};

const email = (id, subject, status, extra = {}) => ({
  id,
  message: { to: [{ email: "reviewer@example.org" }], subject, text_body: `${subject} body` },
  status,
  attempts: status === "FAILED" ? 5 : 1,
  max_attempts: 5,
  created_at: "2026-12-24T09:17:00Z",
  updated_at: "2026-12-24T09:17:00Z",
  ...extra,
});

const emails = [
  email("e-sent", "Client application deleted", "SENT", { sent_at: "2026-12-24T09:17:30Z" }),
  email("e-failed", "Weekly report", "FAILED", { last_error: "smtp: connection refused" }),
];

async function fixture(page) {
  const errors = [];
  const writes = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (request.method() !== "GET") {
      writes.push({ method: request.method(), path });
      await route.fulfill({ json: { success: true, data: { message: "ok" } } });
      return;
    }
    const data = path.endsWith("/auth/me")
      ? { user: admin }
      : path.endsWith("/emails")
        ? emails
        : path.includes("unread")
          ? { count: 0 }
          : [];
    await route.fulfill({ json: { success: true, data } });
  });
  return { errors, writes };
}

async function openDetails(page, subject) {
  const row = page.getByRole("row").filter({ hasText: subject });
  await row.getByRole("checkbox").check({ force: true });
  await row.locator("button.cds--overflow-menu").click();
  await page.getByRole("menuitem", { name: "View details", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Email details" });
  await expect(panel).toBeVisible();
  return panel;
}

test("email details open in the side panel beside the list", async ({ page }) => {
  const { errors } = await fixture(page);
  await page.goto("/admin/emails");
  const panel = await openDetails(page, "Client application deleted");

  // The side panel, not a modal: the list behind it is not covered by an overlay.
  await expect(
    panel.locator("xpath=ancestor-or-self::*[contains(@class,'app-side-panel')]").first(),
  ).toBeVisible();
  await expect(page.locator(".cds--modal.is-visible")).toHaveCount(0);
  await expect(panel.getByText("Client application deleted").first()).toBeVisible();
  await expect(panel.getByText("reviewer@example.org")).toBeVisible();

  // A sent email cannot be retried, only deleted.
  await expect(panel.getByRole("button", { name: "Retry sending" })).toHaveCount(0);
  await expect(panel.getByRole("button", { name: "Delete record" })).toBeVisible();
  expect(errors).toEqual([]);
});

test("a failed email is retried from its details panel", async ({ page }) => {
  const { errors, writes } = await fixture(page);
  await page.goto("/admin/emails");
  const panel = await openDetails(page, "Weekly report");

  await expect(panel.getByText("smtp: connection refused")).toBeVisible();
  await panel.getByRole("button", { name: "Retry sending" }).click();
  await expect(page.getByRole("dialog", { name: "Email details" })).toHaveCount(0);
  await expect
    .poll(() => writes)
    .toContainEqual({ method: "POST", path: "/ssobackend/api/v1/emails/e-failed/retry" });
  expect(errors).toEqual([]);
});

test("delete from the details panel asks for confirmation first", async ({ page }) => {
  const { errors, writes } = await fixture(page);
  await page.goto("/admin/emails");
  const panel = await openDetails(page, "Weekly report");

  await panel.getByRole("button", { name: "Delete record" }).click();
  const confirm = page.locator(".cds--modal.is-visible").filter({ hasText: "Delete email record" });
  await expect(confirm).toBeVisible();
  expect(writes).toHaveLength(0);
  await confirm.getByRole("button", { name: "Cancel" }).click();
  expect(writes).toHaveLength(0);
  expect(errors).toEqual([]);
});
