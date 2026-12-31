import { expectPinnedPanelActions } from "./panel-assertions.mjs";
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

const user = {
  id: "00000000-0000-4000-8000-000000000002",
  username: "long.user.name@example.invalid",
  email: "long.user.name@example.invalid",
  enabled: true,
  realmRoles: ["user"],
  clientRoles: {},
};
const admin = {
  ...user,
  id: "00000000-0000-4000-8000-000000000001",
  username: "admin",
  isAdmin: true,
  isUser: true,
  permissions: ["portal:access", "users:read", "users:write", "users:roles:write"],
  systems: [],
  accessibleSystems: [],
};
async function openRoles(page) {
  const requests = [];
  let failSave = true;
  let directAccess = {
    realmRoles: ["default-roles-moh", "user"],
    clientRoles: { clims: ["viewer", "legacy"], account: ["manage-account"] },
    permissions: [],
  };
  const profile = () => ({
    directAccess,
    assignable: {
      realmRoles: [
        { name: "user", displayName: "Portal user", permissions: [] },
        { name: "manager", displayName: "Manager", permissions: [] },
      ],
      systems: [
        {
          clientId: "clims",
          displayName: "CLIMS",
          accessRoles: ["clims_access"],
          roles: [
            { name: "viewer", displayName: "Viewer", enabled: true, permissions: [] },
            {
              name: "editor",
              displayName: "Editor",
              description: "Edit CLIMS records",
              enabled: true,
              permissions: [],
            },
          ],
        },
        {
          clientId: "reports",
          displayName: "Reports",
          accessRoles: ["reports_access"],
          roles: [{ name: "reader", enabled: true, permissions: [] }],
        },
      ],
      permissions: [],
    },
    effectiveAccess: {
      user,
      realmRoles: [...directAccess.realmRoles, "inherited-realm"],
      clientRoles: { ...directAccess.clientRoles, reports: ["reader"] },
      permissions: [{ key: "reports:read", category: "reports" }],
      accessibleSystems: [],
      groups: [{ id: "team", path: "/Reporting team", name: "Reporting team" }],
      grantSources: [
        {
          permissionKey: "reports:read",
          grantedByType: "groupClientRole",
          role: "reader",
          systemClientId: "reports",
          groupId: "team",
        },
      ],
    },
  });
  await page.route("http://127.0.0.1:5417/ssobackend/api/v1/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path.endsWith("/auth/me")) return ok({ user: admin });
    if (path.endsWith("/admin/users/directory"))
      return ok(directoryPage([user], new URL(route.request().url())));
    if (path.endsWith("/admin/users")) return ok([user]);
    if (path.includes("/user-access/users/")) {
      if (request.method() === "PUT") {
        requests.push(request.postDataJSON());
        if (failSave) {
          failSave = false;
          return route.fulfill({
            status: 500,
            json: { success: false, error: { message: "Could not save. Try again." } },
          });
        }
        directAccess = { ...request.postDataJSON(), permissions: [] };
      }
      return ok(profile());
    }
    if (path.includes("unread")) return ok({ count: 0 });
    return ok([]);
  });
  await page.goto("/admin/users");
  await page
    .locator("#main-content")
    .getByRole("row")
    .filter({ has: page.getByText(user.username, { exact: true }) })
    .getByRole("button", { name: /options|actions/i })
    .click();
  await page.getByRole("menuitem", { name: "Manage roles" }).click();
  const panel = page.getByRole("dialog", { name: "Roles and access" });
  await expect(panel.getByText("No unsaved changes", { exact: true })).toBeVisible();
  return { panel, requests };
}
test("Role search, reset, and save retry preserve direct and unmanaged roles", async ({ page }) => {
  const { panel, requests } = await openRoles(page);
  await expectPinnedPanelActions(panel);
  const save = panel.getByRole("button", { name: "Save access", exact: true });
  await expect(save).toBeDisabled();
  await panel.getByText("Selected applications only", { exact: true }).click();
  await expect(panel.getByText("1 of 2 applications")).toBeVisible();
  await expect(
    panel.locator(".user-role-editor__application").filter({ hasText: "Reports" }),
  ).toHaveCount(0);
  const search = panel.getByRole("searchbox", { name: "Search applications and roles" });
  await search.fill("nothing");
  await expect(panel.getByText("No applications match these filters.")).toBeVisible();
  await panel.getByRole("button", { name: "Clear filters" }).click();
  await search.fill("editor");
  const app = panel.locator(".user-role-editor__application").filter({ hasText: "CLIMS" });
  await app.locator("summary").click();
  const roles = app.getByRole("combobox");
  await roles.fill("Editor");
  await app.getByRole("option", { name: "Editor", exact: true }).click();
  await page.keyboard.press("Escape");
  await expect(panel.getByText("1 role to add · 0 roles to remove")).toBeVisible();
  await panel.getByRole("button", { name: "Reset changes" }).click();
  await expect(save).toBeDisabled();
  await roles.fill("Editor");
  await app.getByRole("option", { name: "Editor", exact: true }).click();
  await page.keyboard.press("Escape");
  await save.click();
  await expect(panel.getByText("Could not save. Try again.")).toBeVisible();
  await expect(save).toBeEnabled();
  await save.click();
  await expect(panel.getByText("No unsaved changes", { exact: true })).toBeVisible();
  await expect(save).toBeDisabled();
  expect(requests).toHaveLength(2);
  expect(requests[1].realmRoles).toEqual(["default-roles-moh", "user"]);
  expect(requests[1].clientRoles.clims).toEqual(["legacy", "viewer", "editor"]);
  expect(requests[1].clientRoles.account).toEqual(["manage-account"]);
  expect(requests[1].clientRoles.reports).toBeUndefined();
  await panel.locator(".user-role-editor__reference").first().locator("summary").click();
  await expect(panel.getByText("Reporting team", { exact: true })).toBeVisible();
});
test("Role editor fits mobile and keeps save controls visible", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const { panel } = await openRoles(page);
  await expect.poll(async () => Math.round((await panel.boundingBox()).x)).toBe(0);
  await expect(panel.getByRole("button", { name: "Save access", exact: true })).toBeInViewport();
  await expectPinnedPanelActions(panel);
  const bounds = await panel.boundingBox();
  expect(Math.round(bounds.width)).toBeLessThanOrEqual(390);
  expect(await panel.evaluate((element) => element.scrollWidth > element.clientWidth)).toBe(false);
  expect(
    await panel
      .locator(".app-side-panel__body")
      .evaluate((element) => element.scrollWidth > element.clientWidth),
  ).toBe(false);
  await page.screenshot({ path: "/tmp/moh-role-editor-mobile.png" });
});
