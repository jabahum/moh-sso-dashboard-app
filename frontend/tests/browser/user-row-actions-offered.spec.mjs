// The row menu offers only what the server will do: changes to admins with
// users:write, and a password reset only for someone with an email address.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "users-admin",
  email: "admin@example.invalid",
  isAdmin: false,
  isUser: true,
  enabled: true,
  isActive: true,
  emailVerified: true,
  realmRoles: [],
  clientRoles: {},
  permissions: ["portal:access", "users:read", "users:write"],
  accessibleSystems: [],
};
const withEmail = {
  ...admin,
  id: "00000000-0000-0000-0000-000000000002",
  username: "has.email",
  email: "has.email@example.invalid",
  permissions: [],
};
const noEmail = {
  ...withEmail,
  id: "00000000-0000-0000-0000-000000000003",
  username: "no.email",
  email: "",
};

async function openUsers(page, me) {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const path = new URL(route.request().url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path === "/auth/me") return ok({ user: me });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory")
      return ok(directoryPage([me, withEmail, noEmail], new URL(route.request().url())));
    if (path === "/admin/users") return ok([me, withEmail, noEmail]);
    return ok([]);
  });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  await expect(main.getByText(noEmail.username, { exact: true })).toBeVisible();
  const menuOf = async (username) => {
    await main
      .getByRole("row")
      .filter({ has: page.getByText(username, { exact: true }) })
      .locator("button.cds--overflow-menu")
      .click();
    await expect(page.getByRole("menuitem", { name: "Manage roles" })).toBeVisible();
    const items = await page
      .getByRole("menuitem")
      .evaluateAll((nodes) =>
        nodes.map((node) => [node.textContent.trim(), node.hasAttribute("disabled")]),
      );
    await page.keyboard.press("Escape");
    return items;
  };
  return { errors, menuOf };
}

test("an admin who can only read users is offered no changes", async ({ page }) => {
  const { errors, menuOf } = await openUsers(page, {
    ...admin,
    permissions: ["portal:access", "users:read"],
  });
  expect(await menuOf(withEmail.username)).toEqual([
    ["Manage roles", false],
    ["Sessions", false],
  ]);
  expect(errors).toEqual([]);
});

test("a password reset is offered only for someone with an email address", async ({ page }) => {
  const { errors, menuOf } = await openUsers(page, admin);
  expect(await menuOf(withEmail.username)).toContainEqual(["Reset password", false]);
  const items = await menuOf(noEmail.username);
  expect(items).toContainEqual(["Reset password: no email address", true]);
  expect(items.map(([text]) => text)).toContain("Edit user");
  expect(errors).toEqual([]);
});
