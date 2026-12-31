import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "delete-admin",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: [
    "portal:access",
    "systems:read",
    "rbac:read",
    "rbac:write",
    "rbac:roles:write",
    "clients:read",
    "clients:write",
  ],
  systems: [],
  accessibleSystems: [],
  emailVerified: true,
  requirePwdChange: false,
};

const API = "http://127.0.0.1:5417/ssobackend/api/v1";

function system(clientId, displayName, lifecycleStatus) {
  return {
    clientId,
    displayName,
    lifecycleStatus,
    enabled: lifecycleStatus === "active",
    systemType: "platform",
    launchMode: "internal",
    roles: [],
    accessRoles: [],
  };
}

// A retired application can be deleted after typing its client ID and a
// reason; the Keycloak client goes too only when ticked. Active applications
// offer no delete.
test("A retired application is deleted from the RBAC workspace", async ({ page }) => {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const systems = {
    "old-app": system("old-app", "Old App", "retired"),
    "live-app": system("live-app", "Live App", "active"),
  };
  const deletes = [];
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path.endsWith("/auth/me")) return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path.endsWith("/admin/rbac/systems")) return ok(Object.values(systems));
    const id = path.match(/\/admin\/rbac\/systems\/([^/]+)$/)?.[1];
    if (id && request.method() === "DELETE") {
      deletes.push({ id, body: request.postDataJSON() });
      delete systems[id];
      return ok({ clientId: id, keycloakClientDeleted: true });
    }
    if (id && systems[id]) return ok(systems[id]);
    return ok([]);
  });

  await page.goto("/admin/rbac");
  const main = page.locator("#main-content");

  // The first system (old-app, retired) is selected: its Lifecycle tab offers delete.
  await expect(main.getByText("Status: Retired")).toBeVisible();
  await main.getByRole("tab", { name: "Lifecycle" }).click();
  const remove = main.getByRole("button", { name: "Delete application", exact: true });
  await expect(remove).toBeVisible();
  await remove.click();

  const dialog = page.getByRole("dialog").filter({ hasText: "Delete Old App?" });
  const confirm = dialog.getByRole("button", { name: "Delete application", exact: true });
  await expect(confirm).toBeDisabled();
  await dialog.getByRole("textbox", { name: "Type old-app to confirm" }).fill("old-ap");
  await dialog.getByRole("textbox", { name: "Reason (required)" }).fill("Replaced by New App");
  await expect(confirm).toBeDisabled();
  await dialog.getByRole("textbox", { name: "Type old-app to confirm" }).fill("old-app");
  await dialog.getByText("Also delete the Keycloak client old-app").click();
  await expect(confirm).toBeEnabled();
  await confirm.click();

  await expect(page.getByText("Old App and its Keycloak client were deleted.")).toBeVisible();
  expect(deletes).toEqual([
    {
      id: "old-app",
      body: {
        confirmClientId: "old-app",
        reason: "Replaced by New App",
        deleteKeycloakClient: true,
      },
    },
  ]);

  // The workspace moves on to the remaining, active application: no delete.
  await expect(main.getByRole("combobox", { name: "Selected application" })).toHaveValue(
    /Live App/,
  );
  await main.getByRole("tab", { name: "Lifecycle" }).click();
  await expect(main.getByRole("heading", { name: "Lifecycle" })).toBeVisible();
  await expect(main.getByRole("button", { name: "Delete application", exact: true })).toHaveCount(
    0,
  );
  expect(errors).toEqual([]);
});

