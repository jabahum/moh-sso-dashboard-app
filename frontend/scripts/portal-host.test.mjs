// The portal marks its page (apps/shell/src/main.tsx) so that modules and the
// shared ExternalAppHeader know the portal already draws the header, application
// switcher, profile, sign-out and side panel (packages/ui/src/shell/portalHost.ts).
/* global Buffer, URL */
import { test, afterEach } from "node:test";
import assert from "node:assert/strict";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath, pathToFileURL } from "node:url";
import { build } from "esbuild";

const source = (path) => fileURLToPath(new URL(path, import.meta.url));

async function load(entry, options = {}) {
  const bundled = await build({
    entryPoints: [source(entry)],
    bundle: true,
    write: false,
    format: "esm",
    platform: "node",
    jsx: "automatic",
    loader: { ".scss": "empty", ".css": "empty", ".svg": "dataurl", ".png": "dataurl" },
    ...options,
  });
  if (!options.external) {
    const code = Buffer.from(bundled.outputFiles[0].text).toString("base64");
    return import(`data:text/javascript;base64,${code}`);
  }
  // A bundle with external packages must sit under node_modules to resolve them.
  const folder = source("../node_modules/.cache/portal-host-test");
  mkdirSync(folder, { recursive: true });
  const file = `${folder}/${entry.split("/").pop()}.mjs`;
  writeFileSync(file, bundled.outputFiles[0].text);
  return import(pathToFileURL(file).href);
}

const host = await load("../packages/ui/src/shell/portalHost.ts");

function page(attributes) {
  return { documentElement: { hasAttribute: (name) => attributes.includes(name) } };
}

afterEach(() => {
  delete globalThis.document;
});

test("a page is the portal only when it carries the portal's attribute", () => {
  assert.equal(host.isHostedInPortal(page([host.PORTAL_HOST_ATTRIBUTE])), true);
  assert.equal(host.isHostedInPortal(page([])), false);
  assert.equal(host.isHostedInPortal(undefined), false);
  globalThis.document = page([host.PORTAL_HOST_ATTRIBUTE]);
  assert.equal(host.isHostedInPortal(), true);
});

test("the shell sets the attribute the shared packages check", () => {
  const main = readFileSync(source("../apps/shell/src/main.tsx"), "utf8");
  assert.match(
    main,
    new RegExp(
      `document\\.documentElement\\.setAttribute\\("${host.PORTAL_HOST_ATTRIBUTE}", ""\\)`,
    ),
  );
});

test("ExternalAppHeader draws nothing inside the portal and the full header outside it", async () => {
  const { ExternalAppHeader } = await load("../packages/ui/src/shell/ExternalAppHeader.tsx", {
    external: ["react", "react-dom", "react/jsx-runtime"],
    // Carbon's CommonJS parts require React; give the ES module bundle a require.
    banner: {
      js: 'import { createRequire } from "node:module"; const require = createRequire(import.meta.url);',
    },
  });
  const { createElement } = await import("react");
  const { renderToStaticMarkup } = await import("react-dom/server");
  const header = () =>
    renderToStaticMarkup(
      createElement(ExternalAppHeader, {
        appName: "Partners Portal",
        username: "Jane",
        portalUrl: "https://portal.example.org/",
        onProfile() {},
        onLogout() {},
      }),
    );

  globalThis.document = page([host.PORTAL_HOST_ATTRIBUTE]);
  assert.equal(header(), "");
  globalThis.document = page([]);
  assert.match(header(), /Partners Portal/);
});
