import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

// Bulk enable confirms first, skips people already enabled, and names the
// ones that could not be changed instead of reporting the whole batch failed.
test("bulk enable confirms, skips the unchanged and names failures", async ({ page }) => {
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
  const person = (n, username, enabled) => ({
    ...actor,
    id: `00000000-0000-0000-0000-00000000000${n}`,
    username,
    email: `${username}@example.invalid`,
    enabled,
    isAdmin: false,
    realmRoles: ["user"],
  });
  const people = [actor, person(2, "ada", false), person(3, "bob", false), person(4, "cy", true)];
  const toggled = [];
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (request.method() === "PATCH") {
      toggled.push(path);
      if (path.includes(people[2].id)) {
        return route.fulfill({
          status: 503,
          json: {
            success: false,
            error: { code: "UNAVAILABLE", message: "Keycloak is unavailable" },
          },
        });
      }
      return route.fulfill({
        json: { success: true, data: { enabled: true, onboardingEmail: "sent" } },
      });
    }
    const data = path.endsWith("/auth/me")
      ? { user: actor }
      : path.endsWith("/users/directory")
        ? directoryPage(people, new URL(route.request().url()))
        : path.endsWith("/users")
          ? people
          : path.includes("unread")
            ? { count: 0 }
            : [];
    return route.fulfill({ json: { success: true, data } });
  });
  await page.goto("/admin/users");
  for (const name of ["ada", "bob", "cy"]) {
    await page
      .getByRole("row")
      .filter({ has: page.getByText(name, { exact: true }) })
      .locator("label.cds--checkbox-label")
      .click();
  }
  const bulkBar = page.getByRole("group", { name: "User bulk actions" });
  await bulkBar.getByRole("button", { name: "Enable", exact: true }).click();

  const dialog = page.getByRole("dialog", { name: "Enable users" });
  await expect(dialog.getByText("Enables these 2 people", { exact: false })).toBeVisible();
  await expect(dialog.getByText("cy will be skipped.")).toBeVisible();
  expect(toggled).toEqual([]);
  await dialog.getByRole("button", { name: "Enable", exact: true }).click();

  await expect.poll(() => toggled.length).toBe(2);
  await expect(page.getByText("1 person not changed")).toBeVisible();
  const report = page.getByText("Not done for bob", { exact: false });
  await expect(report).toBeVisible();
  await expect(report).toContainText("Enabled ada");
  await expect(report).toContainText("Keycloak is unavailable");
  await expect(report).toContainText("Skipped cy: already enabled");
  await expect(report).toContainText("Emailed a link to set a password: ada");
});
