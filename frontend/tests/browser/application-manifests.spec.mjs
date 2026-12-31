/* global window, PopStateEvent, process, getComputedStyle, CSSImportRule */
import { expectPinnedPanelActions } from "./panel-assertions.mjs";
import { test, expect } from "@playwright/test";
import { Buffer } from "node:buffer";
import { readFileSync } from "node:fs";
import { URL } from "node:url";

const document = readFileSync(
  new URL("../../../examples/manifests/external.yaml", import.meta.url),
  "utf8",
);
const admin = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "manifest-admin",
  isAdmin: true,
  isUser: true,
  enabled: true,
  realmRoles: ["admin"],
  clientRoles: {},
  systems: ["example-reports"],
  accessibleSystems: [],
  permissions: [
    "portal:access",
    "systems:read",
    "systems:launch",
    "rbac:read",
    "rbac:write",
    "rbac:roles:write",
  ],
  emailVerified: true,
  requirePwdChange: false,
};

for (const width of [1280, 390]) {
  test(`manifest import requires a current reviewed preview at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const writes = [];
    const failures = [];
    page.on("pageerror", (error) => failures.push(error.message));
    await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
      const path = new URL(route.request().url()).pathname;
      let data = [];
      if (path.endsWith("/auth/me")) data = { user: admin };
      else if (path.endsWith("/application-manifests/preview"))
        data = {
          operation: "create",
          reviewToken: "review-fixture",
          manifest: {
            metadata: { id: "health-bi", name: "Health BI", version: "1.0.0" },
            spec: { environment: "development" },
          },
          after: {
            clientId: "health-bi",
            enabled: false,
            launchUrl: "https://health-bi.example.org/",
          },
          rolesToCreate: ["report_viewer"],
          accessRoles: ["report_viewer"],
          warnings: ["Review the application lifecycle before activation."],
          keycloak: { checked: true, clientExists: true, missingRoles: ["report_viewer"] },
        };
      else if (path.endsWith("/application-manifests/import")) {
        writes.push(route.request().postDataJSON());
        data = {
          operation: "create",
          manifest: { metadata: { id: "health-bi" } },
          keycloak: {
            checked: true,
            clientExists: true,
            missingRoles: [],
            createdRoles: ["report_viewer"],
          },
        };
      } else if (path.includes("unread")) data = { count: 0 };
      await route.fulfill({ json: { success: true, data } });
    });
    await page.goto("/admin/systems");
    await page.getByRole("button", { name: "Import manifest", exact: true }).click();
    const panel = page.getByRole("dialog");
    await expectPinnedPanelActions(panel);
    await page.getByLabel("YAML or JSON manifest").setInputFiles({
      name: "app.yaml",
      mimeType: "application/yaml",
      buffer: Buffer.from(document),
    });
    const editor = page.getByLabel("Manifest document", { exact: true });
    await expect(editor).toHaveValue(document);
    await page.getByRole("button", { name: "Validate and preview" }).click();
    const apply = page.getByRole("button", { name: "Import reviewed manifest" });
    await expect(apply).toBeDisabled();
    // The preview says which roles exist only in the portal and which Keycloak lacks.
    await expect(panel.getByText("client health-bi lacks report_viewer.")).toBeVisible();
    await expectPinnedPanelActions(panel);
    await page
      .getByText("I reviewed the application, environment, URLs and access roles.", { exact: true })
      .click();
    await expect(apply).toBeEnabled();
    await editor.fill(document + "\n");
    await expect(apply).toHaveCount(0);
    expect(writes).toHaveLength(0);
    await page.getByRole("button", { name: "Validate and preview" }).click();
    await page
      .getByText("I reviewed the application, environment, URLs and access roles.", { exact: true })
      .click();
    await page.getByRole("button", { name: "Import reviewed manifest" }).click();
    await expect(page.getByText("Manifest imported", { exact: true })).toBeVisible();
    await expect(page.getByText(/Created in Keycloak: report_viewer\./)).toBeVisible();
    expect(writes).toHaveLength(1);
    expect(writes[0]).toEqual({ document: document + "\n", reviewToken: "review-fixture" });
    expect(failures).toEqual([]);
  });
}

for (const width of [1280, 390]) {
  test(`add system keeps actions pinned through validation and save retry at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    const writes = [];
    const failures = [];
    page.on("pageerror", (error) => failures.push(error.message));
    await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
      const request = route.request();
      const path = new URL(request.url()).pathname;
      let data = [];
      if (path.endsWith("/auth/me")) data = { user: admin };
      else if (path.endsWith("/admin/rbac/systems") && request.method() === "POST") {
        writes.push(request.postDataJSON());
        if (writes.at(-1).clientId === "clims")
          return route.fulfill({
            status: 409,
            json: {
              success: false,
              error: {
                code: "APPLICATION_EXISTS",
                message: "An application with this client ID is already registered",
              },
            },
          });
        if (writes.length === 1)
          return route.fulfill({
            status: 500,
            json: {
              success: false,
              error: { code: "INTERNAL_ERROR", message: "Registry temporarily unavailable" },
            },
          });
        data = { clientId: "health-bi", ...writes.at(-1), roles: [], accessRoles: [] };
      } else if (path.includes("unread")) data = { count: 0 };
      await route.fulfill({ json: { success: true, data } });
    });
    await page.goto("/admin/systems");
    await page.getByRole("button", { name: "Add system", exact: true }).first().click();
    const panel = page.getByRole("dialog");
    await expectPinnedPanelActions(panel);
    await panel.getByRole("button", { name: "Add system", exact: true }).click();
    await expect(
      panel.getByRole("alert").filter({ hasText: "Client ID must use lowercase" }),
    ).toBeVisible();
    await expectPinnedPanelActions(panel);
    expect(writes).toHaveLength(0);
    // A client ID that is taken is refused, not overwritten.
    await panel.getByRole("textbox", { name: "Client ID", exact: true }).fill("clims");
    await panel.getByRole("textbox", { name: "Display name", exact: true }).fill("Health BI");
    await panel.getByRole("button", { name: "Add system", exact: true }).click();
    await expect(panel.getByRole("alert").filter({ hasText: "already registered" })).toBeVisible();
    expect(writes.splice(0)).toHaveLength(1);
    await panel.getByRole("textbox", { name: "Client ID", exact: true }).fill("health-bi");
    await panel.getByRole("button", { name: "Add system", exact: true }).click();
    await expect(
      panel.getByRole("alert").filter({ hasText: "Registry temporarily unavailable" }),
    ).toBeVisible();
    await expectPinnedPanelActions(panel);
    await expect(panel.getByRole("textbox", { name: "Display name", exact: true })).toHaveValue(
      "Health BI",
    );
    await panel.getByRole("button", { name: "Add system", exact: true }).click();
    await expect(panel).toHaveCount(0);
    expect(writes).toHaveLength(2);
    expect(writes[1]).toEqual(writes[0]);
    expect(writes[1]).toMatchObject({
      clientId: "health-bi",
      displayName: "Health BI",
      launchUrl: "/",
      systemType: "platform",
    });
    await page.getByRole("button", { name: "Add system", exact: true }).first().click();
    await page.getByRole("dialog").getByRole("button", { name: "Cancel", exact: true }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    expect(writes).toHaveLength(2);
    expect(failures).toEqual([]);
  });
}

