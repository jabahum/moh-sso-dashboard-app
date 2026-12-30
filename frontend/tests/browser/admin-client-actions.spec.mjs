import { expectPinnedPanelActions } from "./panel-assertions.mjs";
// Row actions on the Clients page.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "clients-admin",
  isAdmin: true,
  isUser: true,
  enabled: true,
  emailVerified: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "clients:read", "clients:write"],
  systems: [],
  accessibleSystems: [],
};

const clims = {
  id: "kc-uuid-clims",
  clientId: "clims",
  name: "CLIMS",
  enabled: true,
  publicClient: false,
  redirectUris: [],
};
const portal = {
  id: "kc-uuid-portal",
  clientId: "moh-portal",
  name: "Portal",
  enabled: true,
  publicClient: true,
  redirectUris: [],
};

const API = "http://127.0.0.1:5417/ssobackend/api/v1";

/**
 * Serves the Clients page. `handle` may return a reply for a request, as
 * `{ status, json }`, `{ data }` or `{ status }`; anything else gets the defaults.
 */
async function clientsPage(page, handle = () => undefined) {
  const errors = [];
  const requests = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (request.method() !== "GET") requests.push({ method: request.method(), path });
    const reply = handle({ request, path });
    if (reply) {
      if ("data" in reply) return ok(reply.data);
      if (reply.json) return route.fulfill({ status: reply.status ?? 200, json: reply.json });
      return route.fulfill({ status: reply.status ?? 204, body: "" });
    }
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/clients") return ok([clims, portal]);
    return ok([]);
  });
  await page.goto("/admin/clients");
  const main = page.locator("#main-content");
  await expect(main.getByText("CLIMS", { exact: true })).toBeVisible();
  const openMenu = async (name) => {
    await main
      .getByRole("row")
      .filter({ has: page.getByText(name, { exact: true }) })
      .getByRole("button", { name: /options|actions/i })
      .click();
  };
  return { errors, requests, main, openMenu };
}

test("A confidential client's secret is rotated and shown once", async ({ page }) => {
  const { errors, requests, openMenu } = await clientsPage(page, ({ request, path }) => {
    if (request.method() === "POST" && path === `/clients/${clims.id}/secret`)
      return { data: { clientId: "clims", secret: "s3cr3t-rotated-value" } };
    return undefined;
  });

  // Public clients have no secret to rotate.
  await openMenu("Portal");
  await expect(page.getByRole("menuitem", { name: "Rotate secret" })).toHaveCount(0);
  await page.keyboard.press("Escape");

  await openMenu("CLIMS");
  await page.getByRole("menuitem", { name: "Rotate secret" }).click();
  const confirm = page.getByRole("dialog", { name: "Rotate the secret of clims?" });
  await expect(confirm.getByText("stops working at once", { exact: false })).toBeVisible();
  await confirm.getByRole("button", { name: "Rotate secret" }).click();

  const shown = page.getByRole("dialog", { name: "New secret for clims" });
  await expect(shown.getByRole("textbox", { name: "New client secret" })).toHaveValue(
    "s3cr3t-rotated-value",
  );
  await shown.getByRole("button", { name: "I have copied it" }).click();
  await expect(shown).toBeHidden();

  // Opening it again starts over: the old secret is not kept on the page.
  await openMenu("CLIMS");
  await page.getByRole("menuitem", { name: "Rotate secret" }).click();
  await expect(page.getByRole("dialog", { name: "Rotate the secret of clims?" })).toBeVisible();
  await expect(page.getByText("s3cr3t-rotated-value")).toHaveCount(0);

  expect(requests).toEqual([{ method: "POST", path: `/clients/${clims.id}/secret` }]);
  expect(errors).toEqual([]);
});

