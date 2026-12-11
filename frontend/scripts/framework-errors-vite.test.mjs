// Error reporting (@moh-sso/config, re-exported by @moh-sso/framework) and the
// hosted-module build preset (@moh-sso/framework/vite). Run after build:packages.
/* global console, EventTarget, URL, window */
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

// A window that is only an event target: reports travel as window events.
const target = new EventTarget();
globalThis.window = {
  addEventListener: target.addEventListener.bind(target),
  removeEventListener: target.removeEventListener.bind(target),
  dispatchEvent: target.dispatchEvent.bind(target),
};

const { reportError, createErrorHandler, onReportedError, describeError, PORTAL_ERROR_EVENT } =
  await import("@moh-sso/config");
const vitePreset = await import("@moh-sso/framework/vite");

function quietly(run) {
  const original = console.error;
  console.error = () => {};
  try {
    return run();
  } finally {
    console.error = original;
  }
}

test("describeError reads the portal API's error envelope, RTK Query errors and plain values", () => {
  const apiError = {
    status: 409,
    data: {
      success: false,
      error: { code: "USER_ALREADY_EXISTS", message: "dup" },
      meta: { requestId: "req-1" },
    },
  };
  assert.deepEqual(describeError(apiError), {
    message: "A user with this username already exists",
    code: "USER_ALREADY_EXISTS",
    requestId: "req-1",
  });
  assert.equal(
    describeError({ status: 422, data: { error: { code: "OTHER", message: "Name is required" } } })
      .message,
    "Name is required",
  );
  assert.equal(
    describeError({ status: "FETCH_ERROR", error: "TypeError" }).message,
    "The server could not be reached",
  );
  assert.equal(describeError({ status: 502 }).message, "The request failed (HTTP 502)");
  assert.equal(describeError(new Error("boom")).message, "boom");
  assert.equal(describeError("plain").message, "plain");
  assert.equal(describeError(undefined).message, "Something went wrong");
});

test("reportError logs and dispatches one window event that listeners receive", () => {
  const seen = [];
  const stop = onReportedError((report) => seen.push(report));
  const raw = [];
  const rawListener = (event) => raw.push(event.detail);
  window.addEventListener(PORTAL_ERROR_EVENT, rawListener);
  quietly(() => {
    reportError(new Error("save failed"), { source: "reports", title: "Could not save" });
    createErrorHandler("reports", { notify: false })("background sync failed");
  });
  stop();
  quietly(() => reportError(new Error("after unsubscribe")));
  window.removeEventListener(PORTAL_ERROR_EVENT, rawListener);

  assert.equal(PORTAL_ERROR_EVENT, "moh-sso:error");
  assert.equal(seen.length, 2);
  assert.equal(raw.length, 3);
  assert.equal(seen[0].message, "save failed");
  assert.equal(seen[0].title, "Could not save");
  assert.equal(seen[0].source, "reports");
  assert.equal(seen[0].notify, true);
  assert.equal(seen[1].notify, false);
  assert.equal(seen[1].message, "background sync failed");
});

test("the shell listens for the same event name that reportError dispatches", () => {
  const shell = readFileSync(
    new URL("../apps/shell/src/app/ReportedErrorToasts.tsx", import.meta.url),
    "utf8",
  );
  assert.match(shell, new RegExp(`PORTAL_ERROR_EVENT = "${PORTAL_ERROR_EVENT}"`));
});

test("the build preset leaves exactly the portal's import-map libraries external", () => {
  const importMap = JSON.parse(
    readFileSync(new URL("../public/import-map.json", import.meta.url), "utf8"),
  );
  const vendor = Object.keys(importMap.imports).filter((name) => !name.startsWith("@moh-sso/"));
  for (const name of vendor) {
    assert.ok(
      vitePreset.isPortalProvided(name),
      `${name} is in the import map but would be bundled`,
    );
  }
  for (const name of vitePreset.portalSharedLibraries) {
    assert.ok(vendor.includes(name), `${name} is external but missing from the import map`);
  }
  assert.ok(vitePreset.isPortalProvided("@moh-sso/framework"));
  assert.ok(vitePreset.isPortalProvided("react/jsx-runtime"));
  assert.equal(vitePreset.isPortalProvided("react-hook-form"), false);
  assert.equal(vitePreset.isPortalProvided("reactive"), false);
});

test("hostedModuleConfig builds one relative ES module and honours extra externals", () => {
  const config = vitePreset.hostedModuleConfig({
    mode: "development",
    external: (id) => id === "leaflet",
  });
  assert.equal(config.base, "./");
  assert.deepEqual(config.build.lib.formats, ["es"]);
  assert.equal(config.build.lib.fileName(), "single-spa.js");
  assert.equal(config.build.lib.entry, "src/single-spa.tsx");
  assert.equal(config.preview.cors, true);
  assert.equal(config.define["process.env.NODE_ENV"], '"development"');
  assert.equal(config.build.rollupOptions.external("leaflet"), true);
  assert.equal(config.build.rollupOptions.external("@carbon/react/icons"), true);
  assert.equal(config.build.rollupOptions.external("date-fns"), false);
  assert.equal(vitePreset.hostedModuleConfig().define["process.env.NODE_ENV"], '"production"');
});

test("hostedModuleConfig adds the CSS guard, which fails a build that would restyle the portal", () => {
  const plugins = vitePreset.hostedModuleConfig({ plugins: ["react"] }).plugins;
  assert.equal(plugins[0], "react");
  assert.equal(plugins.at(-1).name, "moh-sso-css-guard");
  assert.equal(vitePreset.hostedModuleConfig({ cssGuard: false }).plugins.length, 0);

  const guard = vitePreset.portalCssGuard({ allow: ["body"] });
  const errors = [];
  const context = {
    error(message) {
      errors.push(message);
      throw new Error(message);
    },
  };
  const bundle = (css) => ({
    "single-spa.js": { type: "chunk", fileName: "single-spa.js" },
    "style.css": { type: "asset", fileName: "style.css", source: css },
  });
  guard.generateBundle.call(context, {}, bundle(".reports-app .cds--btn { a: b } body { a: b }"));
  assert.deepEqual(errors, []);
  assert.throws(
    () => guard.generateBundle.call(context, {}, bundle(".cds--btn { a: b }")),
    /style\.css has CSS that would restyle the portal/,
  );
});
