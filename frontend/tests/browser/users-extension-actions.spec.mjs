// The Users app's row-action slot (`users.user.actions`), in the staged portal: the
// first slot hosted by a microfrontend. Contributed actions are menu items after
// the app's own; choosing one opens it in a panel with the user in slotState, and
// only then loads it. Covers off by default, access, failures, the cap,
// configuration and navigation (which closes the panel).
/* global window, document */
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

const SLOT = "users.user.actions";
const REGISTRY_KEY = "@moh-sso/microfrontend/extension-registry";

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
  systems: [],
  accessibleSystems: [],
};
const other = {
  ...actor,
  id: "00000000-0000-0000-0000-000000000002",
  username: "other-user",
  email: "other@example.invalid",
  firstName: "Other",
  lastName: "Person",
};

async function fixture(page, { config } = {}) {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    const data = path.endsWith("/auth/me")
      ? { user: actor }
      : path.endsWith("/users/directory")
        ? directoryPage([actor, other], new URL(route.request().url()))
        : path.endsWith("/users")
          ? [actor, other]
          : path.includes("unread")
            ? { count: 0 }
            : [];
    await route.fulfill({ json: { success: true, data } });
  });
  if (config) {
    await page.route("**/config.js", async (route) => {
      const response = await route.fetch();
      const body = await response.text();
      await route.fulfill({
        response,
        body: `${body}\nObject.assign(window.__APP_CONFIG__, ${JSON.stringify(config)});`,
      });
    });
  }
  return { errors };
}

/**
 * Registers actions once the Users page has registered its slot. Each action's
 * parcel shows the user it was opened for, from slotState, and a button that
 * navigates to `to`.
 */
async function contribute(page, actions) {
  await page.waitForFunction(
    ([key, slot]) => globalThis[Symbol.for(key)]?.getSlot(slot),
    [REGISTRY_KEY, SLOT],
  );
  await page.evaluate(
    ([key, slot, list]) => {
      const registry = globalThis[Symbol.for(key)];
      window.slotLoads ??= {};
      for (const { id, title, order, to = "/apps/news", failures = 0, requirements } of list) {
        registry.registerExtension({
          id,
          module: "@moh-sso/slot-test",
          // EXTENSION_API_VERSION
          apiVersion: 1,
          title,
          requirements,
          defaultSlots: [{ slot, order }],
          load: async () => {
            const attempt = (window.slotLoads[id] ?? 0) + 1;
            window.slotLoads[id] = attempt;
            if (attempt <= failures) throw new Error("offline");
            return {
              mount: async ({ domElement, slotState, navigate }) => {
                const text = document.createElement("p");
                text.textContent = `${title} for ${slotState.user.username} (${slotState.user.email})`;
                const button = document.createElement("button");
                button.type = "button";
                button.textContent = "Go";
                button.addEventListener("click", () => navigate?.(to));
                domElement.append(text, button);
              },
              unmount: async ({ domElement }) => domElement.replaceChildren(),
            };
          },
        });
      }
    },
    [REGISTRY_KEY, SLOT, actions],
  );
}

const enabled = { dashboardExtensions: true };
const slotLoads = (page) => page.evaluate(() => window.slotLoads ?? {});
const row = (page, username) =>
  page.getByRole("row").filter({ has: page.getByText(username, { exact: true }) });
// A click that lands while a closing panel still holds focus can leave the
// menu shut, so click again until it opens.
const openMenu = async (page, username) => {
  await expect(async () => {
    await row(page, username).locator("button.cds--overflow-menu").click();
    await expect(page.getByRole("menuitem", { name: "Edit user", exact: true })).toBeVisible({
      timeout: 2000,
    });
  }).toPass({ timeout: 30000 });
};
const menuItems = (page) =>
  page.getByRole("menuitem").evaluateAll((items) => items.map((item) => item.textContent.trim()));

