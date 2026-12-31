// Who has not finished signing up, and the email to set a password that
// enabling a never-used account sends.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

const API = "http://127.0.0.1:5417/ssobackend/api/v1";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "users-admin",
  email: "admin@example.invalid",
  isAdmin: true,
  isUser: true,
  enabled: true,
  isActive: true,
  emailVerified: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "users:read", "users:write"],
  systems: [],
  accessibleSystems: [],
  lastLoginAt: "2026-12-21T08:00:00Z",
};

const person = (n, username, extra = {}) => ({
  ...admin,
  id: `00000000-0000-0000-0000-00000000003${n}`,
  username,
  email: `${username}@example.invalid`,
  isAdmin: false,
  realmRoles: ["user"],
  permissions: [],
  emailVerified: false,
  lastLoginAt: null,
  ...extra,
});
// Invited, has not set a password yet.
const pending = person(1, "p.akello", { requirePwdChange: true });
// Imported disabled: the invite waits until the account is enabled.
const waiting = person(2, "w.mugisha", { enabled: false, isActive: false, requirePwdChange: true });
const waiting2 = person(3, "w.nakato", { enabled: false, isActive: false, requirePwdChange: true });
// Signed up and active.
const done = person(4, "d.ouma", { emailVerified: true, lastLoginAt: "2026-12-20T09:00:00Z" });
// Signed in before, then given a temporary password.
const reset = person(5, "r.tumusiime", {
  emailVerified: true,
  requirePwdChange: true,
  lastLoginAt: "2026-12-19T09:00:00Z",
});

async function usersPage(page, handle = () => undefined) {
  const errors = [];
  const calls = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data, status = 200) => route.fulfill({ status, json: { success: true, data } });
    if (request.method() !== "GET") {
      calls.push({ method: request.method(), path, body: request.postDataJSON() });
    }
    const reply = handle({ request, path });
    if (reply) return ok(reply);
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory")
      return ok(
        directoryPage([admin, pending, waiting, waiting2, done, reset], new URL(request.url())),
      );
    if (path === "/admin/users" && request.method() === "GET")
      return ok([admin, pending, waiting, waiting2, done, reset]);
    return ok([]);
  });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  await expect(main.getByText(admin.username, { exact: true })).toBeVisible();
  const rowOf = (username) =>
    main.getByRole("row").filter({ has: main.page().getByText(username, { exact: true }) });
  return { errors, calls, main, rowOf };
}

test("Status says who has not finished signing up, and the filter finds them", async ({ page }) => {
  const { errors, main, rowOf } = await usersPage(page);
  await expect(rowOf(pending.username)).toContainText("Invite pending");
  await expect(rowOf(waiting.username)).toContainText("Invited when enabled");
  await expect(rowOf(reset.username)).toContainText("Must set a new password");
  await expect(rowOf(done.username)).not.toContainText(/Invite|password/);
  // The sign-up state replaces the separate unverified-email note.
  await expect(rowOf(pending.username)).not.toContainText("Email not verified");

  await main.getByRole("combobox", { name: /status/i }).click();
  await page.getByRole("option", { name: "Invite pending" }).click();
  for (const username of [pending.username, waiting.username, waiting2.username]) {
    await expect(main.getByText(username, { exact: true })).toBeVisible();
  }
  for (const username of [admin.username, done.username, reset.username]) {
    await expect(main.getByText(username, { exact: true })).toHaveCount(0);
  }
  expect(errors).toEqual([]);
});

test("Enabling an account that never set a password says it was emailed the link", async ({
  page,
}) => {
  const { errors, calls, rowOf } = await usersPage(page, ({ request, path }) => {
    if (request.method() === "PATCH" && path === `/admin/users/${waiting.id}/toggle`)
      return { enabled: true, onboardingEmail: "sent" };
  });
  await rowOf(waiting.username)
    .getByRole("button", { name: /options|actions/i })
    .click();
  await page.getByRole("menuitem", { name: "Enable user" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Enable user", exact: true }).click();
  await expect(
    page.getByText(`${waiting.username} enabled and emailed a link to set their password.`),
  ).toBeVisible();
  expect(calls).toEqual([
    { method: "PATCH", path: `/admin/users/${waiting.id}/toggle`, body: { enabled: true } },
  ]);
  expect(errors).toEqual([]);
});

test("Enabling several people names whom the email reached and whom it did not", async ({
  page,
}) => {
  const { errors, main, rowOf } = await usersPage(page, ({ request, path }) => {
    if (request.method() !== "PATCH") return undefined;
    if (path === `/admin/users/${waiting.id}/toggle`)
      return { enabled: true, onboardingEmail: "sent" };
    if (path === `/admin/users/${waiting2.id}/toggle`)
      return { enabled: true, onboardingEmail: "failed" };
    if (path === `/admin/users/${done.id}/toggle`) return { enabled: true };
  });
  for (const username of [waiting.username, waiting2.username, done.username]) {
    await rowOf(username).getByRole("checkbox").check({ force: true });
  }
  await main.getByRole("button", { name: "Enable", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Enable users" });
  await dialog.getByRole("button", { name: "Enable", exact: true }).click();
  // d.ouma is already enabled, so is skipped rather than sent again.
  await expect(page.getByText("Done for 2 people")).toBeVisible();
  const toast = page.getByText(/Emailed a link to set a password/);
  await expect(toast).toBeVisible();
  await expect(toast).toContainText(`Skipped`);
  await expect(toast).toContainText(`already enabled`);
  await expect(toast).toContainText(`Emailed a link to set a password: ${waiting.username}.`);
  await expect(toast).toContainText(
    `The email to set a password could not be sent to ${waiting2.username}`,
  );
  expect(errors).toEqual([]);
});
