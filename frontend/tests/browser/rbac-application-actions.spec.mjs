// Actions on an application and its groups in the RBAC workspace.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "rbac-admin",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: [
    "portal:access",
    "rbac:read",
    "rbac:write",
    "rbac:roles:write",
    "rbac:permissions:write",
    "systems:read",
  ],
  systems: [],
  accessibleSystems: [],
  emailVerified: true,
  requirePwdChange: false,
};

const alerts = {
  clientId: "alerts",
  displayName: "Alerts Manager",
  enabled: true,
  lifecycleStatus: "active",
  systemType: "external",
  launchMode: "new_tab",
  launchUrl: "https://alerts.example.org",
  roles: [],
  accessRoles: [],
};

const API = "http://127.0.0.1:5417/ssobackend/api/v1";

/**
 * Serves the RBAC workspace. `handle` may return a reply for a request, as
 * `{ status, json }`, `{ data }` or `{ status }`; anything else gets the defaults.
 */
async function rbacPage(page, handle = () => undefined) {
  const errors = [];
  const requests = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (request.method() !== "GET")
      requests.push({ method: request.method(), path, body: request.postDataJSON() });
    const reply = handle({ request, path });
    if (reply) {
      if ("data" in reply) return ok(reply.data);
      if (reply.json) return route.fulfill({ status: reply.status ?? 200, json: reply.json });
      return route.fulfill({ status: reply.status ?? 204, body: "" });
    }
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/rbac/systems") return ok([alerts]);
    if (path === "/admin/rbac/systems/alerts") return ok(alerts);
    if (path === "/admin/platform/scopes") return ok([]);
    return ok([]);
  });
  await page.goto("/admin/rbac");
  const main = page.locator("#main-content");
  await expect(main.getByText("Status: Active")).toBeVisible();
  return { errors, requests, main };
}

test("A machine client is removed with a reason; one identity sync uses is refused", async ({
  page,
}) => {
  const identities = [
    {
      applicationId: "alerts",
      clientId: "alerts-platform",
      subject: "sa-1",
      scopes: [],
      enabled: true,
    },
    {
      applicationId: "alerts",
      clientId: "alerts-sync",
      subject: "sa-2",
      scopes: [],
      enabled: true,
    },
  ];
  const base = "/admin/platform/applications/alerts/identities";
  const { errors, requests, main } = await rbacPage(page, ({ request, path }) => {
    if (path === base) return { data: { identities } };
    if (request.method() !== "DELETE") return undefined;
    if (path === `${base}/alerts-sync`)
      return {
        status: 409,
        json: {
          success: false,
          error: {
            code: "IDENTITY_USED_BY_SYNC",
            message:
              "This machine client is the application's identity sync client. Remove identity sync first.",
          },
        },
      };
    if (path === `${base}/alerts-platform`) {
      identities.splice(0, 1);
      return { data: { removed: true } };
    }
    return undefined;
  });

  await main.getByRole("tab", { name: "Machine clients", exact: true }).click();
  const panel = main.getByRole("region", { name: "Machine clients" });
  const rowFor = (client) =>
    panel.getByRole("row").filter({ has: page.getByRole("cell", { name: client }) });

  await rowFor("alerts-sync").getByRole("button", { name: "Remove" }).click();
  let dialog = page.getByRole("dialog", { name: "Remove alerts-sync?" });
  await expect(dialog.getByRole("button", { name: "Remove", exact: true })).toBeDisabled();
  await dialog.getByRole("textbox", { name: "Reason (required)" }).fill("cleanup");
  await dialog.getByRole("button", { name: "Remove", exact: true }).click();
  await expect(panel.getByText("Remove identity sync first.", { exact: false })).toBeVisible();

  await rowFor("alerts-platform").getByRole("button", { name: "Remove" }).click();
  dialog = page.getByRole("dialog", { name: "Remove alerts-platform?" });
  await dialog.getByRole("textbox", { name: "Reason (required)" }).fill("Moved to the new backend");
  await dialog.getByRole("button", { name: "Remove", exact: true }).click();
  await expect(
    panel.getByText("alerts-platform is no longer bound", { exact: false }),
  ).toBeVisible();
  await expect(rowFor("alerts-platform")).toHaveCount(0);

  expect(requests).toEqual([
    { method: "DELETE", path: `${base}/alerts-sync`, body: { reason: "cleanup" } },
    {
      method: "DELETE",
      path: `${base}/alerts-platform`,
      body: { reason: "Moved to the new backend" },
    },
  ]);
  expect(errors).toEqual([]);
});

