// Account requests: a person without an account fills in the portal's request
// form (the questions of the Ministry's access form), and an administrator
// approves it in Users, which creates the account, gives the applications and
// emails the link to set a password. Nothing is created before approval.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

const API = "http://127.0.0.1:5417/ssobackend/api/v1";
const choices = {
  districts: ["Gulu City", "Gulu District", "Masaka District"],
  organisationCategories: [
    "Ministry of Health (MoH)",
    "Implementing Partner",
    "Government (Other)",
    "Funding Partner",
  ],
  partners: ["Baylor Uganda", "MJAP (Makerere Joint AIDS Program)"],
  applications: [
    { clientId: "clims", displayName: "CLIMS" },
    { clientId: "poesgo", displayName: "POES" },
  ],
};

async function signedOutForm(page, { submitStatus = 202 } = {}) {
  const errors = [];
  const sent = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    if (path === "/account-requests/form")
      return route.fulfill({ json: { success: true, data: choices } });
    if (path === "/account-requests" && request.method() === "POST") {
      sent.push(request.postDataJSON());
      if (submitStatus !== 202)
        return route.fulfill({
          status: submitStatus,
          json: {
            success: false,
            error: { code: "VALIDATION_FAILED", message: "Choose your district from the list." },
          },
        });
      return route.fulfill({ status: 202, json: { success: true, data: { received: true } } });
    }
    return route.fulfill({
      status: 401,
      json: { success: false, error: { code: "UNAUTHORIZED", message: "Sign in" } },
    });
  });
  return { errors, sent };
}

async function fillAboutYou(page) {
  await page.getByRole("textbox", { name: "First name" }).fill("Grace");
  await page.getByRole("textbox", { name: "Last name" }).fill("Akello");
  await page.getByRole("textbox", { name: /^Email/ }).fill("grace@example.org");
  await page.getByRole("textbox", { name: "Phone number" }).fill("0772 123456");
  await page.getByRole("textbox", { name: "Job title" }).fill("Biostatistician");
  await page.getByRole("combobox", { name: "District" }).fill("gulu");
  await page.getByRole("option", { name: "Gulu City" }).click();
}

test("A visitor asks for an account from the landing page and is told what happens next", async ({
  page,
}) => {
  const { errors, sent } = await signedOutForm(page);
  await page.goto("/");
  await page.getByRole("button", { name: "Request an account" }).click();
  await expect(page).toHaveURL(/\/request-account$/);
  await expect(page.getByRole("heading", { name: "Request a portal account" })).toBeVisible();

  // Nothing moves on until every question on the first page is answered.
  await page.getByRole("button", { name: "Next" }).click();
  await expect(page.getByText("Enter your first name.")).toBeVisible();
  await expect(page.getByText("Choose your district.")).toBeVisible();

  await fillAboutYou(page);
  await page.getByRole("textbox", { name: "Phone number" }).fill("12");
  await page.getByRole("button", { name: "Next" }).click();
  await expect(
    page.getByText("Enter a phone number such as 0772 123456 or +256 772 123456."),
  ).toBeVisible();
  await page.getByRole("textbox", { name: "Phone number" }).fill("0772 123456");

  await page.getByRole("combobox", { name: "Organization category" }).click();
  await page.getByRole("option", { name: "Implementing Partner" }).click();
  await page.getByRole("button", { name: "Next" }).click();

  // Partners pick from the list, or type a name that is not listed.
  await page.getByRole("combobox", { name: "Organization" }).fill("mjap");
  await page.getByRole("option", { name: "MJAP (Makerere Joint AIDS Program)" }).click();
  await page.getByRole("button", { name: "Send request" }).click();
  await expect(page.getByText("Choose at least one application.")).toBeVisible();
  await page.getByText("CLIMS", { exact: true }).click();
  await page.getByText("POES", { exact: true }).click();
  await page.getByRole("button", { name: "Send request" }).click();

  await expect(page.getByRole("heading", { name: "Request sent" })).toBeVisible();
  await expect(page.getByText("grace@example.org")).toBeVisible();
  expect(sent).toEqual([
    {
      firstName: "Grace",
      lastName: "Akello",
      email: "grace@example.org",
      phoneNumber: "0772 123456",
      jobTitle: "Biostatistician",
      district: "Gulu City",
      organisationCategory: "Implementing Partner",
      organisation: "MJAP (Makerere Joint AIDS Program)",
      applications: ["clims", "poesgo"],
      website: "",
    },
  ]);
  expect(errors).toEqual([]);
});

