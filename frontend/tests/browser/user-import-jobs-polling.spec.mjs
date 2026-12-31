// The Users page checks the admin's import jobs only while one is queued or
// running: with nothing in progress it asks once, not every five seconds.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "import-admin",
  email: "admin@example.invalid",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "users:read", "users:write"],
  accessibleSystems: [],
};
const job = (status) => ({
  id: "11111111-1111-4111-8111-111111111111",
  filename: "users.csv",
  status,
  total: 2,
  processed: status === "completed" ? 2 : 1,
  created: status === "completed" ? 2 : 1,
  skipped: 0,
  failed: 0,
  enabled: true,
  email_verified: false,
  created_at: "2026-12-19T10:00:00Z",
  updated_at: "2026-12-19T10:05:00Z",
  rows: [],
});

async function usersPage(page, jobs) {
  const calls = { jobs: 0, users: 0 };
  await page.clock.install();
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const path = new URL(route.request().url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path === "/admin/users/import/jobs") {
      calls.jobs += 1;
      return ok(jobs(calls.jobs));
    }
    if (path === "/admin/users/directory") calls.users += 1;
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory")
      return ok(directoryPage([admin], new URL(route.request().url())));
    if (path === "/admin/users") return ok([admin]);
    return ok([]);
  });
  await page.goto("/admin/users");
  await expect(
    page.locator("#main-content").getByText(admin.username, { exact: true }),
  ).toBeVisible();
  await expect.poll(() => calls.jobs).toBe(1);
  return calls;
}

test("finished imports are not polled", async ({ page }) => {
  const calls = await usersPage(page, () => [job("completed")]);
  await page.clock.runFor(60_000);
  expect(calls.jobs).toBe(1);
});

test("a running import is polled until it finishes, then the list reloads", async ({ page }) => {
  // Running for the first two answers, then completed.
  const calls = await usersPage(page, (n) => [job(n <= 2 ? "running" : "completed")]);
  const usersAtStart = calls.users;
  await page.clock.runFor(5_100);
  await expect.poll(() => calls.jobs).toBe(2);
  await page.clock.runFor(5_100);
  await expect.poll(() => calls.jobs).toBe(3);
  // Finished: the users list reloads once and polling stops.
  await expect.poll(() => calls.users).toBe(usersAtStart + 1);
  await page.clock.runFor(60_000);
  expect(calls.jobs).toBe(3);
});
