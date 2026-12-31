import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

test("users cannot disable themselves individually, in bulk, or through profile edits", async ({
  page,
}) => {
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
  };
  const mutations = [];
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (request.method() === "PATCH") {
      mutations.push({ path, body: request.postDataJSON() });
      other.enabled = false;
      return route.fulfill({ status: 204 });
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
  const ownRow = page
    .getByRole("row")
    .filter({ has: page.getByText("current-admin", { exact: true }) });
  const otherRow = page
    .getByRole("row")
    .filter({ has: page.getByText("other-user", { exact: true }) });
  await ownRow.locator("button.cds--overflow-menu").click();
  await expect(
    page.getByRole("menuitem", { name: "Cannot disable your own account" }),
  ).toBeDisabled();
  await page.getByRole("menuitem", { name: "Edit user", exact: true }).click();
  await expect(page.getByRole("checkbox", { name: "User enabled", exact: true })).toBeDisabled();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "Edit user", exact: true })).toHaveCount(0);
  await ownRow.locator("label.cds--checkbox-label").click();
  await expect(ownRow.getByRole("checkbox")).toBeChecked();
  await otherRow.locator("label.cds--checkbox-label").click();
  await expect(otherRow.getByRole("checkbox")).toBeChecked();
  const bulkBar = page.getByRole("group", { name: "User bulk actions" });
  await expect(bulkBar.getByText("2 items selected")).toBeVisible();
  await expect(bulkBar.getByRole("button", { name: "Disable", exact: true })).toBeDisabled();
  await expect(
    page.getByText("Your own account is selected. Deselect it to disable the other users."),
  ).toBeVisible();
  await ownRow.locator("label.cds--checkbox-label").click();
  await expect(ownRow.getByRole("checkbox")).not.toBeChecked();
  await expect(bulkBar.getByText("1 item selected")).toBeVisible();
  await bulkBar.getByRole("button", { name: "Disable", exact: true }).click();
  // Nothing changes until the dialog is confirmed.
  const confirm = page.getByRole("dialog", { name: "Disable users" });
  await expect(confirm).toBeVisible();
  expect(mutations).toEqual([]);
  await confirm.getByRole("button", { name: "Disable", exact: true }).click();
  await expect
    .poll(() => mutations)
    .toEqual([
      { path: `/ssobackend/api/v1/admin/users/${other.id}/toggle`, body: { enabled: false } },
    ]);
  await expect(otherRow.getByText("Disabled", { exact: true })).toBeVisible();
});
