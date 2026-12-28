// Asking for access from Settings, and an administrator deciding it.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const API = "http://127.0.0.1:5417/ssobackend/api/v1";

const grace = {
  id: "00000000-0000-0000-0000-000000000041",
  username: "grace.akello",
  email: "grace@example.invalid",
  isAdmin: false,
  isUser: true,
  enabled: true,
  emailVerified: true,
  realmRoles: ["user"],
  clientRoles: {},
  permissions: ["portal:access", "systems:launch"],
  systems: ["settings"],
  accessibleSystems: [
    {
      clientId: "settings",
      displayName: "Settings",
      launchUrl: "/apps/settings/profile",
      systemType: "platform",
      displayInLauncher: true,
      displayInSideNav: false,
      roles: [],
    },
  ],
};

const options = [
  {
    clientId: "clims",
    displayName: "CLIMS",
    roles: [
      { name: "clims_access", displayName: "CLIMS access", held: true },
      {
        name: "clims_lab",
        displayName: "Lab technician",
        description: "Enter results",
        held: false,
      },
      { name: "clims_admin", displayName: "CLIMS administrator", held: false },
    ],
  },
  {
    clientId: "dhis2",
    displayName: "Data & Statistics",
    roles: [{ name: "dhis_access", displayName: "Data access", held: true }],
  },
];

async function settingsPage(page, { requests = [], handle = () => undefined } = {}) {
  const calls = [];
  const errors = [];
  const state = { requests: [...requests] };
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data, status = 200) => route.fulfill({ status, json: { success: true, data } });
    if (request.method() !== "GET") {
      calls.push({ method: request.method(), path, body: request.postDataJSON() });
    }
    const reply = handle({ request, path, state });
    if (reply) return route.fulfill({ status: reply.status ?? 200, json: reply.json });
    if (path === "/auth/me") return ok({ user: grace });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/access-requests/options") return ok(options);
    if (path === "/access-requests/mine") return ok(state.requests);
    if (path === "/access-requests" && request.method() === "POST") {
      const created = {
        id: "req-new",
        ...request.postDataJSON(),
        status: "pending",
        createdAt: "2026-12-21 10:00:00+00",
      };
      state.requests = [created, ...state.requests];
      return ok(created, 201);
    }
    const cancel = /^\/access-requests\/([^/]+)\/cancel$/.exec(path);
    if (cancel) {
      state.requests = state.requests.map((r) =>
        r.id === cancel[1] ? { ...r, status: "cancelled" } : r,
      );
      return ok(state.requests.find((r) => r.id === cancel[1]));
    }
    return ok([]);
  });
  await page.goto("/apps/settings/access-requests");
  const main = page.locator("#main-content");
  await expect(main.getByRole("heading", { name: "Access requests", exact: true })).toBeVisible();
  return { calls, errors, main, state };
}

test("A person asks for a role they lack, in their own name, and sees it waiting", async ({
  page,
}) => {
  const { calls, errors, main } = await settingsPage(page);
  // Data & Statistics offers nothing more: its one role is held.
  await main.getByRole("combobox", { name: "Application" }).click();
  await expect(page.getByRole("option", { name: "Data & Statistics" })).toHaveCount(0);
  await page.getByRole("option", { name: "CLIMS" }).click();

  await main.getByRole("combobox", { name: "Role" }).click();
  await expect(page.getByRole("option", { name: "CLIMS access" })).toHaveCount(0);
  await page.getByRole("option", { name: "Lab technician" }).click();
  await expect(main.getByText("Enter results")).toBeVisible();

  const send = main.getByRole("button", { name: "Send request" });
  await expect(send).toBeDisabled();
  await main.getByRole("textbox", { name: "Why do you need it?" }).fill("  I enter lab results  ");
  await send.click();

  await expect(main.getByText(/Your request for Lab technician on CLIMS was sent/)).toBeVisible();
  expect(calls).toEqual([
    {
      method: "POST",
      path: "/access-requests",
      body: { systemClientId: "clims", requestedRole: "clims_lab", reason: "I enter lab results" },
    },
  ]);
  const list = main.getByRole("list", { name: "Your requests" });
  await expect(list.getByText("Lab technician on CLIMS")).toBeVisible();
  await expect(list.getByText("Waiting for review")).toBeVisible();

  // A role already asked for is not offered again.
  await main.getByRole("combobox", { name: "Application" }).click();
  await page.getByRole("option", { name: "CLIMS" }).click();
  await main.getByRole("combobox", { name: "Role" }).click();
  await expect(page.getByRole("option", { name: "Lab technician" })).toHaveCount(0);
  await expect(page.getByRole("option", { name: "CLIMS administrator" })).toBeVisible();
  expect(errors).toEqual([]);
});

