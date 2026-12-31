import { expectPinnedPanelActions } from "./panel-assertions.mjs";
// Row actions on the Users page: each asks before doing anything that cannot
// be undone, sends one request, and says what happened.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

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
  permissions: ["portal:access", "users:read", "users:write", "users:roles:write"],
  systems: [],
  accessibleSystems: [],
};
const nurse = {
  ...admin,
  id: "00000000-0000-0000-0000-000000000002",
  username: "nurse.akello",
  email: "akello@example.invalid",
  isAdmin: false,
  emailVerified: false,
  realmRoles: [],
  permissions: [],
};

const API = "http://127.0.0.1:5417/ssobackend/api/v1";

/**
 * Serves the Users page. `handle` may return a reply for a request, as
 * `{ status, json }`, `{ data }` or `{ status }`; anything else gets the defaults.
 */
async function usersPage(page, handle = () => undefined) {
  const errors = [];
  const requests = [];
  const users = [admin, nurse];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (request.method() !== "GET") requests.push({ method: request.method(), path });
    // A handler that changes the user list changes the Users page's directory too.
    if (path === "/admin/users/directory") {
      const listed = handle({ request, path: "/admin/users", users });
      const list = listed && "data" in listed ? listed.data : users;
      return ok(directoryPage(list, new URL(request.url())));
    }
    const reply = handle({ request, path, users });
    if (reply) {
      if ("data" in reply) return ok(reply.data);
      if (reply.json) return route.fulfill({ status: reply.status ?? 200, json: reply.json });
      return route.fulfill({ status: reply.status ?? 204, body: "" });
    }
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory") return ok(directoryPage(users, new URL(request.url())));
    if (path === "/admin/users") return ok(users);
    return ok([]);
  });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  await expect(main.getByText(nurse.username, { exact: true })).toBeVisible();
  const openMenu = async (username) => {
    await main
      .getByRole("row")
      .filter({ has: page.getByText(username, { exact: true }) })
      .getByRole("button", { name: /options|actions/i })
      .click();
  };
  return { errors, requests, main, openMenu };
}

test("A user is deleted after typing their username; your own account cannot be", async ({
  page,
}) => {
  const { errors, requests, main, openMenu } = await usersPage(page, ({ request, path, users }) => {
    if (request.method() === "DELETE" && path === `/admin/users/${nurse.id}`) {
      users.splice(users.indexOf(nurse), 1);
      return { status: 204 };
    }
  });

  await openMenu(admin.username);
  await expect(
    page.getByRole("menuitem", { name: "Cannot delete your own account" }),
  ).toBeDisabled();
  await page.keyboard.press("Escape");

  await openMenu(nurse.username);
  await page.getByRole("menuitem", { name: "Delete user" }).click();
  const dialog = page.getByRole("dialog").filter({ hasText: `Delete ${nurse.username}?` });
  const confirm = dialog.getByRole("button", { name: "Delete user", exact: true });
  await expect(confirm).toBeDisabled();
  await dialog.getByRole("textbox", { name: `Type ${nurse.username} to confirm` }).fill("nurse");
  await expect(confirm).toBeDisabled();
  await dialog
    .getByRole("textbox", { name: `Type ${nurse.username} to confirm` })
    .fill(nurse.username);
  await confirm.click();

  await expect(page.getByText(`${nurse.username} was deleted.`)).toBeVisible();
  await expect(main.getByText(nurse.username, { exact: true })).toHaveCount(0);
  expect(requests).toEqual([{ method: "DELETE", path: `/admin/users/${nurse.id}` }]);
  expect(errors).toEqual([]);
});

test("Onboarding and verification emails are sent from the row menu", async ({ page }) => {
  const { errors, requests, openMenu } = await usersPage(page, ({ request, path }) => {
    if (request.method() !== "POST") return undefined;
    if (path === `/admin/users/${nurse.id}/onboarding-email`) return { status: 204 };
    if (path === `/admin/users/${nurse.id}/verification-email`)
      return {
        status: 429,
        json: { success: false, error: { message: "Too many emails. Try again in a minute." } },
      };
    return undefined;
  });

  // A verified account is offered only the onboarding email.
  await openMenu(admin.username);
  await expect(page.getByRole("menuitem", { name: "Resend onboarding email" })).toBeVisible();
  await expect(page.getByRole("menuitem", { name: "Send verification email" })).toHaveCount(0);
  await page.keyboard.press("Escape");

  await openMenu(nurse.username);
  await page.getByRole("menuitem", { name: "Resend onboarding email" }).click();
  await expect(page.getByText(`Sent to ${nurse.email}.`)).toBeVisible();

  await openMenu(nurse.username);
  await page.getByRole("menuitem", { name: "Send verification email" }).click();
  await expect(page.getByText("Too many emails. Try again in a minute.")).toBeVisible();

  expect(requests).toEqual([
    { method: "POST", path: `/admin/users/${nurse.id}/onboarding-email` },
    { method: "POST", path: `/admin/users/${nurse.id}/verification-email` },
  ]);
  expect(errors).toEqual([]);
});

