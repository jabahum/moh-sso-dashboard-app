// The Users table as a directory: who has which application and health
// context, filtering and sorting by them, and changing many people at once.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

const API = "http://127.0.0.1:5417/ssobackend/api/v1";

const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "users-admin",
  email: "admin@example.invalid",
  isAdmin: true,
  isUser: true,
  enabled: true,
  isActive: true,
  emailVerified: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: [
    "portal:access",
    "users:read",
    "users:write",
    "rbac:read",
    "rbac:roles:write",
    "health_contexts:read",
    "health_contexts:assign",
  ],
  systems: [],
  accessibleSystems: [],
};

const person = (n, username, extra = {}) => ({
  ...admin,
  id: `00000000-0000-0000-0000-00000000002${n}`,
  username,
  email: `${username}@example.invalid`,
  isAdmin: false,
  realmRoles: ["user"],
  permissions: [],
  ...extra,
});
const sarah = person(1, "s.nambi", {
  firstName: "Sarah",
  lastName: "Nambi",
  organisation: "Ministry of Health",
  jobTitle: "Biostatistician",
  lastLoginAt: "2026-12-21T08:12:00Z",
});
const joseph = person(2, "j.okello", {
  firstName: "Joseph",
  lastName: "Okello",
  organisation: "Ministry of Health",
  lastLoginAt: "2026-12-20T09:00:00Z",
});
const amos = person(3, "a.kato", {
  firstName: "Amos",
  lastName: "Kato",
  emailVerified: false,
  email: "",
  lastLoginAt: null,
});

async function directory(page, { me = admin, handle = () => undefined } = {}) {
  const calls = [];
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data, status = 200) => route.fulfill({ status, json: { success: true, data } });
    if (request.method() !== "GET") {
      calls.push({ method: request.method(), path, body: request.postDataJSON() });
    }
    const reply = handle({ request, path });
    if (reply) return route.fulfill({ status: reply.status ?? 200, json: reply.json });
    if (path === "/auth/me") return ok({ user: me });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory")
      return ok(
        directoryPage([admin, sarah, joseph, amos], new URL(request.url()), {
          applications: [
            { clientId: "clims", displayName: "CLIMS" },
            { clientId: "dhis2", displayName: "Data & Statistics" },
          ],
          userApplications: { [sarah.id]: ["clims", "dhis2"], [joseph.id]: ["dhis2"] },
          workAreas: [
            {
              userId: sarah.id,
              contextId: "ctx-masaka",
              name: "Masaka",
              contextType: "DISTRICT",
              scopeMode: "NODE_AND_DESCENDANTS",
              isDefault: true,
              viaGroup: false,
            },
          ],
          areaUsers: { "ctx-masaka": [sarah.id] },
        }),
      );
    if (path === "/admin/users") return ok([admin, sarah, joseph, amos]);
    if (path === "/admin/rbac/user-access/applications")
      return ok({
        applications: [
          { clientId: "clims", displayName: "CLIMS" },
          { clientId: "dhis2", displayName: "Data & Statistics" },
        ],
        users: { [sarah.id]: ["clims", "dhis2"], [joseph.id]: ["dhis2"] },
      });
    if (path === "/admin/health-contexts/user-work-areas")
      return ok([
        {
          userId: sarah.id,
          contextId: "ctx-masaka",
          name: "Masaka",
          contextType: "DISTRICT",
          scopeMode: "NODE_AND_DESCENDANTS",
          isDefault: true,
          viaGroup: false,
        },
      ]);
    if (path === "/admin/health-contexts")
      return ok([
        { id: "ctx-uganda", code: "UG", name: "Uganda", contextType: "NATIONAL", enabled: true },
        { id: "ctx-masaka", code: "D-MSK", name: "Masaka", contextType: "DISTRICT", enabled: true },
        { id: "ctx-rakai", code: "D-RKI", name: "Rakai", contextType: "DISTRICT", enabled: true },
      ]);
    if (path === "/admin/rbac/user-access/assignable")
      return ok({
        realmRoles: [],
        systems: [
          {
            clientId: "clims",
            displayName: "CLIMS",
            accessRoles: ["clims_access"],
            roles: [
              { name: "clims_access", displayName: "CLIMS access", enabled: true, permissions: [] },
            ],
          },
        ],
        permissions: [],
      });
    const access = /^\/admin\/rbac\/user-access\/users\/([^/]+)$/.exec(path);
    if (access && request.method() === "GET")
      return ok({
        effectiveAccess: {},
        directAccess: {
          realmRoles: ["user"],
          clientRoles: access[1] === joseph.id ? { dhis2: ["dhis_access"] } : {},
          permissions: [],
        },
        assignable: { realmRoles: [], systems: [], permissions: [] },
      });
    if (access) return ok({ effectiveAccess: {} });
    const areas = /^\/admin\/users\/([^/]+)\/health-contexts$/.exec(path);
    if (areas && request.method() === "GET")
      return ok(
        areas[1] === sarah.id
          ? [
              {
                id: "a1",
                userId: sarah.id,
                contextNodeId: "ctx-masaka",
                scopeMode: "NODE_AND_DESCENDANTS",
                isDefault: true,
                source: "PORTAL",
              },
            ]
          : [],
      );
    if (areas) return route.fulfill({ status: 204, body: "" });
    if (path.endsWith("/onboarding-email")) return route.fulfill({ status: 204, body: "" });
    return ok([]);
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  await expect(main.getByText("Sarah Nambi", { exact: true })).toBeVisible();
  return { main, calls, errors };
}

