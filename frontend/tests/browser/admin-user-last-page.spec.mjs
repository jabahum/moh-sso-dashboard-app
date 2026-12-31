// When the rows on the last page leave the list, the table shows the page
// before instead of an empty "No matching users" page.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

const admin = {
  id: "00000000-0000-0000-0000-000000000000",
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
  accessibleSystems: [],
};
// The admin and ten people fill page 1; zed.last is alone on page 2.
const people = Array.from({ length: 9 }, (_, n) => ({
  ...admin,
  id: `00000000-0000-0000-0000-0000000001${n}0`,
  username: `person${n}`,
  email: `person${n}@example.invalid`,
  firstName: "Amos",
  lastName: `Okello ${n}`,
  isAdmin: false,
  realmRoles: [],
  permissions: [],
}));
const last = {
  ...people[0],
  id: "00000000-0000-0000-0000-000000000999",
  username: "zed.last",
  email: "zed@example.invalid",
  firstName: "Zed",
  lastName: "Last",
};

test("deleting the only row on the last page shows the page before", async ({ page }) => {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  let realm = [admin, ...people, last];
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (request.method() === "DELETE" && path === `/admin/users/${last.id}`) {
      realm = realm.filter((user) => user.id !== last.id);
      return route.fulfill({ status: 204, body: "" });
    }
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory") return ok(directoryPage(realm, new URL(request.url())));
    if (path === "/admin/users") return ok([admin, ...people, last]);
    return ok([]);
  });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  // The list keeps the server's order: zed.last is alone on page 2.
  await expect(main.getByText(people[0].username, { exact: true })).toBeVisible();
  await main.getByRole("button", { name: "Next page" }).click();
  await expect(main.getByText(last.username, { exact: true })).toBeVisible();
  await expect(main.getByRole("row")).toHaveCount(2);

  await main
    .getByRole("row")
    .filter({ has: page.getByText(last.username, { exact: true }) })
    .getByRole("button", { name: /options|actions/i })
    .click();
  await page.getByRole("menuitem", { name: "Delete user" }).click();
  const dialog = page.getByRole("dialog").filter({ hasText: `Delete ${last.username}?` });
  await dialog
    .getByRole("textbox", { name: `Type ${last.username} to confirm` })
    .fill(last.username);
  await dialog.getByRole("button", { name: "Delete user", exact: true }).click();

  await expect(main.getByText(last.username, { exact: true })).toHaveCount(0);
  await expect(main.getByText("No matching users")).toHaveCount(0);
  await expect(main.getByRole("row")).toHaveCount(11);
  expect(errors).toEqual([]);
});