test("Identity sync is removed with a reason; one with run history is refused", async ({
  page,
}) => {
  let integration = {
    applicationId: "alerts",
    origin: "https://alerts.example.org",
    syncClientId: "alerts-sync",
    accessRole: "user",
    credentialRef: "env:ALERTS_SYNC",
    accountIdFormat: "uuid",
    contractVersion: "1.1",
    enabled: false,
  };
  let hasHistory = true;
  const base = "/admin/platform/applications/alerts/identity-sync";
  const { errors, requests, main } = await rbacPage(page, ({ request, path }) => {
    if (path === base && request.method() === "GET") return { data: integration };
    if (path === base && request.method() === "DELETE") {
      if (hasHistory)
        return {
          status: 409,
          json: {
            success: false,
            error: {
              code: "IDENTITY_SYNC_IN_USE",
              message: "identity sync integration is still referenced",
            },
          },
        };
      integration = null;
      return { data: { deleted: true } };
    }
    if (path === "/admin/platform/applications/alerts/identities")
      return { data: { identities: [] } };
    return undefined;
  });

  await main.getByRole("tab", { name: "Identity sync", exact: true }).click();
  const remove = main.getByRole("button", { name: "Remove identity sync" });
  await remove.click();
  let dialog = page.getByRole("dialog", { name: "Remove identity sync?" });
  await dialog.getByRole("textbox", { name: "Reason (required)" }).fill("Moving to SCIM");
  await dialog.getByRole("button", { name: "Remove", exact: true }).click();
  await expect(main.getByText("its runs and revocations are kept", { exact: false })).toBeVisible();

  hasHistory = false;
  await remove.click();
  dialog = page.getByRole("dialog", { name: "Remove identity sync?" });
  await dialog.getByRole("textbox", { name: "Reason (required)" }).fill("Registered by mistake");
  await dialog.getByRole("button", { name: "Remove", exact: true }).click();
  await expect(page.getByText("Identity sync removed")).toBeVisible();
  await expect(main.getByRole("button", { name: "Remove identity sync" })).toHaveCount(0);

  expect(requests.filter((request) => request.method === "DELETE")).toEqual([
    { method: "DELETE", path: base, body: { reason: "Moving to SCIM" } },
    { method: "DELETE", path: base, body: { reason: "Registered by mistake" } },
  ]);
  expect(errors).toEqual([]);
});