test("A client's sessions are listed and everyone is signed out", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const sessions = [
    {
      id: "s1",
      userId: "u1",
      username: "nurse.akello",
      ipAddress: "10.0.0.5",
      start: 1765600000000,
      lastAccess: 1765610000000,
      clients: ["clims", "moh-portal"],
    },
    {
      id: "s2",
      userId: "u2",
      username: "dr.okello",
      ipAddress: "10.0.0.9",
      start: 1765601000000,
      lastAccess: 1765611000000,
      clients: ["clims"],
    },
  ];
  const { errors, requests, openMenu } = await clientsPage(page, ({ request, path }) => {
    if (request.method() === "GET" && path === `/clients/${clims.id}/sessions`)
      return { data: { sessions, more: false } };
    if (request.method() === "POST" && path === `/clients/${clims.id}/logout`) {
      const ended = sessions.length;
      sessions.length = 0;
      return { data: { ended, failed: 0, pending: 0, complete: true, remaining: 0 } };
    }
    return undefined;
  });

  await openMenu("CLIMS");
  await page.getByRole("menuitem", { name: "Sessions" }).click();
  const table = page.getByRole("table", { name: "Sessions using clims" });
  await expect(table.getByRole("row")).toHaveCount(3);
  await expect(table.getByText("dr.okello")).toBeVisible();
  await expectPinnedPanelActions(
    page.getByRole("dialog", { name: "Application sessions", exact: true }),
  );
  expect(
    await page
      .getByRole("dialog", { name: "Application sessions", exact: true })
      .locator(".app-side-panel__body")
      .evaluate((element) => element.scrollWidth > element.clientWidth),
  ).toBe(false);
  await page.getByRole("searchbox", { name: "Search sessions" }).fill("dr.okello");
  await expect(table.getByRole("row")).toHaveCount(2);
  await expect(
    page.getByText("Signs out all 2 sessions, including sessions hidden by search."),
  ).toBeVisible();
  await page.getByRole("searchbox", { name: "Search sessions" }).fill("");

  await page.getByRole("button", { name: "Sign everyone out" }).click();
  await page
    .getByRole("dialog", { name: "Sign everyone out of clims?" })
    .getByRole("button", { name: "Sign everyone out" })
    .click();
  await expect(page.getByText("2 sessions that used clims were ended.")).toBeVisible();
  await expect(page.getByText("Nobody is signed in to clims.")).toBeVisible();

  expect(requests).toEqual([{ method: "POST", path: `/clients/${clims.id}/logout` }]);
  expect(errors).toEqual([]);
});

test("More sessions than the list holds are never reported as everyone signed out", async ({
  page,
}) => {
  const shown = [
    {
      id: "s1",
      userId: "u1",
      username: "nurse.akello",
      ipAddress: "10.0.0.5",
      start: 1765600000000,
      lastAccess: 1765610000000,
      clients: ["clims"],
    },
    {
      id: "s2",
      userId: "u2",
      username: "dr.okello",
      ipAddress: "10.0.0.9",
      start: 1765601000000,
      lastAccess: 1765611000000,
      clients: ["clims"],
    },
  ];
  // The first attempt is still going when it answers; the second stops with
  // sessions it could not end.
  const answers = [
    { ended: 1000, failed: 0, pending: 200, complete: false, remaining: null },
    { ended: 1800, failed: 12, pending: 0, complete: true, remaining: 12 },
  ];
  const { errors, openMenu } = await clientsPage(page, ({ request, path }) => {
    if (request.method() === "GET" && path === `/clients/${clims.id}/sessions`)
      return { data: { sessions: shown, more: true } };
    if (request.method() === "POST" && path === `/clients/${clims.id}/logout`)
      return { data: answers.shift() };
    return undefined;
  });

  await openMenu("CLIMS");
  await page.getByRole("menuitem", { name: "Sessions" }).click();
  const panel = page.getByRole("dialog", { name: "Application sessions", exact: true });
  await expect(panel.getByText("2+ sessions", { exact: true })).toBeVisible();
  await expect(panel.getByText("the first 2 are shown", { exact: false })).toBeVisible();

  const signOut = async () => {
    await panel.getByRole("button", { name: "Sign everyone out" }).click();
    const confirm = page.getByRole("dialog", { name: "Sign everyone out of clims?" });
    await expect(confirm.getByText("All 2+ sessions end.", { exact: false })).toBeVisible();
    await confirm.getByRole("button", { name: "Sign everyone out" }).click();
  };

  await signOut();
  await expect(
    page.getByText("1000 sessions ended so far. The rest are still being ended.", { exact: false }),
  ).toBeVisible();
  await expect(page.getByText("were ended.", { exact: false })).toHaveCount(0);

  await signOut();
  await expect(
    page.getByText("1800 sessions ended; 12 are still signed in. Try again to end the rest."),
  ).toBeVisible();
  expect(errors).toEqual([]);
});