for (const authorized of [true, false]) {
  test(`manifest microfrontend ${authorized ? "mounts and unmounts" : "rejects direct access"}`, async ({
    page,
  }) => {
    const failures = [];
    let entryRequests = 0;
    page.on("pageerror", (error) => failures.push(error.message));
    await page.route("https://reports.example.org/single-spa.js", async (route) => {
      entryRequests++;
      await route.fulfill({
        contentType: "application/javascript",
        headers: { "access-control-allow-origin": "*" },
        body: `export async function bootstrap() {}\nexport async function mount(props) { props.domElement.textContent = 'Approved reports at ' + props.basename + ' via ' + props.apiBaseUrl + ' assets ' + props.config?.assetsBaseUrl; }\nexport async function unmount(props) { window.__manifestUnmounts = (window.__manifestUnmounts || 0) + 1; props.domElement.textContent = ''; }`,
      });
    });
    await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
      const path = new URL(route.request().url()).pathname;
      let data = [];
      if (path.endsWith("/auth/me")) data = { user: admin };
      else if (path.endsWith("/applications/example-reports/manifest")) {
        if (!authorized)
          return route.fulfill({
            status: 403,
            json: {
              success: false,
              error: { code: "FORBIDDEN", message: "Application access is required" },
            },
          });
        data = {
          id: "example-reports",
          name: "Example reports",
          version: "1.0.0",
          launch: {
            mode: "microfrontend",
            appName: "@moh-extensions/example-reports",
            entryUrl: "https://reports.example.org/single-spa.js",
            route: "/apps/extensions/example-reports",
            config: {
              apiBaseUrl: "https://reports.example.org/api",
              assetsBaseUrl: "https://reports.example.org/assets",
            },
          },
        };
      } else if (path.includes("unread")) data = { count: 0 };
      await route.fulfill({ json: { success: true, data } });
    });
    await page.goto("/apps/extensions/example-reports/chapter-one");
    if (authorized) {
      await expect(
        page.getByText(
          "Approved reports at /apps/extensions/example-reports via https://reports.example.org/api assets https://reports.example.org/assets",
          {
            exact: true,
          },
        ),
      ).toBeVisible();
      await page.reload();
      await expect(
        page.getByText(
          "Approved reports at /apps/extensions/example-reports via https://reports.example.org/api assets https://reports.example.org/assets",
          {
            exact: true,
          },
        ),
      ).toBeVisible();
      await page.evaluate(() => {
        window.history.pushState({}, "", "/apps/news");
        window.dispatchEvent(new PopStateEvent("popstate"));
      });
      await expect
        .poll(() => page.evaluate(() => window.__manifestUnmounts ?? 0))
        .toBeGreaterThan(0);
      expect(entryRequests).toBeGreaterThan(0);
    } else {
      await expect(page.getByText("Application unavailable", { exact: true })).toBeVisible();
      expect(entryRequests).toBe(0);
    }
    expect(failures).toEqual([]);
  });
}