const rowOf = (main, name) =>
  main.getByRole("row").filter({ has: main.page().getByText(name, { exact: true }) });

const names = async (main) =>
  (await main.locator("tbody .users-table__name").allInnerTexts()).map((text) => text.trim());

test("The table shows applications and health contexts", async ({ page }) => {
  const { main, errors } = await directory(page);
  for (const header of ["User", "Organisation", "Applications", "Health context", "Status"]) {
    await expect(main.getByRole("columnheader", { name: header })).toBeVisible();
  }
  const sarahRow = rowOf(main, "Sarah Nambi");
  await expect(sarahRow).toContainText("s.nambi@example.invalid");
  await expect(sarahRow).toContainText("Ministry of Health");
  await expect(sarahRow).toContainText("Biostatistician");
  await expect(sarahRow).toContainText("CLIMS, Data & Statistics");
  await expect(sarahRow).toContainText("Masaka district");

  const josephRow = rowOf(main, "Joseph Okello");
  await expect(josephRow).toContainText("Data & Statistics");
  await expect(josephRow).toContainText("Uganda (national)");
  await expect(josephRow).toContainText("Default");

  await expect(rowOf(main, "Amos Kato")).toContainText("Email not verified");
  expect(errors).toEqual([]);
});

test("Users can be filtered by application", async ({ page }) => {
  const { main } = await directory(page);
  // The user list carries no roles, so there is no role filter to offer.
  await expect(main.getByRole("combobox", { name: "Role", exact: true })).toHaveCount(0);
  await main.getByRole("combobox", { name: "Application" }).click();
  await page.getByRole("option", { name: "CLIMS" }).click();
  await expect(main.getByText("Sarah Nambi", { exact: true })).toBeVisible();
  await expect(main.getByText("Joseph Okello", { exact: true })).toBeHidden();

  await main.getByRole("combobox", { name: "Application" }).click();
  await page.getByRole("option", { name: "Data & Statistics" }).click();
  await expect(main.getByText("Joseph Okello", { exact: true })).toBeVisible();
  await expect(main.getByText("Amos Kato", { exact: true })).toBeHidden();
});

test("The table sorts by name and by last sign-in", async ({ page }) => {
  const { main } = await directory(page);
  const header = (name) => main.getByRole("columnheader", { name });

  await header("User").getByRole("button").click();
  await expect
    .poll(() => names(main))
    .toEqual(["Amos Kato", "Joseph Okello", "Sarah Nambi", "users-admin"]);
  await header("User").getByRole("button").click();
  await expect
    .poll(() => names(main))
    .toEqual(["users-admin", "Sarah Nambi", "Joseph Okello", "Amos Kato"]);

  // Newest first; people who never signed in stay last.
  await header("Last sign-in").getByRole("button").click();
  await expect
    .poll(async () => (await names(main)).slice(0, 2))
    .toEqual(["Sarah Nambi", "Joseph Okello"]);
  await header("Last sign-in").getByRole("button").click();
  await expect
    .poll(async () => (await names(main)).slice(0, 2))
    .toEqual(["Joseph Okello", "Sarah Nambi"]);
});

test("Clicking a name opens the person", async ({ page }) => {
  const { main } = await directory(page);
  await main.getByRole("link", { name: "Sarah Nambi" }).click();
  const panel = page.getByRole("dialog", { name: "Edit user", exact: true });
  await expect(panel.getByRole("textbox", { name: /First name/ })).toHaveValue("Sarah");
});