test("An application is duplicated under a new client ID and opened", async ({ page }) => {
  const systems = [alerts];
  const { errors, requests, main } = await rbacPage(page, ({ request, path }) => {
    if (path === "/admin/rbac/systems") return { data: systems };
    if (path === "/admin/rbac/systems/alerts-staging")
      return {
        data: {
          ...alerts,
          clientId: "alerts-staging",
          displayName: "Alerts (staging)",
          enabled: false,
          lifecycleStatus: "registered",
        },
      };
    if (path === "/admin/rbac/systems/alerts/duplicate" && request.method() === "POST") {
      const body = request.postDataJSON();
      if (body.clientId === "alerts-copy")
        return {
          status: 409,
          json: {
            success: false,
            error: {
              code: "SYSTEM_EXISTS",
              message: "An application with this client ID is already registered.",
            },
          },
        };
      const copy = { ...alerts, ...body, enabled: false, lifecycleStatus: "registered" };
      systems.push(copy);
      return { status: 201, json: { success: true, data: copy } };
    }
    return undefined;
  });

  await main.getByRole("button", { name: "Application actions" }).click();
  await page.getByRole("menuitem", { name: "Duplicate application" }).click();
  const dialog = page.getByRole("dialog", { name: "Duplicate Alerts Manager" });
  const clientId = dialog.getByRole("textbox", { name: "Client ID of the copy" });
  await expect(clientId).toHaveValue("alerts-copy");
  await expect(dialog.getByRole("textbox", { name: "Display name" })).toHaveValue(
    "Alerts Manager (copy)",
  );
  await dialog.getByRole("button", { name: "Duplicate", exact: true }).click();
  await expect(dialog.getByText("already registered")).toBeVisible();

  await clientId.fill("alerts-staging");
  await dialog.getByRole("textbox", { name: "Display name" }).fill("Alerts (staging)");
  await dialog.getByRole("button", { name: "Duplicate", exact: true }).click();
  await expect(page.getByText("Application duplicated")).toBeVisible();
  await expect(dialog).toBeHidden();
  await expect(main.getByRole("combobox", { name: "Selected application" })).toHaveValue(
    "Alerts (staging) (alerts-staging)",
  );
  await expect(main.getByText("Status: Registered")).toBeVisible();

  expect(requests).toEqual([
    {
      method: "POST",
      path: "/admin/rbac/systems/alerts/duplicate",
      body: { clientId: "alerts-copy", displayName: "Alerts Manager (copy)" },
    },
    {
      method: "POST",
      path: "/admin/rbac/systems/alerts/duplicate",
      body: { clientId: "alerts-staging", displayName: "Alerts (staging)" },
    },
  ]);
  expect(errors).toEqual([]);
});

test("An application's manifest is shown with what to fix and can be downloaded", async ({
  page,
}) => {
  const document =
    "apiVersion: portal.moh.go.ug/v1alpha1\nkind: Application\nmetadata:\n  id: alerts\n";
  const { errors, main } = await rbacPage(page, ({ path }) => {
    if (path === "/admin/rbac/systems/alerts/manifest")
      return {
        data: {
          fileName: "alerts.application.yaml",
          document,
          fromImport: false,
          valid: false,
          warnings: ["spec.owner.email is empty; fill it in."],
        },
      };
    return undefined;
  });

  await main.getByRole("button", { name: "Application actions" }).click();
  await page.getByRole("menuitem", { name: "Export manifest" }).click();
  const dialog = page.getByRole("dialog", { name: "Manifest for Alerts Manager" });
  await expect(dialog.getByText("Needs changes before import")).toBeVisible();
  await expect(dialog.getByRole("list", { name: "Before you import it" })).toContainText(
    "spec.owner.email is empty",
  );
  await expect(dialog.getByText("kind: Application")).toBeVisible();
  const downloading = page.waitForEvent("download");
  await dialog.getByRole("button", { name: "Download alerts.application.yaml" }).click();
  const file = await downloading;
  expect(file.suggestedFilename()).toBe("alerts.application.yaml");
  expect(errors).toEqual([]);
});