test("a hosted module sets its side panel pages and clears them", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const failures = [];
  page.on("pageerror", (error) => failures.push(error.message));
  await page.route("https://reports.example.org/single-spa.js", (route) =>
    route.fulfill({
      contentType: "application/javascript",
      headers: { "access-control-allow-origin": "*" },
      body: `export async function bootstrap() {}
export async function mount(props) {
  window.__moduleNavigation = props.navigation;
  props.navigation.set([
    { id: "overview", label: "Overview", children: [
      { id: "analytics", label: "Analytics", path: props.basename + "/analytics" },
      { id: "elsewhere", label: "Elsewhere", path: "/apps/news" },
    ] },
    { id: "orders", label: "Orders", path: props.basename + "/orders" },
    { id: "outside", label: "Outside", path: "https://example.org/" },
    { id: "programs", label: "Programs", children: [
      { id: "clinical", label: "Clinical Services", children: [
        { id: "cataracts", label: "Cataracts Monthly Report", path: props.basename + "/cataracts" },
        { id: "dental", label: "Dental Care Monthly Report", path: props.basename + "/dental" },
      ] },
      { id: "disability", label: "Disability", children: [
        { id: "disability-monthly", label: "Disability Monthly Report", path: props.basename + "/disability" },
      ] },
    ] },
    { id: "l1", label: "Level 1", children: [{ id: "l2", label: "Level 2", children: [
      { id: "l3", label: "Level 3", children: [{ id: "l4", label: "Level 4", children: [
        { id: "l5", label: "Level 5", children: [{ id: "deep", label: "Too deep", path: props.basename + "/deep" }] },
      ] }] },
    ] }] },
  ]);
  props.domElement.textContent = "Reports module";
}
export async function unmount(props) { props.domElement.textContent = ""; }`,
    }),
  );
  const reports = {
    clientId: "example-reports",
    displayName: "Example reports",
    roles: [],
    displayInLauncher: true,
    launchUrl: "/apps/extensions/example-reports",
    systemType: "platform",
    launchMode: "internal",
    displayInSideNav: true,
    navigation: JSON.stringify([
      { id: "reports-home", label: "Reports home", path: "/apps/extensions/example-reports" },
    ]),
  };
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    let data = [];
    if (path.endsWith("/auth/me")) data = { user: { ...admin, accessibleSystems: [reports] } };
    else if (path.endsWith("/applications/example-reports/manifest"))
      data = {
        id: "example-reports",
        name: "Example reports",
        version: "1.0.0",
        launch: {
          mode: "microfrontend",
          appName: "@moh-extensions/example-reports",
          entryUrl: "https://reports.example.org/single-spa.js",
          route: "/apps/extensions/example-reports",
        },
      };
    else if (path.includes("unread")) data = { count: 0 };
    await route.fulfill({ json: { success: true, data } });
  });
  await page.goto("/apps/extensions/example-reports/orders");
  await expect(page.getByText("Reports module", { exact: true })).toBeVisible();

  const panel = page.getByRole("navigation", { name: "Application navigation" });
  await expect(panel.getByText("Overview", { exact: true })).toBeVisible();
  await expect(panel.getByRole("link", { name: "Analytics" })).toHaveAttribute(
    "href",
    "/apps/extensions/example-reports/analytics",
  );
  await expect(panel.getByRole("link", { name: "Orders" })).toHaveAttribute("aria-current", "page");
  // Pages outside the module's route are dropped, and the manifest's list is replaced.
  await expect(panel.getByRole("link", { name: "Elsewhere" })).toHaveCount(0);
  await expect(panel.getByRole("link", { name: "Outside" })).toHaveCount(0);
  await expect(panel.getByRole("link", { name: "Reports home" })).toHaveCount(0);
  // Folders nest: top-level ones start open, deeper ones closed until opened.
  const folder = (name) => panel.getByRole("button", { name, exact: true });
  await expect(folder("Programs")).toHaveAttribute("aria-expanded", "true");
  await expect(folder("Clinical Services")).toHaveAttribute("aria-expanded", "false");
  await expect(panel.getByRole("link", { name: "Cataracts Monthly Report" })).toHaveCount(0);
  await folder("Clinical Services").click();
  await panel.getByRole("link", { name: "Cataracts Monthly Report" }).click();
  await expect(page).toHaveURL(/\/example-reports\/cataracts$/);
  await expect(panel.getByRole("link", { name: "Cataracts Monthly Report" })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await folder("Disability").click();
  if (process.env.RAIL_SCREENSHOTS)
    await panel.screenshot({ path: `${process.env.RAIL_SCREENSHOTS}/panel-tree.png` });
  // Folders more than four levels deep are dropped, and with them the empty folders above.
  await expect(folder("Level 1")).toHaveCount(0);

  await page.evaluate(() => window.__moduleNavigation.clear());
  await expect(panel.getByRole("link", { name: "Reports home" })).toBeVisible();
  await expect(panel.getByRole("link", { name: "Orders" })).toHaveCount(0);
  expect(failures).toEqual([]);
});

