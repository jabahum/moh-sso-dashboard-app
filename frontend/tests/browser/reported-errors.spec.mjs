/* global CustomEvent, window */
import { test, expect } from "@playwright/test";

// reportError (@moh-sso/config, @moh-sso/framework) dispatches this event; the
// shell shows each report as an error toast unless notify is false.
test("the shell shows reported errors as toasts, with the request reference", async ({ page }) => {
  await page.route("**/ssobackend/**", () => {});
  await page.goto("/");
  await page.evaluate(() => {
    window.dispatchEvent(
      new CustomEvent("moh-sso:error", {
        detail: {
          title: "Could not save",
          message: "Name is required",
          requestId: "req-42",
          notify: true,
        },
      }),
    );
    window.dispatchEvent(
      new CustomEvent("moh-sso:error", {
        detail: { title: "Silent", message: "only logged", notify: false },
      }),
    );
  });
  await expect(page.getByText("Could not save")).toBeVisible();
  await expect(page.getByText("Name is required (reference req-42)")).toBeVisible();
  await expect(page.getByText("Silent")).toHaveCount(0);
});