test("With email confirmation on, the form says to check email and the link confirms the request", async ({
  page,
}) => {
  const errors = [];
  const confirmed = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    if (path === "/account-requests/form")
      return route.fulfill({ json: { success: true, data: choices } });
    if (path === "/account-requests" && request.method() === "POST")
      return route.fulfill({
        status: 202,
        json: { success: true, data: { received: true, confirmEmail: true } },
      });
    if (path === "/account-requests/confirm") {
      const { token } = request.postDataJSON();
      confirmed.push(token);
      if (token === "good-token")
        return route.fulfill({ json: { success: true, data: { confirmed: true } } });
      return route.fulfill({
        status: 410,
        json: {
          success: false,
          error: { code: "ACCOUNT_REQUEST_LINK_INVALID", message: "expired" },
        },
      });
    }
    return route.fulfill({ status: 401, json: { success: false } });
  });

  await page.goto("/request-account");
  await fillAboutYou(page);
  await page.getByRole("combobox", { name: "Organization category" }).click();
  await page.getByRole("option", { name: "Implementing Partner" }).click();
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByRole("combobox", { name: "Organization" }).fill("mjap");
  await page.getByRole("option", { name: "MJAP (Makerere Joint AIDS Program)" }).click();
  await page.getByText("CLIMS", { exact: true }).click();
  await page.getByRole("button", { name: "Send request" }).click();
  await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();
  await expect(page.getByText("grace@example.org")).toBeVisible();

  await page.goto("/request-account/confirm?token=good-token");
  await expect(page.getByRole("heading", { name: "Request confirmed" })).toBeVisible();
  await page.goto("/request-account/confirm?token=old-token");
  await expect(page.getByRole("heading", { name: "This link no longer works" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Request an account" })).toBeVisible();
  expect(confirmed).toEqual(["good-token", "old-token"]);
  expect(errors).toEqual([]);
});

test("A partner that is not listed types its name; a refusal says why and keeps the answers", async ({
  page,
}) => {
  const { sent } = await signedOutForm(page, { submitStatus: 400 });
  await page.goto("/request-account");
  await fillAboutYou(page);
  await page.getByRole("combobox", { name: "Organization category" }).click();
  await page.getByRole("option", { name: "Implementing Partner" }).click();
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByRole("combobox", { name: "Organization" }).fill("not listed");
  await page.getByRole("option", { name: "My organisation is not listed" }).click();
  await page.getByRole("textbox", { name: "Organization name" }).fill("Gulu Health Trust");
  await page.getByText("POES", { exact: true }).click();
  await page.getByRole("button", { name: "Send request" }).click();

  await expect(page.getByText("Choose your district from the list.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Request sent" })).toBeHidden();
  expect(sent[0].organisation).toBe("Gulu Health Trust");
  await page.getByRole("button", { name: "Back" }).click();
  await expect(page.getByRole("textbox", { name: "First name" })).toHaveValue("Grace");
});

/* ---------------- Review in Users ---------------- */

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
const waiting = {
  id: "11111111-1111-1111-1111-111111111111",
  firstName: "Grace",
  lastName: "Akello",
  email: "grace@example.org",
  phoneNumber: "0772 123456",
  jobTitle: "Biostatistician",
  district: "Gulu City",
  organisationCategory: "Implementing Partner",
  organisation: "MJAP (Makerere Joint AIDS Program)",
  applications: ["clims"],
  status: "pending",
  createdAt: "2026-12-20T09:00:00Z",
  suggestedUsername: "grace",
  suggestedWorkArea: { contextId: "ctx-gulu", name: "Gulu City" },
};

