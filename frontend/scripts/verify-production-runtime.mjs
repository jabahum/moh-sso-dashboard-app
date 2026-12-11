import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { check, finish, readJson, root } from "./workspace-lib.mjs";
import { runtimeConfig, selectedRuntimeConfig } from "./runtime-config-check.mjs";

const failures = [];
const requiredApps = [
  "announcements",
  "audit",
  "clients",
  "data-validation",
  "data-visualizer",
  "documents",
  "e-services",
  "email",
  "issue-tracker",
  "report-browser",
  "report-scheduler",
  "rbac",
  "surveillance",
  "users",
  "utilities",
];
const requiredPackages = [
  "api",
  "auth",
  "config",
  "extensions",
  "framework",
  "microfrontend",
  "state",
  "types",
  "ui",
  "utils",
];

const htmlPath = join(root, "dist", "index.html");
check(existsSync(htmlPath), "dist/index.html is missing", failures);

let selectedProductionConfig;
if (existsSync(htmlPath)) {
  const html = readFileSync(htmlPath, "utf8");
  selectedProductionConfig = selectedRuntimeConfig(html, "portal.example.invalid");
  check(
    ["/config.development.js", "/config.js"].includes(selectedRuntimeConfig(html, "localhost")),
    "dist/index.html should load local development config from the root",
    failures,
  );
  check(
    ["/config.production.js", "/config.js"].includes(selectedProductionConfig),
    "dist/index.html should load production runtime config from the root",
    failures,
  );
  check(html.includes('type="importmap"'), "dist/index.html should inline an import map", failures);
  check(
    html.includes('"/assets/') && !html.includes("/portal/"),
    "dist/index.html should reference root /assets and nothing under /portal",
    failures,
  );
}

const importMapPath = join(root, "dist", "import-map.json");
check(existsSync(importMapPath), "dist/import-map.json is missing", failures);

if (existsSync(importMapPath)) {
  const imports = readJson(importMapPath).imports ?? {};
  for (const app of requiredApps) {
    check(
      imports[`@moh-sso/${app}`]?.startsWith("/mf/"),
      `import map should point @moh-sso/${app} at /mf`,
      failures,
    );
    check(
      existsSync(join(root, "dist", "mf", app, "single-spa.js")),
      `staged /mf/${app}/single-spa.js is missing`,
      failures,
    );
  }
  for (const pkg of requiredPackages) {
    check(
      imports[`@moh-sso/${pkg}`]?.startsWith("/packages/"),
      `import map should point @moh-sso/${pkg} at /packages`,
      failures,
    );
    check(
      existsSync(join(root, "dist", "packages", pkg, "index.js")),
      `staged /packages/${pkg}/index.js is missing`,
      failures,
    );
  }
}

// Extension entries: each one the import map names is staged, holds no styles,
// and comes with a staged @moh-sso/microfrontend that has the extension API.
if (existsSync(importMapPath)) {
  const imports = readJson(importMapPath).imports ?? {};
  const extensionEntries = Object.entries(imports).filter(([name]) =>
    /^@moh-sso\/[^/]+\/extensions$/.test(name),
  );
  for (const [name, url] of extensionEntries) {
    const app = name.split("/")[1];
    const file = join(root, "dist", "mf", app, "extensions.js");
    check(
      url === `/mf/${app}/extensions.js`,
      `import map should point ${name} at /mf/${app}/extensions.js`,
      failures,
    );
    check(existsSync(file), `staged /mf/${app}/extensions.js is missing`, failures);
    if (existsSync(file)) {
      check(
        !readFileSync(file, "utf8").includes("__mohCssFiles"),
        `/mf/${app}/extensions.js should not load styles`,
        failures,
      );
    }
  }
  for (const app of requiredApps) {
    check(
      !existsSync(join(root, "dist", "mf", app, "extensions.js")) ||
        Boolean(imports[`@moh-sso/${app}/extensions`]),
      `import map should name the staged /mf/${app}/extensions.js`,
      failures,
    );
  }
  const microfrontendPath = join(root, "dist", "packages", "microfrontend", "index.js");
  if (extensionEntries.length > 0 && existsSync(microfrontendPath)) {
    const source = readFileSync(microfrontendPath, "utf8");
    for (const name of [
      "EXTENSION_API_VERSION",
      "getExtensionRegistry",
      "createReactExtensionParcel",
    ]) {
      check(
        new RegExp(`\\b${name}\\b`).test(source),
        `staged @moh-sso/microfrontend should export ${name} for the extension entries`,
        failures,
      );
    }
  }
}

check(
  existsSync(join(root, "dist", "version-manifest.json")),
  "dist/version-manifest.json is missing",
  failures,
);
// Only the retired /portal/ service worker kill switch may live under dist/portal.
check(
  !existsSync(join(root, "dist", "portal", "index.html")),
  "dist/portal/index.html should not exist; the shell is served from the root",
  failures,
);
check(
  existsSync(join(root, "dist", "portal", "sw.js")),
  "dist/portal/sw.js (retired /portal/ service worker kill switch) is missing",
  failures,
);
const portalConfigPath = join(
  root,
  "dist",
  selectedProductionConfig?.split("/").pop() ?? "config.js",
);
check(
  existsSync(portalConfigPath),
  "Selected production runtime config is missing from dist",
  failures,
);

if (existsSync(portalConfigPath)) {
  const config = runtimeConfig(readFileSync(portalConfigPath, "utf8"));
  const expected = runtimeConfig(
    readFileSync(join(root, "public", "config.production.js"), "utf8"),
  );
  check(
    Boolean(expected?.API_BASE_URL) && config?.API_BASE_URL === expected.API_BASE_URL,
    "staged API service base should match public/config.production.js",
    failures,
  );
  check(
    config?.microfrontendMode === "remote",
    "production config should use remote microfrontend mode",
    failures,
  );
  check(
    config?.singleSpaOrchestration === true,
    "production config should enable single-spa orchestration",
    failures,
  );
  check(
    config?.microfrontendMountMode === "orchestrated",
    "production config should use orchestrated mount mode",
    failures,
  );
}

finish("Production runtime artifact check", failures);
