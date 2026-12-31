// Creating a user from the Users page: the account is created, chosen portal
// roles are added to the ones it already has, and the person is emailed a link
// to set a password. A step that fails after creation is reported, not hidden.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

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
    "users:roles:write",
    "rbac:read",
    "rbac:roles:write",
    "health_contexts:read",
    "health_contexts:assign",
  ],
  systems: [],
  accessibleSystems: [],
};
const NEW_ID = "00000000-0000-0000-0000-0000000000aa";
const API = "http://127.0.0.1:5417/ssobackend/api/v1";

async function usersPage(page, { me = admin, handle = () => undefined } = {}) {
  const errors = [];
  const calls = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data, status = 200) => route.fulfill({ status, json: { success: true, data } });
    if (request.method() !== "GET" || path.startsWith("/admin/rbac/user-access/users/")) {
      calls.push({ method: request.method(), path, body: request.postDataJSON() });
    }
    const reply = handle({ request, path });
    if (reply) {
      if (reply.json) return route.fulfill({ status: reply.status ?? 200, json: reply.json });
      return route.fulfill({ status: reply.status ?? 204, body: "" });
    }
    if (path === "/auth/me") return ok({ user: me });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory")
      return ok(directoryPage([admin], new URL(request.url())));
    if (path === "/admin/users" && request.method() === "GET") return ok([admin]);
    if (path === "/admin/users" && request.method() === "POST") {
      const body = request.postDataJSON();
      // A disabled account cannot be emailed yet: the server sends it on enabling.
      const onboardingEmail =
        body.send_invite === false ? "not_requested" : body.enabled === false ? "deferred" : "sent";
      return ok({ ...body, id: NEW_ID, enabled: true, onboardingEmail }, 201);
    }
    if (path === "/admin/rbac/user-access/assignable")
      return ok({
        realmRoles: [{ name: "data_officer", displayName: "Data officer" }],
        systems: [
          {
            clientId: "clims",
            displayName: "CLIMS",
            accessRoles: ["clims_access"],
            roles: [
              { name: "clims_access", displayName: "CLIMS access", enabled: true, permissions: [] },
              { name: "clims_lab", displayName: "Lab technician", enabled: true, permissions: [] },
            ],
          },
        ],
        permissions: [],
      });
    if (path === "/admin/health-contexts")
      return ok([
        { id: "ctx-uganda", code: "UG", name: "Uganda", contextType: "NATIONAL", enabled: true },
        { id: "ctx-masaka", code: "D-MSK", name: "Masaka", contextType: "DISTRICT", enabled: true },
      ]);
    if (path === `/admin/users/${NEW_ID}/health-contexts`)
      return route.fulfill({ status: 204, body: "" });
    if (path === `/admin/rbac/user-access/users/${NEW_ID}` && request.method() === "GET")
      return ok({
        effectiveAccess: {},
        directAccess: { realmRoles: ["user"], clientRoles: {}, permissions: [] },
        assignable: { realmRoles: [], systems: [], permissions: [] },
      });
    if (path === `/admin/rbac/user-access/users/${NEW_ID}`) return ok({ effectiveAccess: {} });
    return ok([]);
  });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  await expect(main.getByText(admin.username, { exact: true })).toBeVisible();
  await main.getByRole("button", { name: "Create user" }).click();
  const panel = page.getByRole("dialog", { name: "Create user", exact: true });
  await expect(panel).toBeVisible();
  return { errors, calls, main, panel };
}

async function fillPerson(panel) {
  await panel.getByRole("textbox", { name: /Username/ }).fill("Ada.Okello");
  await panel.getByRole("textbox", { name: /Email/ }).fill("ada@example.org");
  await panel.getByRole("textbox", { name: /First name/ }).fill("Ada");
  await panel.getByRole("textbox", { name: /Last name/ }).fill("Okello");
}