async function reviewQueue(page, { approve } = {}) {
  const errors = [];
  const calls = [];
  page.on("pageerror", (error) => errors.push(error.message));
  let requests = [waiting];
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const ok = (data, status = 200) => route.fulfill({ status, json: { success: true, data } });
    if (request.method() !== "GET")
      calls.push({ method: request.method(), path, body: request.postDataJSON() });
    if (path === "/auth/me") return ok({ user: admin });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/admin/users/directory")
      return ok(directoryPage([admin], new URL(request.url())));
    if (path === "/admin/users") return ok([admin]);
    if (path === "/account-requests/form") return ok(choices);
    if (path === "/admin/account-requests") return ok(requests);
    if (path === `/admin/account-requests/${waiting.id}/approve`) {
      const reply = approve?.(request.postDataJSON());
      if (reply) return route.fulfill(reply);
      requests = [];
      return ok({
        request: { ...waiting, status: "approved" },
        userId: "new-user",
        username: request.postDataJSON().username,
        onboardingEmail: "sent",
      });
    }
    if (path === `/admin/account-requests/${waiting.id}/reject`) {
      requests = [];
      return ok({ ...waiting, status: "rejected", decisionNote: request.postDataJSON().note });
    }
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
              { name: "clims_lab", displayName: "Lab technician", enabled: true, permissions: [] },
            ],
          },
          {
            clientId: "admin-console",
            displayName: "Admin console",
            accessRoles: ["admin"],
            roles: [{ name: "admin", displayName: "Admin", enabled: true, permissions: [] }],
          },
        ],
        permissions: [],
      });
    if (path === "/admin/health-contexts")
      return ok([
        { id: "ctx-gulu", code: "C-GUL", name: "Gulu City", contextType: "CITY", enabled: true },
      ]);
    return ok([]);
  });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  await main.getByRole("button", { name: "Account requests (1)" }).click();
  const panel = page.getByRole("dialog", { name: "Account requests", exact: true });
  await expect(panel.getByText("Grace Akello")).toBeVisible();
  await panel.getByRole("button", { name: "Review" }).click();
  return { errors, calls, panel };
}

test("Approving a request creates the account with the applications and work area chosen", async ({
  page,
}) => {
  const { errors, calls, panel } = await reviewQueue(page);
  await expect(panel.getByText("MJAP (Makerere Joint AIDS Program)")).toBeVisible();
  await expect(panel.getByRole("textbox", { name: /Username/ })).toHaveValue("grace");
  await expect(panel.getByRole("combobox", { name: "Work area" })).toHaveValue("Gulu City (city)");
  await expect(panel.getByText("CLIMS roles")).toBeVisible();

  await panel.getByRole("textbox", { name: /Username/ }).fill("grace.akello");
  await panel.getByRole("textbox", { name: /Note/ }).fill("Confirmed with MJAP");
  await panel.getByRole("button", { name: "Approve and create account" }).click();

  await expect(page.getByText("Account grace.akello created")).toBeVisible();
  await expect(panel.getByText("No requests are waiting for review.")).toBeVisible();
  expect(calls).toEqual([
    {
      method: "POST",
      path: `/admin/account-requests/${waiting.id}/approve`,
      body: {
        username: "grace.akello",
        applications: { clims: ["clims_access"] },
        workArea: { contextId: "ctx-gulu", includeBelow: true },
        note: "Confirmed with MJAP",
      },
    },
  ]);
  expect(errors).toEqual([]);
});

test("A taken username leaves the request waiting with the reason; rejecting creates nothing", async ({
  page,
}) => {
  const { calls, panel } = await reviewQueue(page, {
    approve: () => ({
      status: 409,
      json: {
        success: false,
        error: { code: "USER_EXISTS", message: "That username or email already has an account." },
      },
    }),
  });
  await panel.getByRole("button", { name: "Approve and create account" }).click();
  await expect(panel.getByText("That username or email already has an account.")).toBeVisible();
  await expect(panel.getByRole("button", { name: "Approve and create account" })).toBeEnabled();

  await panel.getByRole("textbox", { name: /Note/ }).fill("Already has an account");
  await panel.getByRole("button", { name: "Reject" }).click();
  await expect(page.getByText("Request rejected")).toBeVisible();
  expect(calls.map((call) => call.path)).toEqual([
    `/admin/account-requests/${waiting.id}/approve`,
    `/admin/account-requests/${waiting.id}/reject`,
  ]);
  expect(calls[1].body).toEqual({ note: "Already has an account", email_applicant: true });
});

test("a request that looks made up can be rejected without emailing the address", async ({
  page,
}) => {
  const { calls, panel } = await reviewQueue(page);
  const box = panel.getByRole("checkbox", { name: /email the decision to this address/ });
  await expect(box).toBeChecked();
  await panel.locator('label[for="accountRequestEmailDecision"]').click();
  await expect(box).not.toBeChecked();
  await panel.getByRole("button", { name: "Reject" }).click();
  await expect(page.getByText(/was not emailed/)).toBeVisible();
  expect(calls.at(-1)).toMatchObject({
    path: `/admin/account-requests/${waiting.id}/reject`,
    body: { note: "", email_applicant: false },
  });
});