const select = async (main, ...people) => {
  for (const name of people) {
    await rowOf(main, name).locator("label").first().click();
  }
};

test("An application is granted to everyone selected, on top of their access", async ({ page }) => {
  const { main, calls } = await directory(page);
  await select(main, "Sarah Nambi", "Joseph Okello");
  await main.getByRole("button", { name: "Grant application" }).click();
  const dialog = page.getByRole("dialog", { name: /Grant an application/ });
  await dialog.getByRole("combobox", { name: "Application" }).click();
  await page.getByRole("option", { name: "CLIMS" }).click();
  await expect(dialog.getByText("CLIMS roles")).toBeVisible();
  await dialog.getByRole("button", { name: "Grant application" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText(/Gave CLIMS to/)).toBeVisible();

  const puts = calls.filter((call) => call.path.startsWith("/admin/rbac/user-access/users/"));
  const bodyFor = (user) => puts.find((call) => call.path.endsWith(user.id)).body;
  expect(puts).toHaveLength(2);
  expect(bodyFor(sarah)).toEqual({
    realmRoles: ["user"],
    clientRoles: { clims: ["clims_access"] },
  });
  expect(bodyFor(joseph)).toEqual({
    realmRoles: ["user"],
    clientRoles: { dhis2: ["dhis_access"], clims: ["clims_access"] },
  });
});

test("A health context becomes everyone's default, keeping their others", async ({ page }) => {
  const { main, calls } = await directory(page);
  await select(main, "Sarah Nambi", "Joseph Okello");
  await main.getByRole("button", { name: "Set health context" }).click();
  const dialog = page.getByRole("dialog", { name: /Set health context/ });
  await dialog.getByRole("combobox", { name: "Health context" }).fill("rakai");
  await page.getByRole("option", { name: "Rakai (district)" }).click();
  await dialog.getByRole("button", { name: "Set health context" }).click();
  await expect(dialog).toBeHidden();

  const puts = calls.filter((call) => call.path.endsWith("/health-contexts"));
  const bodyFor = (user) => puts.find((call) => call.path.includes(user.id)).body;
  expect(puts).toHaveLength(2);
  const rakai = {
    contextNodeId: "ctx-rakai",
    scopeMode: "NODE_AND_DESCENDANTS",
    isDefault: true,
    source: "PORTAL",
  };
  expect(bodyFor(sarah)).toEqual({
    assignments: [
      rakai,
      {
        contextNodeId: "ctx-masaka",
        scopeMode: "NODE_AND_DESCENDANTS",
        isDefault: false,
        source: "PORTAL",
      },
    ],
  });
  expect(bodyFor(joseph)).toEqual({ assignments: [rakai] });
});

test("Invites are resent to everyone with an email, and failures are named", async ({ page }) => {
  const { main, calls } = await directory(page, {
    handle: ({ path }) =>
      path === `/admin/users/${joseph.id}/onboarding-email`
        ? { status: 502, json: { success: false, error: { message: "Mail server down" } } }
        : undefined,
  });
  await select(main, "Sarah Nambi", "Joseph Okello", "Amos Kato");
  await main.getByRole("button", { name: "Resend invite" }).click();
  const dialog = page.getByRole("dialog", { name: /Resend invite/ });
  await expect(dialog.getByText(/a\.kato will be skipped/)).toBeVisible();
  await dialog.getByRole("button", { name: "Send invites" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("1 person not changed")).toBeVisible();
  await expect(page.getByText(/Not done for Joseph Okello/)).toBeVisible();
  await expect(page.getByText(/Skipped Amos Kato: no email address/)).toBeVisible();
  expect(calls.map((call) => call.path).sort()).toEqual([
    `/admin/users/${sarah.id}/onboarding-email`,
    `/admin/users/${joseph.id}/onboarding-email`,
  ]);
});

test("Bulk changes are offered only to admins allowed to make them", async ({ page }) => {
  const { main } = await directory(page, {
    me: { ...admin, permissions: ["portal:access", "users:read", "rbac:read"] },
  });
  await select(main, "Sarah Nambi");
  await expect(main.getByRole("button", { name: "Disable" })).toBeVisible();
  for (const action of ["Grant application", "Set health context", "Resend invite"]) {
    await expect(main.getByRole("button", { name: action })).toHaveCount(0);
  }
  await expect(main.getByRole("columnheader", { name: "Health context" })).toHaveCount(0);
  await expect(main.getByRole("columnheader", { name: "Applications" })).toBeVisible();
});
