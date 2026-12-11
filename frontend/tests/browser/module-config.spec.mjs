/* global window */
import { test, expect } from "@playwright/test";

// Module configuration: values from portal-config.json (written into config.js
// by the frontend container) reach a module that loads @moh-sso/config through
// the portal's import map, and developer tools add overrides.
async function openPortal(page, { devtools }) {
  await page.route("**/ssobackend/**", () => {});
  const portal = {
    branding: {},
    modules: { "@partner/reports": { config: { pageSize: 50, colour: "red" } } },
  };
  await page.route("**/config.js", (route) =>
    route.fulfill({
      contentType: "application/javascript",
      body: `window.__APP_CONFIG__=${JSON.stringify({
        API_BASE_URL: "/ssobackend",
        microfrontendMode: "remote",
        singleSpaOrchestration: true,
        microfrontendMountMode: "orchestrated",
        devtools,
        portal,
      })};`,
    }),
  );
  await page.goto("/");
}

const defineReports = (page) =>
  page.evaluate(async () => {
    const { defineConfigSchema, getConfigProblems, Type } = await import("@moh-sso/config");
    const reports = defineConfigSchema("@partner/reports", {
      pageSize: { _type: Type.Number, _default: 25 },
      title: { _type: Type.String, _default: "Reports" },
    });
    return {
      values: reports.get(),
      problems: getConfigProblems().map((p) => `${p.path} ${p.message}`),
      helper: typeof window.portalConfig,
    };
  });

test("a module reads the deployment's config, and undeclared keys are reported", async ({ page }) => {
  const warnings = [];
  page.on("console", (message) => message.type() === "warning" && warnings.push(message.text()));
  await openPortal(page, { devtools: false });
  const result = await defineReports(page);
  expect(result).toEqual({
    values: { pageSize: 50, title: "Reports" },
    problems: ["colour is not a setting of @partner/reports"],
    helper: "undefined",
  });
  expect(warnings.some((text) => text.includes("colour is not a setting"))).toBe(true);
});

test("with devtools on, portalConfig overrides a setting in this browser", async ({ page }) => {
  await openPortal(page, { devtools: true });
  expect((await defineReports(page)).helper).toBe("object");
  const values = await page.evaluate(async () => {
    const { getConfig } = await import("@moh-sso/config");
    window.portalConfig.set("@partner/reports", "pageSize", 10);
    const overridden = getConfig("@partner/reports").pageSize;
    window.portalConfig.reset("@partner/reports", "pageSize");
    return [overridden, getConfig("@partner/reports").pageSize];
  });
  expect(values).toEqual([10, 50]);
});