test("An administrator ends one of a user's sessions, then signs them out everywhere", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const sessions = [
    {
      id: "session-laptop",
      ipAddress: "10.0.0.5",
      start: 1765600000000,
      lastAccess: 1765610000000,
      clients: { "uuid-portal": "moh-portal", "uuid-clims": "clims" },
    },
    {
      id: "session-phone",
      ipAddress: "10.0.0.9",
      start: 1765601000000,
      lastAccess: 1765611000000,
      clients: { "uuid-portal": "moh-portal" },
    },
  ];
  const { errors, requests, openMenu } = await usersPage(page, ({ request, path }) => {
    const base = `/admin/users/${nurse.id}`;
    if (path === `${base}/sessions` && request.method() === "GET") return { data: sessions };
    if (request.method() === "DELETE" && path.startsWith(`${base}/sessions/`)) {
      sessions.splice(
        sessions.findIndex((session) => path.endsWith(session.id)),
        1,
      );
      return { status: 204 };
    }
    if (request.method() === "POST" && path === `${base}/logout`) {
      sessions.length = 0;
      return { status: 204 };
    }
    return undefined;
  });

  await openMenu(nurse.username);
  await page.getByRole("menuitem", { name: "Sessions" }).click();
  const table = page.getByRole("table", { name: `Sessions of ${nurse.username}` });
  await expect(table.getByRole("row")).toHaveCount(3);
  await expect(table.getByText("clims")).toBeVisible();
  await expectPinnedPanelActions(page.getByRole("dialog", { name: "User sessions", exact: true }));
  expect(
    await page
      .getByRole("dialog", { name: "User sessions", exact: true })
      .locator(".app-side-panel__body")
      .evaluate((element) => element.scrollWidth > element.clientWidth),
  ).toBe(false);
  await page.getByRole("searchbox", { name: "Search sessions" }).fill("10.0.0.9");
  await expect(table.getByRole("row")).toHaveCount(2);
  await expect(
    page.getByText("Signs out all 2 sessions, including sessions hidden by search."),
  ).toBeVisible();
  await page.getByRole("searchbox", { name: "Search sessions" }).fill("");

  await table
    .getByRole("row")
    .filter({ hasText: "10.0.0.9" })
    .getByRole("button", { name: "End" })
    .click();
  await expect(table.getByRole("row")).toHaveCount(2);

  await page.getByRole("button", { name: "Sign out everywhere" }).click();
  await page
    .getByRole("dialog", { name: `Sign ${nurse.username} out everywhere?` })
    .getByRole("button", { name: "Sign out everywhere" })
    .click();
  await expect(page.getByText(`${nurse.username} is not signed in anywhere.`)).toBeVisible();

  expect(requests).toEqual([
    { method: "DELETE", path: `/admin/users/${nurse.id}/sessions/session-phone` },
    { method: "POST", path: `/admin/users/${nurse.id}/logout` },
  ]);
  expect(errors).toEqual([]);
});

test("Last login shows recorded sign-ins and filters users without history", async ({ page }) => {
  const timestamp = "2026-12-14T08:30:00Z";
  const { main, errors } = await usersPage(page, ({ path, users }) => {
    if (path === "/admin/users") {
      return {
        data: users.map((user) => ({
          ...user,
          lastLoginAt: user.id === admin.id ? timestamp : null,
        })),
      };
    }
  });
  const expectedDate = await page.evaluate(
    (value) =>
      new Intl.DateTimeFormat(undefined, {
        dateStyle: "medium",
        timeStyle: "short",
      }).format(new Date(value)),
    timestamp,
  );
  await expect(
    main
      .getByRole("row")
      .filter({ hasText: admin.username })
      .getByText(expectedDate, { exact: true }),
  ).toBeVisible();
  await expect(
    main
      .getByRole("row")
      .filter({ hasText: nurse.username })
      .getByText("Not recorded", { exact: true }),
  ).toBeVisible();
  await main.getByText("No recorded login", { exact: true }).click();
  await expect(main.getByRole("checkbox", { name: "No recorded login" })).toBeChecked();
  await expect(main.getByText(admin.username, { exact: true })).toHaveCount(0);
  await expect(main.getByText(nurse.username, { exact: true })).toBeVisible();
  expect(errors).toEqual([]);
});

test("Edit user keeps actions visible on mobile and preserves a failed submission", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const payloads = [];
  const { openMenu, errors } = await usersPage(page, ({ path, request, users }) => {
    if (path === "/admin/users" && request.method() === "GET")
      return {
        data: users.map((person) => ({
          ...person,
          firstName: "Nurse",
          lastName: "Akello",
          realmRoles: ["default-roles-moh"],
        })),
      };
    if (path.endsWith("/user-access/assignable"))
      return { data: { realmRoles: [], systems: [], permissions: [] } };
    if (request.method() === "PUT") {
      payloads.push(request.postDataJSON());
      return {
        status: 500,
        json: { success: false, error: { message: "Please retry saving this user." } },
      };
    }
  });
  await openMenu(nurse.username);
  await page.getByRole("menuitem", { name: "Edit user", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Edit user", exact: true });
  const save = panel.getByRole("button", { name: "Save changes", exact: true });
  await expect(save).toBeDisabled();
  await expect(save).toBeInViewport();
  await expectPinnedPanelActions(panel);
  await panel.getByRole("textbox", { name: "First name", exact: false }).fill("Updated");
  await save.click();
  await expect(panel.getByText("Please retry saving this user.")).toBeVisible();
  await expect(panel.getByRole("textbox", { name: "First name", exact: false })).toHaveValue(
    "Updated",
  );
  await expect(save).toBeEnabled();
  // Roles change in Roles and access; the profile save never sends them.
  expect(payloads[0].realm_roles).toBeUndefined();
  await panel.getByRole("button", { name: "Reset changes" }).click();
  await expect(panel.getByRole("textbox", { name: "First name", exact: false })).toHaveValue(
    "Nurse",
  );
  await expect(save).toBeDisabled();
  expect(errors).toEqual([]);
});
