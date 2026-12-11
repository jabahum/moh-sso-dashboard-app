/* global document, localStorage, window */
import { test, expect } from "@playwright/test";

// public/devtools.js: with devtools on, an override saved by the
// import-map-overrides panel replaces a module's URL for the whole page.
const override = "/devtools-test/users.js";
// A hosted module is imported by its manifest entryUrl, which a map can remap too.
const hostedEntry = "https://partners.example.test/portal/single-spa.js";

async function openPortal(page, { devtools }) {
  await page.route("**/ssobackend/**", () => {});
  await page.route("**/config.js", (route) =>
    route.fulfill({
      contentType: "application/javascript",
      body: `window.__APP_CONFIG__={API_BASE_URL:"/ssobackend",microfrontendMode:"remote",singleSpaOrchestration:true,microfrontendMountMode:"orchestrated",devtools:${devtools}};`,
    }),
  );
  await page.route(`**${override}`, (route) =>
    route.fulfill({
      contentType: "application/javascript",
      body: "export const overridden = true; export const bootstrap = async () => {}, mount = async () => {}, unmount = async () => {};",
    }),
  );
  await page.addInitScript(
    ({ url, hostedEntry }) => {
      localStorage.setItem("import-map-override:@moh-sso/users", url);
      localStorage.setItem(`import-map-override:${hostedEntry}`, url);
      localStorage.setItem("devtools", "true");
    },
    { url: override, hostedEntry },
  );
  await page.goto("/");
}

const usersModule = (page) =>
  page.evaluate(() => import("@moh-sso/users").then((module) => module.overridden === true));

test("with devtools on, a saved override wins over the portal's import map", async ({ page }) => {
  await openPortal(page, { devtools: true });
  expect(await usersModule(page)).toBe(true);
  expect(
    await page.evaluate((entry) => import(entry).then((module) => module.overridden), hostedEntry),
  ).toBe(true);
  await expect(page.locator("import-map-overrides-full")).toHaveCount(1);
  // The panel adds no import map of its own: only the override map and the portal's.
  expect(await page.locator('script[type="importmap"]').count()).toBe(2);
});

test("with devtools off, overrides are ignored and the panel is not loaded", async ({ page }) => {
  await openPortal(page, { devtools: false });
  expect(await usersModule(page)).toBe(false);
  expect(await page.evaluate(() => typeof window.importMapOverrides)).toBe("undefined");
  await expect(page.locator("#import-map-overrides")).toHaveCount(0);
  expect(
    await page.evaluate(() => document.querySelectorAll('script[type="importmap"]').length),
  ).toBe(1);
});

test("with devtools on, portalFeatures turns feature flags on and off in this browser", async ({
  page,
}) => {
  await openPortal(page, { devtools: true });
  const result = await page.evaluate(() => {
    const events = [];
    window.addEventListener("moh-sso:feature-flags", () => events.push("change"));
    window.portalFeatures.set("reports.bulk-export");
    const on = localStorage.getItem("moh-sso:feature:reports.bulk-export");
    window.portalFeatures.set("reports.bulk-export", false);
    const off = localStorage.getItem("moh-sso:feature:reports.bulk-export");
    window.portalFeatures.reset("reports.bulk-export");
    const cleared = localStorage.getItem("moh-sso:feature:reports.bulk-export");
    window.portalFeatures.list();
    return { on, off, cleared, events: events.length };
  });
  expect(result).toEqual({ on: "on", off: "off", cleared: null, events: 3 });
});

test("with devtools off, there is no portalFeatures helper", async ({ page }) => {
  await openPortal(page, { devtools: false });
  expect(await page.evaluate(() => typeof window.portalFeatures)).toBe("undefined");
});