test("A user is created with a portal role added to the standard one and is emailed", async ({
  page,
}) => {
  const { errors, calls, panel } = await usersPage(page);
  const create = panel.getByRole("button", { name: "Create user", exact: true });
  await expect(create).toBeDisabled();

  await fillPerson(panel);
  await expect(panel.getByRole("textbox", { name: /Username/ })).toHaveValue("ada.okello");
  await panel.getByRole("textbox", { name: "Phone number" }).fill("0772 123 456");
  await panel.getByRole("textbox", { name: "Job title" }).fill("District Biostatistician");
  await panel.getByRole("textbox", { name: "Organisation" }).fill("Masaka DHO");

  await panel.getByRole("combobox", { name: "Work area" }).fill("masaka");
  await page.getByRole("option", { name: "Masaka (district)" }).click();
  await expect(panel.getByText("Include the areas within Masaka")).toBeVisible();

  await panel.getByRole("combobox", { name: "Portal roles" }).click();
  await page.getByRole("option", { name: "Data officer" }).click();
  await panel.getByText(/^Add identity details/).click();
  await panel.getByRole("combobox", { name: "Applications" }).click();
  await page.getByRole("option", { name: "CLIMS" }).click();
  await panel.getByText(/^Add identity details/).click();
  await expect(panel.getByText("CLIMS roles")).toBeVisible();
  await create.click();

  await expect(
    page.getByText("ada.okello was emailed a link to set their password."),
  ).toBeVisible();
  await expect(panel).toBeHidden();
  // The access is read before it is replaced (a refetch after the change may follow).
  const sequence = calls.map((call) => `${call.method} ${call.path}`);
  expect(sequence.slice(0, 3)).toEqual([
    "POST /admin/users",
    `GET /admin/rbac/user-access/users/${NEW_ID}`,
    `PUT /admin/rbac/user-access/users/${NEW_ID}`,
  ]);
  expect(sequence.filter((call) => !call.startsWith("GET"))).toEqual([
    "POST /admin/users",
    `PUT /admin/rbac/user-access/users/${NEW_ID}`,
    `PUT /admin/users/${NEW_ID}/health-contexts`,
  ]);
  expect(calls.find((call) => call.path.endsWith("/health-contexts")).body).toEqual({
    assignments: [
      {
        contextNodeId: "ctx-masaka",
        scopeMode: "NODE_AND_DESCENDANTS",
        isDefault: true,
        source: "PORTAL",
      },
    ],
  });
  expect(calls[0].body).toMatchObject({
    username: "ada.okello",
    email: "ada@example.org",
    first_name: "Ada",
    last_name: "Okello",
    enabled: true,
    phone_number: "0772 123 456",
    job_title: "District Biostatistician",
    organisation: "Masaka DHO",
    // The server sends the one email as it creates the account.
    send_invite: true,
  });
  expect(calls[0].body.realm_roles).toBeUndefined();
  expect(
    calls.find((call) => call.method === "PUT" && call.path.includes("/user-access/")).body,
  ).toEqual({
    realmRoles: ["user", "data_officer"],
    clientRoles: { clims: ["clims_access"] },
  });
  expect(errors).toEqual([]);
});

test("A bad username or phone number is caught before saving", async ({ page }) => {
  const { calls, panel } = await usersPage(page);
  await fillPerson(panel);
  await panel.getByRole("textbox", { name: /Username/ }).fill("ada okello");
  await expect(panel.getByText(/Start with a letter or number/)).toBeVisible();
  await panel.getByRole("textbox", { name: /Username/ }).fill("ada.okello");
  await panel.getByRole("textbox", { name: "Phone number" }).fill("0772");
  await expect(panel.getByText(/Enter a full number/)).toBeVisible();
  await expect(panel.getByRole("button", { name: "Create user", exact: true })).toBeDisabled();
  expect(calls).toEqual([]);
});

test("Without role rights there is no role picker, and the email can be left for later", async ({
  page,
}) => {
  const { calls, panel } = await usersPage(page, {
    me: { ...admin, permissions: ["portal:access", "users:read", "users:write"] },
  });
  await expect(panel.getByRole("combobox", { name: "Portal roles" })).toHaveCount(0);
  await expect(panel.getByRole("combobox", { name: "Applications" })).toHaveCount(0);
  await expect(panel.getByRole("combobox", { name: "Work area" })).toHaveCount(0);
  await expect(panel.getByRole("textbox", { name: "Phone number" })).toBeVisible();
  await fillPerson(panel);
  await panel.getByText("Email them a link to set their password").click();
  await panel.getByRole("button", { name: "Create user", exact: true }).click();
  await expect(page.getByText(/can sign in once they have a password/)).toBeVisible();
  expect(calls.map((call) => `${call.method} ${call.path}`)).toEqual(["POST /admin/users"]);
  expect(calls[0].body.send_invite).toBe(false);
});