test("Decisions show with the reviewer's note, and a waiting request can be withdrawn", async ({
  page,
}) => {
  const { calls, errors, main } = await settingsPage(page, {
    requests: [
      {
        id: "req-old",
        systemClientId: "clims",
        requestedRole: "clims_admin",
        status: "rejected",
        decisionNote: "Ask your lab manager first.",
        createdAt: "2026-12-01 10:00:00+00",
      },
      {
        id: "req-wait",
        systemClientId: "clims",
        requestedRole: "clims_lab",
        status: "pending",
        createdAt: "2026-12-02 10:00:00+00",
      },
    ],
  });
  const list = main.getByRole("list", { name: "Your requests" });
  const items = list.getByRole("listitem");
  // Waiting requests come first.
  await expect(items.first()).toContainText("Lab technician on CLIMS");
  await expect(items.nth(1)).toContainText("Rejected");
  await expect(items.nth(1)).toContainText("Ask your lab manager first.");

  await items.first().getByRole("button", { name: "Withdraw" }).click();
  await expect(main.getByText("Your request was withdrawn.")).toBeVisible();
  await expect(list.getByText("Withdrawn")).toBeVisible();
  expect(calls).toEqual([{ method: "POST", path: "/access-requests/req-wait/cancel", body: null }]);
  expect(errors).toEqual([]);
});

test("A refused request says why", async ({ page }) => {
  const { main } = await settingsPage(page, {
    handle: ({ request, path }) =>
      path === "/access-requests" && request.method() === "POST"
        ? {
            status: 409,
            json: {
              success: false,
              error: {
                code: "ACCESS_REQUEST_PENDING",
                message: "you already asked for this role; the request is waiting for review",
              },
            },
          }
        : undefined,
  });
  await main.getByRole("combobox", { name: "Application" }).click();
  await page.getByRole("option", { name: "CLIMS" }).click();
  await main.getByRole("combobox", { name: "Role" }).click();
  await page.getByRole("option", { name: "Lab technician" }).click();
  await main.getByRole("textbox", { name: "Why do you need it?" }).fill("Results");
  await main.getByRole("button", { name: "Send request" }).click();
  await expect(main.getByText(/already asked for this role/)).toBeVisible();
});

// ---------------------------------------------------------------------------
// The administrator's side, in Roles and access > Governance.

const rbacAdmin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "rbac-admin",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: ["portal:access", "rbac:read", "rbac:write", "rbac:roles:write", "systems:read"],
  systems: [],
  accessibleSystems: [],
  emailVerified: true,
};

const waiting = {
  id: "req-1",
  userId: grace.id,
  username: grace.username,
  systemClientId: "clims",
  requestedRole: "clims_lab",
  reason: "I enter lab results",
  status: "pending",
  createdAt: "2026-12-21 10:00:00+00",
  updatedAt: "2026-12-21 10:00:00+00",
};

async function reviewPanel(page, decide, initial = [waiting]) {
  const calls = [];
  let requests = initial;
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (url.pathname.endsWith("/auth/me")) return ok({ user: rbacAdmin });
    if (url.pathname.endsWith("/admin/rbac/access-requests")) return ok(requests);
    const decision = /\/admin\/rbac\/access-requests\/([^/]+)\/([a-z]+)$/.exec(url.pathname);
    if (decision) {
      calls.push({ decision: decision[2], body: request.postDataJSON() });
      const reply = decide(decision[2]);
      if (reply.status === 200) {
        requests = requests.map((r) =>
          r.id === decision[1] ? { ...r, status: decision[2], decisionNote: reply.note } : r,
        );
      }
      return route.fulfill({ status: reply.status, json: reply.json });
    }
    if (url.pathname.includes("unread")) return ok({ count: 0 });
    return ok([]);
  });
  await page.goto("/admin/rbac");
  const main = page.locator("#main-content");
  await main.getByRole("button", { name: /Portal-wide/ }).click();
  await main.getByRole("tab", { name: "Governance", exact: true }).click();
  await main.getByRole("tab", { name: "Access requests", exact: true }).click();
  return { calls, main };
}

test("Approving gives the role and says so; a failed grant leaves the request waiting", async ({
  page,
}) => {
  let fail = true;
  const { calls, main } = await reviewPanel(page, () =>
    fail
      ? {
          status: 502,
          json: { success: false, error: { message: "Keycloak could not be reached" } },
        }
      : {
          status: 200,
          json: { success: true, data: { ...waiting, status: "approved" } },
          note: "Welcome",
        },
  );
  const card = main.getByRole("article", { name: `Request from ${grace.username}` });
  await expect(card).toContainText("I enter lab results");
  await card.getByRole("textbox", { name: /Note to the requester/ }).fill("Welcome");

  await card.getByRole("button", { name: "Approve and give role" }).click();
  await expect(card.getByText("Keycloak could not be reached")).toBeVisible();
  await expect(card).toBeVisible();

  fail = false;
  await card.getByRole("button", { name: "Approve and give role" }).click();
  await expect(page.getByText(`${grace.username} now has clims_lab on clims.`)).toBeVisible();
  await expect(main.getByText("No requests are waiting for review.")).toBeVisible();
  await expect(main.getByText("Welcome")).toBeVisible();
  expect(calls).toEqual([
    { decision: "approved", body: { note: "Welcome" } },
    { decision: "approved", body: { note: "Welcome" } },
  ]);
});

test("A request a connected system filed says which system asked", async ({ page }) => {
  const fromClims = {
    ...waiting,
    id: "req-2",
    sourceClientId: "clims",
    sourceRequestId: "user-1:clims_lab",
  };
  const { main } = await reviewPanel(
    page,
    () => ({ status: 200, json: { success: true, data: {} } }),
    [fromClims],
  );
  const card = main.getByRole("article", { name: `Request from ${grace.username}` });
  await expect(card.getByText("Asked from clims")).toBeVisible();
  await expect(card).toContainText("I enter lab results");
});
