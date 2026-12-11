/* global window */
import { URL } from "node:url";
import { test, expect } from "@playwright/test";

const national = "00000000-0000-0000-0000-000000000001";
const district = "00000000-0000-0000-0000-000000000002";

async function routeBackend(context) {
  const state = { selected: national, requests: 0 };
  const contexts = () => [
    {
      id: national,
      name: "Uganda",
      contextType: "NATIONAL",
      isDefault: true,
      isActive: state.selected === national,
    },
    {
      id: district,
      name: "Test district",
      contextType: "DISTRICT",
      isActive: state.selected === district,
    },
  ];
  await context.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    state.requests++;
    const path = new URL(route.request().url()).pathname;
    let data = [];
    if (path.endsWith("/auth/me"))
      data = {
        user: {
          id: "fixture-admin",
          username: "admin",
          isAdmin: true,
          isUser: true,
          enabled: true,
          realmRoles: ["admin"],
          clientRoles: {},
          permissions: ["portal:access", "clients:read", "notifications:read"],
          systems: [],
          accessibleSystems: [],
          healthContexts: contexts(),
          activeHealthContext: contexts().find((candidate) => candidate.id === state.selected),
        },
      };
    else if (path.endsWith("/me/health-contexts/select")) {
      state.selected = route.request().postDataJSON().contextId;
      data = { contextId: state.selected };
    } else if (path.endsWith("/me/health-contexts")) data = { healthContexts: contexts() };
    else if (path.includes("unread")) data = { count: 0 };
    return route.fulfill({ json: { success: true, data } });
  });
  return state;
}

test("health context changes reach other tabs once, without a refetch loop", async ({
  context,
}) => {
  const state = await routeBackend(context);
  const first = await context.newPage();
  const second = await context.newPage();
  for (const page of [first, second]) {
    await page.goto("/admin/clients");
    await expect(page.getByLabel("Health context", { exact: true })).toHaveValue(national);
  }

  await first.getByLabel("Health context", { exact: true }).selectOption(district);
  await expect(first.getByLabel("Health context", { exact: true })).toHaveValue(district);
  // The other tab follows through the storage event.
  await expect(second.getByLabel("Health context", { exact: true })).toHaveValue(district);

  // Let the refetches the change causes finish, then both tabs must go quiet.
  await first.waitForTimeout(1500);
  const settled = state.requests;
  await first.waitForTimeout(3000);
  expect(
    state.requests - settled,
    "requests while idle after a context change",
  ).toBeLessThanOrEqual(2);
  for (const page of [first, second]) {
    expect(
      await page.evaluate(() => window.localStorage.getItem("moh.activeHealthContextId")),
    ).toBe(district);
  }
});

test("a signed-out tab does not reset a signed-in tab's health context in a loop", async ({
  context,
}) => {
  const state = await routeBackend(context);
  const signedIn = await context.newPage();
  await signedIn.goto("/admin/clients");
  await expect(signedIn.getByLabel("Health context", { exact: true })).toHaveValue(national);

  // Another tab of the same browser whose session has ended.
  const signedOut = await context.newPage();
  let signedOutRequests = 0;
  await signedOut.route("http://127.0.0.1:5417/ssobackend/**", (route) => {
    signedOutRequests++;
    return route.fulfill({
      status: 401,
      json: { success: false, error: { code: "UNAUTHORIZED", message: "Sign in" } },
    });
  });
  await signedOut.goto("/");

  await signedIn.waitForTimeout(2000);
  const settled = state.requests;
  const settledSignedOut = signedOutRequests;
  await signedIn.waitForTimeout(3000);
  expect(state.requests - settled, "signed-in requests while idle").toBeLessThanOrEqual(2);
  expect(
    signedOutRequests - settledSignedOut,
    "signed-out requests while idle",
  ).toBeLessThanOrEqual(2);
  await expect(signedIn.getByLabel("Health context", { exact: true })).toHaveValue(national);
});