test("An existing username is reported in the form, and a failed email after creation is reported", async ({
  page,
}) => {
  let creates = 0;
  const { panel } = await usersPage(page, {
    handle: ({ request, path }) => {
      if (path === "/admin/users" && request.method() === "POST" && ++creates === 1)
        return {
          status: 409,
          json: {
            success: false,
            error: {
              code: "USER_EXISTS",
              message: "An account with this username or email already exists",
            },
          },
        };
      if (path === "/admin/users" && request.method() === "POST")
        return {
          status: 201,
          json: {
            success: true,
            data: { ...request.postDataJSON(), id: NEW_ID, onboardingEmail: "failed" },
          },
        };
    },
  });
  await fillPerson(panel);
  const create = panel.getByRole("button", { name: "Create user", exact: true });
  await create.click();
  await expect(
    panel.getByText("An account with this username or email already exists"),
  ).toBeVisible();
  await expect(panel.getByRole("textbox", { name: /First name/ })).toHaveValue("Ada");

  await create.click();
  await expect(page.getByText('User "ada.okello" created')).toBeVisible();
  await expect(
    page.getByText(/the email to set a password was not sent; send it from the user's actions/),
  ).toBeVisible();
});

test("Editing a user shows their details and can clear one", async ({ page }) => {
  const person = {
    ...admin,
    id: "00000000-0000-0000-0000-000000000002",
    username: "nurse.akello",
    email: "akello@example.invalid",
    isAdmin: false,
    firstName: "Grace",
    lastName: "Akello",
    phoneNumber: "+256772123456",
    jobTitle: "Nurse",
    organisation: "Kalungu HC III",
    permissions: [],
  };
  const updates = [];
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory")
      return ok(directoryPage([admin, person], new URL(request.url())));
    if (path === "/admin/users") return ok([admin, person]);
    if (request.method() === "PUT" && path === `/admin/users/${person.id}`) {
      updates.push(request.postDataJSON());
      return ok({ ...person, organisation: "" });
    }
    return ok([]);
  });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  await main
    .getByRole("row")
    .filter({ has: page.getByText(person.username, { exact: true }) })
    .getByRole("button", { name: /options|actions/i })
    .click();
  await page.getByRole("menuitem", { name: "Edit user", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Edit user", exact: true });
  await expect(panel.getByRole("textbox", { name: /First name/ })).toHaveValue("Grace");
  await expect(panel.getByRole("textbox", { name: "Phone number" })).toHaveValue("+256772123456");
  await expect(panel.getByRole("textbox", { name: "Job title" })).toHaveValue("Nurse");
  await expect(panel.getByRole("combobox", { name: "Work area" })).toHaveCount(0);
  await panel.getByRole("textbox", { name: "Organisation" }).fill("");
  await panel.getByRole("button", { name: "Save changes" }).click();
  await expect(panel).toBeHidden();
  expect(updates[0]).toMatchObject({
    phone_number: "+256772123456",
    job_title: "Nurse",
    organisation: "",
  });
});

test("The table shows work and phone, and search finds people by them", async ({ page }) => {
  const nurse = {
    ...admin,
    id: "00000000-0000-0000-0000-000000000003",
    username: "nurse.akello",
    email: "akello@example.invalid",
    isAdmin: false,
    firstName: "Grace",
    lastName: "Akello",
    phoneNumber: "+256772123456",
    jobTitle: "Nurse",
    organisation: "Kalungu HC III",
    permissions: [],
  };
  await page.route(`${API}/**`, async (route) => {
    const path = new URL(route.request().url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory")
      return ok(directoryPage([admin, nurse], new URL(route.request().url())));
    if (path === "/admin/users") return ok([admin, nurse]);
    return ok([]);
  });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  await expect(main.getByRole("columnheader", { name: "Organisation" })).toBeVisible();
  await expect(main.getByRole("columnheader", { name: "Phone" })).toBeVisible();
  const row = main
    .getByRole("row")
    .filter({ has: page.getByText("nurse.akello", { exact: true }) });
  await expect(row).toContainText("Nurse");
  await expect(row).toContainText("Kalungu HC III");
  await expect(row.getByRole("link", { name: "+256 772 123 456" })).toHaveAttribute(
    "href",
    "tel:+256772123456",
  );
  const adminRow = main
    .getByRole("row")
    .filter({ has: page.getByText(admin.username, { exact: true }) });
  await expect(adminRow.locator('a[href^="tel:"]')).toHaveCount(0);

  const search = main.getByRole("searchbox");
  for (const term of ["0772 123", "kalungu", "nurse"]) {
    await search.fill(term);
    await expect(main.getByText("nurse.akello", { exact: true })).toBeVisible();
    await expect(main.getByText(admin.username, { exact: true })).toBeHidden();
  }
  await search.fill("");

  await page.setViewportSize({ width: 900, height: 900 });
  await expect(main.getByRole("columnheader", { name: "Applications" })).toBeHidden();
  await expect(main.getByRole("columnheader", { name: "Phone" })).toBeHidden();
});

test("Users can be filtered by organisation and by work area", async ({ page }) => {
  const person = (n, username, organisation) => ({
    ...admin,
    id: `00000000-0000-0000-0000-00000000001${n}`,
    username,
    email: `${username}@example.invalid`,
    isAdmin: false,
    organisation,
    permissions: [],
  });
  const nurse = person(1, "nurse.akello", "Kalungu HC III");
  const officer = person(2, "officer.mukasa", "kalungu hc iii");
  const analyst = person(3, "analyst.nambi", "Masaka DHO");
  const areaLookups = [];
  await page.route(`${API}/**`, async (route) => {
    const path = new URL(route.request().url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory") {
      const url = new URL(route.request().url());
      if (url.searchParams.get("work_area")) areaLookups.push(url.searchParams.get("work_area"));
      return ok(
        directoryPage([admin, nurse, officer, analyst], url, {
          areaUsers: { "ctx-masaka": [nurse.id, analyst.id] },
        }),
      );
    }
    if (path === "/admin/users") return ok([admin, nurse, officer, analyst]);
    if (path === "/admin/health-contexts")
      return ok([
        { id: "ctx-uganda", code: "UG", name: "Uganda", contextType: "NATIONAL", enabled: true },
        { id: "ctx-masaka", code: "D-MSK", name: "Masaka", contextType: "DISTRICT", enabled: true },
      ]);
    return ok([]);
  });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  const shown = async (...names) => {
    for (const user of [admin, nurse, officer, analyst]) {
      const cell = main.getByText(user.username, { exact: true });
      if (names.includes(user.username)) await expect(cell).toBeVisible();
      else await expect(cell).toBeHidden();
    }
  };
  await shown("users-admin", "nurse.akello", "officer.mukasa", "analyst.nambi");

  // One entry per organisation, whatever its capitalisation.
  await main.getByRole("combobox", { name: "Organisation" }).click();
  await expect(page.getByRole("option", { name: /Kalungu HC III/i })).toHaveCount(1);
  await page.getByRole("option", { name: "Kalungu HC III" }).click();
  await shown("nurse.akello", "officer.mukasa");

  await main.getByRole("combobox", { name: "Health context" }).fill("masaka");
  await page.getByRole("option", { name: "Masaka (district)" }).click();
  await shown("nurse.akello");
  // Filtered on the server, with the organisation still applied.
  expect([...new Set(areaLookups)]).toEqual(["ctx-masaka"]);

  await main.getByRole("button", { name: "Clear filters" }).first().click();
  await shown("users-admin", "nurse.akello", "officer.mukasa", "analyst.nambi");
  await expect(main.getByRole("combobox", { name: "Health context" })).toHaveValue("");
});

test("The work area filter needs health-context access", async ({ page }) => {
  const limited = {
    ...admin,
    permissions: admin.permissions.filter((p) => !p.startsWith("health_contexts:")),
  };
  await page.route(`${API}/**`, async (route) => {
    const path = new URL(route.request().url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path === "/auth/me") return ok({ user: limited });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory")
      return ok(directoryPage([limited], new URL(route.request().url())));
    if (path === "/admin/users") return ok([limited]);
    return ok([]);
  });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  await expect(main.getByText(admin.username, { exact: true })).toBeVisible();
  await expect(main.getByRole("combobox", { name: "Health context" })).toHaveCount(0);
  // No one has an organisation yet, so there is nothing to filter by.
  await expect(main.getByRole("combobox", { name: "Organisation" })).toHaveCount(0);
});

test("A user created disabled is told the email waits until the account is enabled", async ({
  page,
}) => {
  const { errors, calls, panel } = await usersPage(page, {
    me: { ...admin, permissions: ["portal:access", "users:read", "users:write"] },
  });
  await fillPerson(panel);
  await panel.getByText("User enabled").click();
  await panel.getByRole("button", { name: "Create user", exact: true }).click();
  await expect(
    page.getByText(
      "ada.okello will be emailed a link to set their password when the account is enabled.",
    ),
  ).toBeVisible();
  expect(calls[0].body).toMatchObject({ enabled: false, send_invite: true });
  expect(errors).toEqual([]);
});