// Without clients:write the registry entry can still be deleted, but the
// Keycloak client cannot: the option is not offered and is never sent.
test("Without clients:write a system is deleted without its Keycloak client", async ({ page }) => {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const registryAdmin = {
    ...admin,
    permissions: admin.permissions.filter((permission) => permission !== "clients:write"),
  };
  const systems = { "old-app": system("old-app", "Old App", "retired") };
  const deletes = [];
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path.endsWith("/auth/me")) return ok({ user: registryAdmin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path.endsWith("/admin/rbac/systems")) return ok(Object.values(systems));
    const id = path.match(/\/admin\/rbac\/systems\/([^/]+)$/)?.[1];
    if (id && request.method() === "DELETE") {
      deletes.push(request.postDataJSON());
      delete systems[id];
      return ok({ clientId: id, keycloakClientDeleted: false });
    }
    if (id && systems[id]) return ok(systems[id]);
    return ok([]);
  });

  await page.goto("/admin/rbac");
  const main = page.locator("#main-content");
  await expect(main.getByText("Status: Retired")).toBeVisible();
  await main.getByRole("tab", { name: "Lifecycle" }).click();
  await main.getByRole("button", { name: "Delete application", exact: true }).click();
  const dialog = page.getByRole("dialog").filter({ hasText: "Delete Old App?" });
  await dialog.getByRole("textbox", { name: "Type old-app to confirm" }).fill("old-app");
  await dialog.getByRole("textbox", { name: "Reason (required)" }).fill("Replaced");
  await expect(dialog.getByText("Also delete the Keycloak client old-app")).toHaveCount(0);
  await dialog.getByRole("button", { name: "Delete application", exact: true }).click();
  await expect
    .poll(() => deletes)
    .toEqual([{ confirmClientId: "old-app", reason: "Replaced", deleteKeycloakClient: false }]);
  expect(errors).toEqual([]);
});

// Deleting a client asks for its client ID, and a client the portal still
// registers as an application is refused with the server's reason.
test("Clients are deleted after confirming, and registered ones are refused", async ({ page }) => {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const clients = [
    {
      id: "kc-uuid-old",
      clientId: "old-service",
      name: "Old Service",
      enabled: false,
      publicClient: false,
      redirectUris: [],
    },
    {
      id: "kc-uuid-clims",
      clientId: "clims",
      name: "CLIMS",
      enabled: true,
      publicClient: true,
      redirectUris: [],
    },
  ];
  const deletes = [];
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path.endsWith("/auth/me")) return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    const id = path.match(/\/clients\/([^/]+)$/)?.[1];
    if (id && request.method() === "DELETE") {
      deletes.push(id);
      if (id === "kc-uuid-clims")
        return route.fulfill({
          status: 409,
          json: {
            success: false,
            error: {
              code: "CLIENT_REGISTERED_AS_SYSTEM",
              message:
                "This client is registered as a portal system. Retire and delete the system first.",
            },
          },
        });
      clients.splice(
        clients.findIndex((client) => client.id === id),
        1,
      );
      return route.fulfill({ status: 204, body: "" });
    }
    if (path.endsWith("/clients")) return ok(clients);
    return ok([]);
  });

  await page.goto("/admin/clients");
  const main = page.locator("#main-content");
  const rowFor = (name) =>
    main.getByRole("row").filter({ has: page.getByText(name, { exact: true }) });
  const openDelete = async (name) => {
    await rowFor(name)
      .getByRole("button", { name: /options|actions/i })
      .click();
    await page.getByRole("menuitem", { name: "Delete client" }).click();
  };

  await openDelete("CLIMS");
  let dialog = page.getByRole("dialog").filter({ hasText: "Delete CLIMS?" });
  await dialog.getByRole("textbox", { name: "Type clims to confirm" }).fill("clims");
  await dialog.getByRole("button", { name: "Delete client", exact: true }).click();
  await expect(
    dialog.getByText("This client is registered as a portal system.", { exact: false }),
  ).toBeVisible();
  await dialog.getByRole("button", { name: "Cancel" }).click();

  await openDelete("Old Service");
  dialog = page.getByRole("dialog").filter({ hasText: "Delete Old Service?" });
  const confirm = dialog.getByRole("button", { name: "Delete client", exact: true });
  await expect(confirm).toBeDisabled();
  await dialog.getByRole("textbox", { name: "Type old-service to confirm" }).fill("old-service");
  await confirm.click();
  await expect(page.getByText("Old Service was deleted from Keycloak.")).toBeVisible();

  expect(deletes).toEqual(["kc-uuid-clims", "kc-uuid-old"]);
  expect(errors).toEqual([]);
});