test("An imported application's launch settings and launch.config are shown read-only", async ({
  page,
}) => {
  const manifestRequests = [];
  const { errors, main } = await rbacPage(page, ({ path }) => {
    if (path === "/admin/rbac/systems/alerts/manifest") {
      manifestRequests.push(path);
      return {
        data: {
          fileName: "alerts.application.yaml",
          document: "kind: Application\n",
          fromImport: true,
          valid: true,
          warnings: [],
          manifest: {
            spec: {
              launch: {
                mode: "microfrontend",
                route: "/apps/extensions/alerts",
                appName: "@moh-extensions/alerts",
                entryUrl: "https://alerts.example.org/single-spa.js",
                config: {
                  keycloakRealm: "moh-realm",
                  apiBaseUrl: "https://alerts.example.org/api",
                },
              },
            },
          },
        },
      };
    }
    return undefined;
  });

  await main.getByRole("tab", { name: "Settings", exact: true }).click();
  // The manifest is fetched only when the launch tab is opened.
  expect(manifestRequests).toEqual([]);
  await main.getByRole("tab", { name: "Launch & visibility" }).click();

  const section = main.getByRole("region", { name: "From the application manifest" });
  await expect(section.getByText("Read-only")).toBeVisible();
  await expect(section).toContainText("Microfrontend");
  await expect(section).toContainText("https://alerts.example.org/single-spa.js");
  const settings = section.getByLabel("Runtime settings");
  await expect(settings.locator("dt")).toHaveText(["apiBaseUrl", "keycloakRealm"]);
  await expect(settings).toContainText("https://alerts.example.org/api");
  await expect(section.getByRole("textbox")).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("An application not imported from a manifest shows no manifest launch section", async ({
  page,
}) => {
  const { errors, main } = await rbacPage(page, ({ path }) => {
    if (path === "/admin/rbac/systems/alerts/manifest")
      return {
        data: {
          fileName: "alerts.application.yaml",
          document: "",
          fromImport: false,
          valid: false,
          warnings: [],
        },
      };
    return undefined;
  });

  await main.getByRole("tab", { name: "Settings", exact: true }).click();
  await main.getByRole("tab", { name: "Launch & visibility" }).click();
  await expect(main.getByLabel("Launch URL", { exact: true })).toBeVisible();
  await expect(main.getByRole("region", { name: "From the application manifest" })).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("A group is duplicated with its grants and opened", async ({ page }) => {
  const dhos = {
    id: "g-1",
    keycloakGroupId: "kc-1",
    path: "/dhos",
    name: "dhos",
    displayName: "District health officers",
    enabled: true,
    memberCount: 12,
    realmRoles: ["portal-user"],
    systemRoles: [],
    permissions: [],
  };
  const groups = [dhos];
  const { errors, requests, main } = await rbacPage(page, ({ request, path }) => {
    if (path === "/admin/rbac/groups") return { data: groups };
    if (path === "/admin/rbac/groups/g-1/duplicate" && request.method() === "POST") {
      const body = request.postDataJSON();
      const copy = {
        ...dhos,
        id: "g-2",
        keycloakGroupId: undefined,
        memberCount: 0,
        path: body.path,
        name: "acting-dhos",
        displayName: body.displayName,
      };
      groups.push(copy);
      return { status: 201, json: { success: true, data: copy } };
    }
    if (path.startsWith("/admin/rbac/groups/") && path.endsWith("/members")) return { data: [] };
    return undefined;
  });

  await main.getByRole("button", { name: "Portal-wide" }).click();
  await main.getByRole("tab", { name: "Groups", exact: true }).click();
  await main.getByRole("button", { name: "Duplicate", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Duplicate District health officers" });
  const path = dialog.getByRole("textbox", { name: "Path of the copy" });
  await expect(path).toHaveValue("/dhos-copy");
  await path.fill("/dhos");
  await expect(dialog.getByRole("button", { name: "Duplicate", exact: true })).toBeDisabled();
  await path.fill("acting-dhos");
  await dialog.getByRole("textbox", { name: "Display name" }).fill("Acting DHOs");
  await dialog.getByRole("button", { name: "Duplicate", exact: true }).click();
  await expect(page.getByText("Group duplicated")).toBeVisible();
  await expect(main.getByRole("heading", { name: "Acting DHOs" })).toBeVisible();

  expect(requests).toEqual([
    {
      method: "POST",
      path: "/admin/rbac/groups/g-1/duplicate",
      body: { path: "/acting-dhos", displayName: "Acting DHOs" },
    },
  ]);
  expect(errors).toEqual([]);
});

test("A new application registers with the form's defaults", async ({ page }) => {
  const { errors, requests, main } = await rbacPage(page, ({ request, path }) => {
    if (path === "/admin/rbac/systems" && request.method() === "POST")
      return {
        data: { ...request.postDataJSON(), lifecycleStatus: "draft", roles: [], accessRoles: [] },
      };
  });
  await main.getByRole("button", { name: "Register application" }).click();
  await main.getByRole("textbox", { name: "Client ID", exact: true }).fill("lab-reports");
  await main.getByRole("textbox", { name: "Display name", exact: true }).fill("Lab Reports");
  await main.getByRole("button", { name: "Register application" }).click();
  await expect.poll(() => requests.filter((r) => r.method === "POST").length).toBe(1);
  const [registration] = requests.filter((r) => r.method === "POST");
  expect(registration.path).toBe("/admin/rbac/systems");
  // Side navigation needs navigation entries, so a new application starts without it.
  expect(registration.body).toMatchObject({ clientId: "lab-reports", displayInSideNav: false });
  expect(errors).toEqual([]);
});

test("A role's permission changes are saved in one request", async ({ page }) => {
  const role = {
    id: "role-1",
    clientId: "alerts",
    name: "alerts_viewer",
    enabled: true,
    permissions: [{ key: "alerts:read" }],
  };
  const permissions = Array.from({ length: 25 }, (_, n) => ({
    key: `alerts:p${n}`,
    description: `Permission ${n}`,
  }));
  const { errors, requests, main } = await rbacPage(page, ({ request, path }) => {
    if (path === "/admin/rbac/systems/alerts") return { data: { ...alerts, roles: [role] } };
    if (path === "/admin/rbac/permissions")
      return { data: [{ key: "alerts:read" }, ...permissions] };
    if (path === "/admin/rbac/roles/role-1/permissions" && request.method() === "PUT")
      return {
        data: { ...role, permissions: request.postDataJSON().assign.map((key) => ({ key })) },
      };
  });
  await main.getByRole("tab", { name: "System roles" }).click();
  await main
    .getByRole("button", { name: /alerts_viewer/ })
    .first()
    .click();
  // 26 changes: more than the per-request limit allowed one by one.
  await main.getByRole("checkbox", { name: /Select all in/ }).check({ force: true });
  await main.getByRole("checkbox", { name: /alerts:read$/ }).uncheck({ force: true });
  await main.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Permissions saved")).toBeVisible();
  const writes = requests.filter((r) => r.path.startsWith("/admin/rbac/roles/"));
  expect(writes).toHaveLength(1);
  expect(writes[0].method).toBe("PUT");
  expect(writes[0].body.assign).toHaveLength(25);
  expect(writes[0].body.remove).toEqual(["alerts:read"]);
  expect(errors).toEqual([]);
});

test("A deleted application shows a message instead of loading forever", async ({ page }) => {
  let deleted = false;
  const { errors, main } = await rbacPage(page, ({ path }) => {
    if (deleted && path === "/admin/rbac/systems/alerts")
      return {
        status: 404,
        json: { success: false, error: { code: "NOT_FOUND", message: "not found" } },
      };
  });
  deleted = true;
  await page.reload();
  await expect(main.getByText("Application no longer exists")).toBeVisible();
  expect(errors).toEqual([]);
});

test("The Systems page opens applications and registration in this workspace", async ({ page }) => {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const pilot = { ...alerts, clientId: "pilot", displayName: "Pilot Reports" };
  await page.route(`${API}/**`, async (route) => {
    const path = new URL(route.request().url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/rbac/systems") return ok([alerts, pilot]);
    if (path === "/admin/rbac/systems/alerts") return ok(alerts);
    if (path === "/admin/rbac/systems/pilot") return ok(pilot);
    return ok([]);
  });
  await page.goto("/admin/systems");
  const main = page.locator("#main-content");
  await main
    .getByRole("row", { name: /Pilot Reports/ })
    .getByRole("button", { name: "Manage" })
    .click();
  await expect(page).toHaveURL(/\/admin\/rbac$/);
  await expect(main.getByRole("combobox").first()).toHaveValue("Pilot Reports (pilot)");

  await page.goto("/admin/systems");
  await main.getByRole("button", { name: "Add system", exact: true }).first().click();
  await expect(page).toHaveURL(/\/admin\/rbac$/);
  await expect(main.getByText("New application", { exact: true }).first()).toBeVisible();
  await expect(main.getByRole("textbox", { name: "Client ID", exact: true })).toBeVisible();
  expect(errors).toEqual([]);
});
