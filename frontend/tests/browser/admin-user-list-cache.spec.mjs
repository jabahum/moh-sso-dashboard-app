// The Users table asks the server for one page at a time: the whole realm is
// never downloaded. Editing or deleting one person refetches that page.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "users-admin",
  email: "admin@example.invalid",
  firstName: "Users",
  lastName: "Admin",
  isAdmin: true,
  isUser: true,
  enabled: true,
  isActive: true,
  emailVerified: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "users:read", "users:write"],
  accessibleSystems: [],
};
const person = (n, username, firstName) => ({
  ...admin,
  id: `00000000-0000-0000-0000-00000000000${n}`,
  username,
  email: `${username}@example.invalid`,
  firstName,
  lastName: "Okello",
  isAdmin: false,
  realmRoles: [],
  permissions: [],
});
const grace = person(2, "grace.okello", "Grace");
const peter = person(3, "peter.okello", "Peter");

test("the Users table loads pages, never the whole realm, and shows edits", async ({ page }) => {
  const errors = [];
  let realmLoads = 0;
  let realm = [admin, grace, peter];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (request.method() === "PUT" && path === `/admin/users/${grace.id}`) {
      const edited = { ...grace, firstName: request.postDataJSON().first_name };
      realm = realm.map((user) => (user.id === grace.id ? edited : user));
      return ok(edited);
    }
    if (request.method() === "DELETE" && path === `/admin/users/${peter.id}`) {
      realm = realm.filter((user) => user.id !== peter.id);
      return route.fulfill({ status: 204, body: "" });
    }
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory") return ok(directoryPage(realm, new URL(request.url())));
    if (path === "/admin/users") {
      realmLoads += 1;
      return ok(realm);
    }
    return ok([]);
  });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  const row = (text) =>
    main.getByRole("row").filter({ has: page.getByText(text, { exact: true }) });
  await expect(main.getByText(peter.username, { exact: true })).toBeVisible();

  await row(grace.username)
    .getByRole("button", { name: /options|actions/i })
    .click();
  await page.getByRole("menuitem", { name: "Edit user", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Edit user", exact: true });
  await dialog.getByRole("textbox", { name: "First name *" }).fill("Gracious");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(row(grace.username)).toContainText("Gracious");

  await row(peter.username)
    .getByRole("button", { name: /options|actions/i })
    .click();
  await page.getByRole("menuitem", { name: "Delete user" }).click();
  const confirm = page.getByRole("dialog").filter({ hasText: `Delete ${peter.username}?` });
  await confirm
    .getByRole("textbox", { name: `Type ${peter.username} to confirm` })
    .fill(peter.username);
  await confirm.getByRole("button", { name: "Delete user", exact: true }).click();
  await expect(main.getByText(peter.username, { exact: true })).toHaveCount(0);

  expect(realmLoads).toBe(0);
  expect(errors).toEqual([]);
});