test("Client settings can be reset and role catalog failures can be retried and searched", async ({
  page,
}) => {
  let attempts = 0;
  const { openMenu, errors, requests } = await clientsPage(page, ({ path, request }) => {
    if (request.method() === "POST" && path === `/admin/clients/${clims.id}/roles`)
      return { status: 204 };
    if (path === `/clients/${clims.id}/roles`) {
      attempts++;
      if (attempts === 1)
        return { status: 500, json: { success: false, error: { message: "Unavailable" } } };
      return {
        data: [
          { id: "viewer", name: "viewer", description: "Read records" },
          { id: "editor", name: "editor", description: "Edit records" },
        ],
      };
    }
  });
  await openMenu("CLIMS");
  await page.getByRole("menuitem", { name: "Edit client", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Edit client", exact: true });
  await expectPinnedPanelActions(panel);
  const save = panel.getByRole("button", { name: "Save changes", exact: true });
  await expect(save).toBeDisabled();
  await panel.getByRole("textbox", { name: "Client name", exact: false }).fill("Changed name");
  await expect(save).toBeEnabled();
  await panel.getByRole("tab", { name: "Client roles", exact: true }).click();
  await panel.getByRole("tab", { name: "Settings · Unsaved", exact: true }).click();
  await expect(panel.getByRole("textbox", { name: "Client name", exact: false })).toHaveValue(
    "Changed name",
  );
  await panel.getByRole("button", { name: "Reset changes" }).click();
  await expect(panel.getByRole("textbox", { name: "Client name", exact: false })).toHaveValue(
    "CLIMS",
  );
  await expect(save).toBeDisabled();
  await panel.getByRole("tab", { name: "Client roles", exact: true }).click();
  await expect(panel.getByText("Roles unavailable", { exact: true })).toBeVisible();
  await panel.getByRole("button", { name: "Retry roles" }).click();
  const search = panel.getByRole("searchbox", { name: "Search client roles" });
  await search.fill("Edit records");
  await expect(panel.getByText("1 of 2 roles")).toBeVisible();
  await expect(panel.getByRole("cell", { name: "editor", exact: true })).toBeVisible();
  await search.fill("missing");
  await expect(panel.getByText("No matching roles", { exact: true })).toBeVisible();
  await panel.getByRole("button", { name: "Clear search", exact: true }).click();
  await expect(panel.getByText("2 of 2 roles")).toBeVisible();
  await panel.getByRole("button", { name: "Add a role", exact: true }).click();
  await expectPinnedPanelActions(panel);
  await expect(panel.getByRole("button", { name: "Save changes", exact: true })).not.toBeVisible();
  await panel.getByRole("textbox", { name: "Role name", exact: true }).fill("new-viewer");
  await expect(panel.getByRole("button", { name: "Add role", exact: true })).toBeEnabled();
  await panel.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(panel.getByRole("button", { name: "Add role", exact: true })).toHaveCount(0);
  await panel.getByRole("button", { name: "Add a role", exact: true }).click();
  await panel.getByRole("textbox", { name: "Role name", exact: true }).fill("new-viewer");
  await panel.getByRole("button", { name: "Add role", exact: true }).click();
  await expect(page.getByText('Role "new-viewer" added', { exact: true })).toBeVisible();
  expect(requests).toEqual([{ method: "POST", path: `/admin/clients/${clims.id}/roles` }]);
  expect(errors).toEqual([]);
});

test("Bulk disable asks first and skips clients that are already disabled", async ({ page }) => {
  const archived = {
    ...portal,
    id: "kc-uuid-archive",
    clientId: "archive",
    name: "Archive",
    enabled: false,
  };
  const { errors, requests, main } = await clientsPage(page, ({ request, path }) => {
    if (request.method() === "GET" && path === "/clients")
      return { data: [clims, portal, archived] };
    if (request.method() === "PATCH" && path.endsWith("/toggle")) return { data: null };
    return undefined;
  });
  const rowFor = (name) =>
    main.getByRole("row").filter({ has: page.getByText(name, { exact: true }) });
  await expect(rowFor("Archive")).toBeVisible();
  await rowFor("CLIMS").locator("label.cds--checkbox-label").click();
  await rowFor("Archive").locator("label.cds--checkbox-label").click();
  const bar = page.getByRole("group", { name: "Client bulk actions" });
  await bar.getByRole("button", { name: "Disable", exact: true }).click();

  // Only CLIMS is still enabled, so only CLIMS is named and disabled.
  const confirm = page
    .getByRole("dialog")
    .filter({ has: page.getByRole("heading", { name: "Disable client" }) });
  await expect(confirm.getByText("CLIMS", { exact: true })).toBeVisible();
  await expect(confirm.getByText("Archive")).toHaveCount(0);
  await confirm.getByRole("button", { name: "Cancel" }).click();
  expect(requests).toEqual([]);

  await bar.getByRole("button", { name: "Disable", exact: true }).click();
  await confirm.getByRole("button", { name: "Disable client" }).click();
  await expect(page.getByText("1 client(s) disabled.")).toBeVisible();
  expect(requests).toEqual([{ method: "PATCH", path: `/clients/${clims.id}/toggle` }]);
  expect(errors).toEqual([]);
});

test("Deleting the only client on the last page goes back a page instead of showing an empty list", async ({
  page,
}) => {
  // Eleven clients: ten fit on the first page, one is alone on the second.
  const clients = [
    clims,
    ...Array.from({ length: 10 }, (_, i) => ({
      id: `kc-uuid-app-${String(i + 1).padStart(2, "0")}`,
      clientId: `app-${String(i + 1).padStart(2, "0")}`,
      name: `App ${String(i + 1).padStart(2, "0")}`,
      enabled: false,
      publicClient: true,
      redirectUris: [],
    })),
  ];
  const { errors, main } = await clientsPage(page, ({ request, path }) => {
    if (request.method() === "GET" && path === "/clients") return { data: clients };
    if (request.method() === "DELETE" && path.startsWith("/clients/")) {
      clients.splice(
        clients.findIndex((c) => `/clients/${c.id}` === path),
        1,
      );
      return { status: 204 };
    }
    return undefined;
  });
  const bodyRows = main.locator("tbody tr");
  await expect(bodyRows).toHaveCount(10);
  await main.getByRole("button", { name: "Next page" }).click();
  await expect(bodyRows).toHaveCount(1);
  // Focus lands on Previous page, whose tooltip covers the row menu.
  await page.keyboard.press("Escape");
  const text = (await bodyRows.first().textContent()) ?? "";
  const target = clients.find((c) => text.includes(c.clientId));

  await bodyRows
    .first()
    .getByRole("button", { name: /options|actions/i })
    .click();
  await page.getByRole("menuitem", { name: "Delete client" }).click();
  const dialog = page.getByRole("dialog").filter({ hasText: `Delete ${target.name}?` });
  await dialog
    .getByRole("textbox", { name: `Type ${target.clientId} to confirm` })
    .fill(target.clientId);
  await dialog.getByRole("button", { name: "Delete client", exact: true }).click();

  // The ten that are left show on the first page; no false empty list.
  await expect(bodyRows).toHaveCount(10);
  await expect(main.getByText("No matching clients")).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("Saving the edit form sends only the settings it shows, without enabled or the admin URL", async ({
  page,
}) => {
  const edited = {
    ...clims,
    description: "Lab system",
    rootUrl: "https://clims.example.invalid",
    baseUrl: "/",
    adminUrl: "https://clims.example.invalid/admin",
    redirectUris: [
      "https://clims.example.invalid/callback",
      "https://clims.example.invalid/silent",
    ],
    webOrigins: ["https://clims.example.invalid"],
    attributes: { "ui.icon": "chemistry" },
  };
  let body;
  const { openMenu, errors } = await clientsPage(page, ({ request, path }) => {
    if (request.method() === "GET" && path === "/clients") return { data: [edited, portal] };
    if (request.method() === "PUT" && path === `/clients/${clims.id}`) {
      body = request.postDataJSON();
      return { data: { ...edited, name: body.name } };
    }
  });
  await openMenu("CLIMS");
  await page.getByRole("menuitem", { name: "Edit client", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Edit client", exact: true });
  await expect(panel.getByRole("textbox", { name: "Icon (optional)" })).toHaveValue("chemistry");
  await panel.getByRole("textbox", { name: "Client name", exact: false }).fill("CLIMS Lab");
  await panel.getByRole("button", { name: "Save changes", exact: true }).click();
  await expect.poll(() => body).toBeTruthy();

  expect(body).toEqual({
    name: "CLIMS Lab",
    description: "Lab system",
    icon: "chemistry",
    publicClient: false,
    rootUrl: "https://clims.example.invalid",
    baseUrl: "/",
    redirectUris: [
      "https://clims.example.invalid/callback",
      "https://clims.example.invalid/silent",
    ],
    webOrigins: ["https://clims.example.invalid"],
  });
  expect(errors).toEqual([]);
});

test("A failed client list shows the server's message", async ({ page }) => {
  await page.route(`${API}/**`, async (route) => {
    const path = new URL(route.request().url()).pathname.replace("/ssobackend/api/v1", "");
    if (path === "/auth/me")
      return route.fulfill({ json: { success: true, data: { user: admin } } });
    if (path === "/clients")
      return route.fulfill({
        status: 502,
        json: {
          success: false,
          error: { code: "KEYCLOAK_UNAVAILABLE", message: "Keycloak did not answer." },
        },
      });
    return route.fulfill({ json: { success: true, data: [] } });
  });
  await page.goto("/admin/clients");
  await expect(page.getByText("Keycloak did not answer.")).toBeVisible();
});