test("with the side navigation off, a hosted module keeps its own menu", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const failures = [];
  page.on("pageerror", (error) => failures.push(error.message));
  await page.route("https://own-menu.example.org/single-spa.js", (route) =>
    route.fulfill({
      contentType: "application/javascript",
      headers: { "access-control-allow-origin": "*" },
      body: `export async function bootstrap() {}
export async function mount(props) {
  props.domElement.textContent = props.navigation ? "Portal menu" : "Own menu";
}
export async function unmount(props) { props.domElement.textContent = ""; }`,
    }),
  );
  const ownMenu = {
    clientId: "own-menu",
    displayName: "Own menu",
    roles: [],
    displayInLauncher: true,
    launchUrl: "/apps/extensions/own-menu",
    systemType: "platform",
    launchMode: "internal",
    displayInSideNav: false,
    navigation: JSON.stringify([
      { id: "own-home", label: "Own home", path: "/apps/extensions/own-menu" },
    ]),
  };
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    let data = [];
    if (path.endsWith("/auth/me")) data = { user: { ...admin, accessibleSystems: [ownMenu] } };
    else if (path.endsWith("/applications/own-menu/manifest"))
      data = {
        id: "own-menu",
        name: "Own menu",
        version: "1.0.0",
        launch: {
          mode: "microfrontend",
          appName: "@moh-extensions/own-menu",
          entryUrl: "https://own-menu.example.org/single-spa.js",
          route: "/apps/extensions/own-menu",
        },
      };
    else if (path.includes("unread")) data = { count: 0 };
    await route.fulfill({ json: { success: true, data } });
  });
  await page.goto("/apps/extensions/own-menu");

  // The module gets no navigation prop, so it shows its own menu; the rail keeps
  // the application and the portal shows no application panel for it.
  const main = page.locator("#main-content");
  await expect(main.getByText("Own menu", { exact: true })).toBeVisible();
  await expect(main.getByText("Portal menu", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("navigation", { name: "Application navigation" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: /Own menu/ }).first()).toBeVisible();
  expect(failures).toEqual([]);
});

