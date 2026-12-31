import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { directoryPage } from "./user-directory-fixture.mjs";

// The server accepts 20 invites a minute. A bulk resend for more people says
// it takes a few minutes, waits when the server refuses, and then finishes
// instead of reporting everyone past the 20th as failed.
test("bulk invites wait for the server's rate limit and then finish", async ({ page }) => {
  const actor = {
    id: "00000000-0000-0000-0000-000000000000",
    username: "current-admin",
    email: "admin@example.invalid",
    enabled: true,
    isAdmin: true,
    isUser: true,
    realmRoles: ["admin"],
    clientRoles: {},
    permissions: ["portal:access", "users:read", "users:write"],
    accessibleSystems: [],
  };
  const people = Array.from({ length: 25 }, (_, n) => ({
    ...actor,
    id: `00000000-0000-0000-0000-0000000001${String(n).padStart(2, "0")}`,
    username: `person${String(n).padStart(2, "0")}`,
    email: `person${n}@example.invalid`,
    isAdmin: false,
    realmRoles: ["user"],
  }));
  // Like the server's fixed one-minute window: 20 accepted, then refused
  // until the window starts again.
  let accepted = 0;
  let windowOpen = true;
  const emailed = [];
  await page.clock.install();
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (request.method() === "POST" && path.endsWith("/onboarding-email")) {
      if (!windowOpen || accepted >= 20) {
        windowOpen = false;
        return route.fulfill({
          status: 429,
          headers: { "Retry-After": "60" },
          json: {
            success: false,
            error: { code: "RATE_LIMIT_EXCEEDED", message: "Too many requests, slow down" },
          },
        });
      }
      accepted += 1;
      emailed.push(path.split("/").at(-2));
      return route.fulfill({ status: 204, body: "" });
    }
    const data = path.endsWith("/auth/me")
      ? { user: actor }
      : path.endsWith("/users/directory")
        ? directoryPage([actor, ...people], new URL(route.request().url()))
        : path.endsWith("/users")
          ? [actor, ...people]
          : path.includes("unread")
            ? { count: 0 }
            : [];
    return route.fulfill({ json: { success: true, data } });
  });
  await page.goto("/admin/users");
  const main = page.locator("#main-content");
  await expect(main.getByText("person00", { exact: true })).toBeVisible();
  await main.getByLabel(/Items per page/).selectOption("30");
  await expect(main.getByText("person24", { exact: true })).toBeVisible();
  await main.locator("thead label.cds--checkbox-label").click();
  // Everyone on the page is selected, the admin too; deselect them.
  await main
    .getByRole("row")
    .filter({ has: page.getByText(actor.username, { exact: true }) })
    .locator("label.cds--checkbox-label")
    .click();

  await main.getByRole("button", { name: "Resend invite" }).click();
  const dialog = page.getByRole("dialog", { name: /Resend invite/ });
  await expect(dialog.getByText("This takes a few minutes")).toBeVisible();
  await expect(dialog.getByText(/25 people take about 2 minutes/)).toBeVisible();
  await dialog.getByRole("button", { name: "Send invites" }).click();

  await expect(dialog.getByText("Waiting for the server")).toBeVisible();
  expect(emailed).toHaveLength(20);
  // The next minute starts.
  accepted = 0;
  windowOpen = true;
  await page.clock.runFor(61_000);

  await expect(dialog).toBeHidden();
  await expect(page.getByText("Done for 25 people")).toBeVisible();
  expect([...emailed].sort()).toEqual(people.map((person) => person.id).sort());
});
