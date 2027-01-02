// Settings -> Notifications: what a person types stays put while the saved
// preferences refresh, a code sent to an old number is dropped, and save
// errors say what the server said.
import { test, expect } from "@playwright/test";
import { URL } from "node:url";

const API = "http://127.0.0.1:5417/ssobackend/api/v1";

test.use({ serviceWorkers: "block" });

const person = {
  id: "00000000-0000-0000-0000-000000000051",
  username: "nurse.amina",
  email: "amina@example.invalid",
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

async function fixture(page, { saveError } = {}) {
  const state = {
    preferences: {
      user_id: person.id,
      email_enabled: true,
      sms_enabled: true,
      phone_number: "+256772000001",
      phone_verified: false,
      phone_verification_required: true,
      quiet_hours_start: "",
      quiet_hours_end: "",
    },
    preferenceReads: 0,
    saves: [],
    codesSent: 0,
    saveError,
  };
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route(`${API}/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/ssobackend/api/v1", "");
    const method = request.method();
    const ok = (data) => route.fulfill({ json: { success: true, data } });
    if (path === "/auth/me") return ok({ user: person });
    if (path.includes("unread")) return ok({ count: 0 });
    if (path === "/notifications/preferences" && method === "GET") {
      state.preferenceReads++;
      return ok(state.preferences);
    }
    if (path === "/notifications/preferences" && method === "PUT") {
      const body = request.postDataJSON();
      state.saves.push(body);
      if (state.saveError) {
        return route.fulfill({
          status: 400,
          json: { success: false, error: { code: "VALIDATION_FAILED", message: state.saveError } },
        });
      }
      const changedPhone = body.phone_number !== state.preferences.phone_number;
      state.preferences = {
        ...state.preferences,
        ...body,
        phone_verified: changedPhone ? false : state.preferences.phone_verified,
      };
      return ok(state.preferences);
    }
    if (path === "/notifications/preferences/phone/verification") {
      state.codesSent++;
      return ok({
        sent_to: state.preferences.phone_number,
        expires_at: new Date(Date.now() + 600_000).toISOString(),
        resend_after: new Date(Date.now() + 60_000).toISOString(),
      });
    }
    if (path === "/notifications/preferences/phone/verify") {
      state.preferences = { ...state.preferences, phone_verified: true };
      return ok(state.preferences);
    }
    return ok([]);
  });
  return { state, errors };
}

test("edits survive the preferences refreshing after the phone is verified", async ({ page }) => {
  const { state, errors } = await fixture(page);
  await page.goto("/apps/settings/notifications");
  const main = page.locator("#main-content");
  const quietStart = main.getByLabel("Quiet hours start");
  await expect(main.getByLabel("Mobile number")).toHaveValue("+256772000001");

  // Start editing, then verify the number: confirming the code reloads the
  // saved preferences.
  await quietStart.fill("21:00");
  await main.getByRole("button", { name: "Send code", exact: true }).click();
  await main.getByLabel("Verification code").fill("123456");
  const reads = state.preferenceReads;
  await main.getByRole("button", { name: "Verify", exact: true }).click();
  await expect(main.getByText("Phone verified", { exact: true })).toBeVisible();
  await expect.poll(() => state.preferenceReads).toBeGreaterThan(reads);

  await expect(quietStart).toHaveValue("21:00");
  expect(state.saves).toEqual([]);
  expect(errors).toEqual([]);
});

test("a code sent to the old number is dropped once a new number is saved", async ({ page }) => {
  const { state, errors } = await fixture(page);
  await page.goto("/apps/settings/notifications");
  const main = page.locator("#main-content");

  await main.getByRole("button", { name: "Send code", exact: true }).click();
  await expect(main.getByLabel("Verification code")).toBeVisible();
  expect(state.codesSent).toBe(1);

  await main.getByLabel("Mobile number").fill("+256772000002");
  await main.getByRole("button", { name: "Save preferences", exact: true }).click();
  await expect(main.getByText("Preferences saved", { exact: true })).toBeVisible();

  // The new number starts its own verification.
  await expect(main.getByLabel("Verification code")).toHaveCount(0);
  await expect(main.getByText(/We sent a 6-digit code/)).toHaveCount(0);
  await expect(main.getByRole("button", { name: "Send code", exact: true })).toBeVisible();
  await expect(main.getByLabel("Mobile number")).toHaveValue("+256772000002");
  expect(errors).toEqual([]);
});

test("a refused save shows the server's reason and a later edit clears the saved note", async ({
  page,
}) => {
  const reason = "phone number must have at least 9 digits after the leading 0";
  const { state, errors } = await fixture(page, { saveError: reason });
  await page.goto("/apps/settings/notifications");
  const main = page.locator("#main-content");
  const phone = main.getByLabel("Mobile number");
  // Typing before the saved preferences load would mix in the saved number.
  await expect(phone).toHaveValue("+256772000001");

  await phone.fill("07712");
  await main.getByRole("button", { name: "Save preferences", exact: true }).click();
  await expect(main.getByText(reason)).toBeVisible();
  await expect(phone).toHaveValue("07712");

  state.saveError = undefined;
  await phone.fill("0772000003");
  await expect(main.getByText(reason)).toHaveCount(0);
  await main.getByRole("button", { name: "Save preferences", exact: true }).click();
  await expect(main.getByText("Preferences saved", { exact: true })).toBeVisible();

  await main.getByLabel("Quiet hours end").fill("06:00");
  await expect(main.getByText("Preferences saved", { exact: true })).toHaveCount(0);
  expect(errors).toEqual([]);
});
