/* global Buffer */
import { test, expect } from "@playwright/test";
import { fixture } from "./shell-extension-fixture.mjs";

// portal-config.json branding reaches every header: the public header, the
// user layout's header and the admin header (docs/portal-configuration.md).
const portal = {
  branding: { name: "Partner Health Portal", prefix: "", logo: "/portal-assets/partner-logo.png" },
};

async function brandedPage(page, signedIn) {
  if (signedIn) {
    await fixture(page, { config: { portal } });
  } else {
    await page.route("**/ssobackend/**", (route) =>
      route.fulfill({ status: 401, json: { success: false, error: { code: "UNAUTHORIZED" } } }),
    );
    await page.route("**/config.js", async (route) => {
      const response = await route.fetch();
      await route.fulfill({
        response,
        body: `${await response.text()}\nObject.assign(window.__APP_CONFIG__, ${JSON.stringify({ portal })});`,
      });
    });
  }
  await page.route("**/portal-assets/partner-logo.png", (route) =>
    route.fulfill({ contentType: "image/png", body: Buffer.from("") }),
  );
}

const banner = (page) => page.getByRole("banner").first();

test("the public header shows the deployment's name and logo, without the MOH prefix", async ({
  page,
}) => {
  await brandedPage(page, false);
  await page.goto("/");
  await expect(banner(page)).toHaveAttribute("aria-label", "Partner Health Portal");
  await expect(banner(page)).toContainText("Partner Health Portal");
  await expect(banner(page)).not.toContainText("MOH");
  await expect(banner(page).locator("img")).toHaveAttribute(
    "src",
    "/portal-assets/partner-logo.png",
  );
});

test("the user and admin headers show the deployment's name and logo", async ({ page }) => {
  await brandedPage(page, true);
  for (const path of ["/apps/news", "/admin/home"]) {
    await page.goto(path);
    await expect(banner(page)).toHaveAttribute("aria-label", "Partner Health Portal");
    await expect(banner(page)).not.toContainText("MOH");
    await expect(banner(page).locator("img").first()).toHaveAttribute(
      "src",
      "/portal-assets/partner-logo.png",
    );
  }
});