test("the row menu has only the app's own actions unless extension slots are on", async ({
  page,
}) => {
  const { errors } = await fixture(page);
  await page.goto("/admin/users");
  await openMenu(page, "other-user");
  expect(await menuItems(page)).toEqual([
    "Edit user",
    "Manage roles",
    "Sessions",
    "Disable user",
    "Reset password",
    "Resend onboarding email",
    "Send verification email",
    "Delete user",
  ]);
  const registered = await page.evaluate(
    ([key, slot]) => Boolean(globalThis[Symbol.for(key)]?.getSlot(slot)),
    [REGISTRY_KEY, SLOT],
  );
  expect(registered).toBe(false);
  expect(errors).toEqual([]);
});

test("a contributed action is a menu item that opens in a panel with the row's user", async ({
  page,
}) => {
  const { errors } = await fixture(page, { config: enabled });
  await page.goto("/admin/users");
  await contribute(page, [
    { id: "slot-test.activity", title: "Recent activity", order: 1, to: "/apps/news" },
    {
      id: "slot-test.audit",
      title: "Audit trail",
      order: 2,
      requirements: { requiredPermissions: ["audit:read"] },
    },
  ]);
  await openMenu(page, "other-user");
  await expect(page.getByRole("menuitem", { name: "Recent activity" })).toBeVisible();
  expect(await menuItems(page)).toEqual([
    "Edit user",
    "Manage roles",
    "Sessions",
    "Disable user",
    "Reset password",
    "Resend onboarding email",
    "Send verification email",
    "Recent activity",
    "Delete user",
  ]);
  // Listing the action loads nothing.
  expect(await slotLoads(page)).toEqual({});

  await page.getByRole("menuitem", { name: "Recent activity" }).click();
  await expect(page.getByRole("dialog", { name: "Recent activity: other-user" })).toBeVisible();
  await expect(
    page.getByText("Recent activity for other-user (other@example.invalid)"),
  ).toBeVisible();
  expect(await slotLoads(page)).toEqual({ "slot-test.activity": 1 });

  await page.getByRole("button", { name: "Go", exact: true }).click();
  await expect(page).toHaveURL(/\/apps\/news$/);
  await expect(page.getByText("Recent activity for other-user")).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("each row's panel gets its own user, and a failed action offers a retry", async ({ page }) => {
  const { errors } = await fixture(page, { config: enabled });
  await page.goto("/admin/users");
  await contribute(page, [{ id: "slot-test.flaky", title: "Flaky action", failures: 1 }]);

  await openMenu(page, "current-admin");
  await page.getByRole("menuitem", { name: "Flaky action" }).click();
  await expect(page.getByText("Flaky action could not be shown.")).toBeVisible();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByText("Flaky action for current-admin")).toBeVisible();
  await page.getByRole("button", { name: "Close panel", exact: true }).click();

  await openMenu(page, "other-user");
  await page.getByRole("menuitem", { name: "Flaky action" }).click();
  await expect(page.getByText("Flaky action for other-user")).toBeVisible();
  // The new panel replaced the first one's action.
  await expect(page.getByText("Flaky action for current-admin")).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("configuration hides actions, and the menu offers at most five", async ({ page }) => {
  const { errors } = await fixture(page, {
    config: { ...enabled, extensionSlots: { [SLOT]: { remove: ["slot-test.a1"] } } },
  });
  await page.goto("/admin/users");
  await contribute(
    page,
    [1, 2, 3, 4, 5, 6, 7].map((n) => ({ id: `slot-test.a${n}`, title: `Action ${n}`, order: n })),
  );
  await openMenu(page, "other-user");
  await expect(page.getByRole("menuitem", { name: "Action 6" })).toBeVisible();
  expect((await menuItems(page)).filter((item) => item.startsWith("Action "))).toEqual([
    "Action 2",
    "Action 3",
    "Action 4",
    "Action 5",
    "Action 6",
  ]);
  expect(errors).toEqual([]);
});
