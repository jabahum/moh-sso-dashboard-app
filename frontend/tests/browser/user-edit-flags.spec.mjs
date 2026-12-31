import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

// The edit form sends "enabled" and "email verified" only when they were
// changed there, so a form opened before someone else disabled the account
// can't turn it back on.
test("editing a user sends the account flags only when they changed", async ({ page }) => {
  const actor = {
    id: "00000000-0000-0000-0000-000000000001",
    username: "current-admin",
    email: "admin@example.invalid",
    enabled: true,
    isAdmin: true,
    isUser: true,
    realmRoles: ["admin"],
    clientRoles: {},
    permissions: ["portal:access", "users:read", "users:write"],
    accessibleSystems: [],
  };
  const other = {
    ...actor,
    id: "00000000-0000-0000-0000-000000000002",
    username: "other-user",
    email: "other@example.invalid",
    firstName: "Grace",
    lastName: "Akello",
    emailVerified: true,
    isAdmin: false,
    realmRoles: ["user"],
  };
  const edits = [];
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (request.method() === "PUT") {
      edits.push(request.postDataJSON());
      return route.fulfill({ json: { success: true, data: other } });
    }
    const data = path.endsWith("/auth/me")
      ? { user: actor }
      : path.endsWith("/users/directory")
        ? directoryPage([actor, other], new URL(route.request().url()))
        : path.endsWith("/users")
          ? [actor, other]
          : path.includes("unread")
            ? { count: 0 }
            : [];
    return route.fulfill({ json: { success: true, data } });
  });
  await page.goto("/admin/users");
  const row = page.getByRole("row").filter({ has: page.getByText("other-user", { exact: true }) });
  const dialog = page.getByRole("dialog", { name: "Edit user", exact: true });

  await row.locator("button.cds--overflow-menu").click();
  await page.getByRole("menuitem", { name: "Edit user", exact: true }).click();
  await dialog.getByRole("textbox", { name: "First name *" }).fill("Gracey");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect.poll(() => edits.length).toBe(1);
  expect(edits[0].first_name).toBe("Gracey");
  expect(edits[0]).not.toHaveProperty("enabled");
  expect(edits[0]).not.toHaveProperty("email_verified");

  await expect(dialog).toHaveCount(0);
  await row.locator("button.cds--overflow-menu").click();
  await page.getByRole("menuitem", { name: "Edit user", exact: true }).click();
  await dialog.locator('label[for="enabled"]').click();
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect.poll(() => edits.length).toBe(2);
  expect(edits[1].enabled).toBe(false);
  expect(edits[1]).not.toHaveProperty("email_verified");
});
