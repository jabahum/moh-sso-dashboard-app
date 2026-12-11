// Feature flags (packages/config/src/lib/features/featureFlags.ts): precedence,
// overrides, change notifications and the page-wide registry.
/* global Buffer, EventTarget, URL */
import { test, beforeEach } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

const entry = fileURLToPath(
  new URL("../packages/config/src/lib/features/featureFlags.ts", import.meta.url),
);
const bundled = await build({ entryPoints: [entry], bundle: true, write: false, format: "esm" });
const code = Buffer.from(bundled.outputFiles[0].text).toString("base64");
// Two copies, as when two modules bundle the package: they must share one registry.
const flags = await import(`data:text/javascript;base64,${code}`);
const otherCopy = await import(`data:text/javascript;base64,${code}#copy`);

const events = new EventTarget();
const storage = new Map();
let config;
globalThis.window = {
  addEventListener: events.addEventListener.bind(events),
  removeEventListener: events.removeEventListener.bind(events),
  dispatchEvent: events.dispatchEvent.bind(events),
  localStorage: {
    getItem: (key) => storage.get(key) ?? null,
    setItem: (key, value) => storage.set(key, String(value)),
    removeItem: (key) => storage.delete(key),
  },
};

beforeEach(() => {
  storage.clear();
  config = {};
  globalThis.window.__APP_CONFIG__ = config;
});

test("a flag is off unless its default, the deployment or an override turns it on", () => {
  assert.equal(flags.isFeatureEnabled("reports.unknown"), false);
  flags.registerFeatureFlag({ name: "reports.bulk-export", label: "Bulk export" });
  assert.equal(flags.isFeatureEnabled("reports.bulk-export"), false);
  flags.registerFeatureFlag({ name: "reports.preview", label: "Preview", defaultEnabled: true });
  assert.equal(flags.isFeatureEnabled("reports.preview"), true);

  config.features = { "reports.bulk-export": true, "reports.preview": false };
  assert.equal(flags.isFeatureEnabled("reports.bulk-export"), true);
  assert.equal(flags.isFeatureEnabled("reports.preview"), false);
});

test("browser overrides apply only while the deployment has developer tools on", () => {
  flags.registerFeatureFlag({ name: "map.v2", label: "New map" });
  storage.set(`${flags.FEATURE_FLAG_OVERRIDE_PREFIX}map.v2`, "on");
  assert.equal(flags.isFeatureEnabled("map.v2"), false);
  assert.throws(() => flags.setFeatureFlagOverride("map.v2", true), /developer tools/);

  config.devtools = true;
  config.features = { "map.v2": false };
  assert.equal(flags.isFeatureEnabled("map.v2"), true);
  flags.setFeatureFlagOverride("map.v2", false);
  assert.equal(flags.isFeatureEnabled("map.v2"), false);
  flags.setFeatureFlagOverride("map.v2", null);
  assert.equal(storage.size, 0);
  assert.equal(flags.isFeatureEnabled("map.v2"), false);
});

test("getFeatureFlags lists registered flags and deployment-only flags with their source", () => {
  flags.registerFeatureFlag({ name: "docs.ocr", label: "OCR", description: "Read scanned files." });
  config.features = { "docs.ocr": true, "legacy.thing": false };
  const listed = Object.fromEntries(flags.getFeatureFlags().map((flag) => [flag.name, flag]));
  assert.deepEqual(
    { ...listed["docs.ocr"] },
    {
      name: "docs.ocr",
      label: "OCR",
      description: "Read scanned files.",
      enabled: true,
      source: "deployment",
      registered: true,
    },
  );
  assert.equal(listed["legacy.thing"].registered, false);
  assert.equal(listed["legacy.thing"].enabled, false);
});

test("names are checked, and registering or overriding notifies listeners", () => {
  assert.throws(() => flags.registerFeatureFlag({ name: "Bad Name", label: "x" }), /lowercase/);
  let calls = 0;
  const stop = flags.onFeatureFlagsChange(() => calls++);
  flags.registerFeatureFlag({ name: "users.bulk", label: "Bulk" });
  config.devtools = true;
  flags.setFeatureFlagOverride("users.bulk", true);
  stop();
  flags.registerFeatureFlag({ name: "users.other", label: "Other" });
  assert.equal(calls, 2);
});

test("every copy of the package shares one registry", () => {
  otherCopy.registerFeatureFlag({ name: "shared.flag", label: "Shared", defaultEnabled: true });
  assert.equal(flags.isFeatureEnabled("shared.flag"), true);
  assert.ok(flags.getFeatureFlags().some((flag) => flag.name === "shared.flag"));
});

test("the developer tools console helper uses the same storage keys and event", () => {
  const devtools = readFileSync(new URL("../public/devtools.js", import.meta.url), "utf8");
  assert.match(devtools, new RegExp(`"${flags.FEATURE_FLAG_OVERRIDE_PREFIX}"`));
  assert.match(devtools, new RegExp(`"${flags.FEATURE_FLAGS_CHANGE_EVENT}"`));
  assert.match(devtools, /Symbol\.for\("@moh-sso\/config\/feature-flags"\)/);
});