test("portal styles leave a hosted module's common class names alone", async ({ page }) => {
  // Bootstrap's !important utilities, once loaded for every page, painted these
  // class names (shared with Tailwind and others) inside hosted modules.
  const classes = [
    "bg-secondary",
    "bg-muted",
    "text-muted",
    "badge",
    "p-3",
    "mb-3",
    "border",
    "rounded",
    "row",
    "col-md-6",
    "d-none",
    "btn",
    "card",
    "table",
    "small",
    "container",
  ];
  await page.route("https://probe.example.org/single-spa.js", (route) =>
    route.fulfill({
      contentType: "application/javascript",
      headers: { "access-control-allow-origin": "*" },
      body: `export async function bootstrap() {}
export async function mount(props) {
  const classes = ${JSON.stringify(classes)};
  props.domElement.innerHTML = '<div id="probe-control">Probe</div>' +
    classes.map((name) => '<div class="' + name + '" data-probe="' + name + '">Probe</div>').join("");
}
export async function unmount(props) { props.domElement.innerHTML = ""; }`,
    }),
  );
  const probe = {
    clientId: "style-probe",
    displayName: "Style probe",
    roles: [],
    displayInLauncher: true,
    launchUrl: "/apps/extensions/style-probe",
    systemType: "platform",
    launchMode: "internal",
    displayInSideNav: false,
    navigation: "",
  };
  await page.route("http://127.0.0.1:5417/ssobackend/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    let data = [];
    if (path.endsWith("/auth/me")) data = { user: { ...admin, accessibleSystems: [probe] } };
    else if (path.endsWith("/applications/style-probe/manifest"))
      data = {
        id: "style-probe",
        name: "Style probe",
        version: "1.0.0",
        launch: {
          mode: "microfrontend",
          appName: "@moh-extensions/style-probe",
          entryUrl: "https://probe.example.org/single-spa.js",
          route: "/apps/extensions/style-probe",
        },
      };
    else if (path.includes("unread")) data = { count: 0 };
    await route.fulfill({ json: { success: true, data } });
  });
  await page.goto("/apps/extensions/style-probe");
  await expect(page.locator("#probe-control")).toBeVisible();

  const styled = await page.evaluate((names) => {
    const keys = [
      "display",
      "backgroundColor",
      "color",
      "padding",
      "margin",
      "borderTopWidth",
      "borderRadius",
      "fontSize",
      "width",
    ];
    const read = (element) => {
      const style = getComputedStyle(element);
      return Object.fromEntries(keys.map((key) => [key, style[key]]));
    };
    const control = read(document.getElementById("probe-control"));
    const differences = [];
    for (const name of names) {
      const own = read(document.querySelector(`[data-probe="${name}"]`));
      for (const key of keys)
        if (own[key] !== control[key]) differences.push(`${name} ${key}: ${own[key]}`);
    }
    return differences;
  }, classes);
  expect(styled).toEqual([]);
  // No CSS framework is pulled in from a CDN for every page.
  const imported = await page.evaluate(() =>
    [...document.styleSheets].flatMap((sheet) => {
      try {
        return [...sheet.cssRules]
          .filter((rule) => rule instanceof CSSImportRule)
          .map((rule) => rule.href);
      } catch {
        return [];
      }
    }),
  );
  expect(imported).toEqual([]);
});
