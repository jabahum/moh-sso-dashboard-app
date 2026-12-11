// Module configuration (packages/config/src/lib/moduleConfig/moduleConfig.ts):
// schemas, precedence, validation, overrides and the page-wide registry.
/* global Buffer, console, EventTarget, URL */
import { test, beforeEach } from "node:test";
import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

const entry = fileURLToPath(
  new URL("../packages/config/src/lib/moduleConfig/moduleConfig.ts", import.meta.url),
);
const bundled = await build({ entryPoints: [entry], bundle: true, write: false, format: "esm" });
const code = Buffer.from(bundled.outputFiles[0].text).toString("base64");
const config = await import(`data:text/javascript;base64,${code}`);
const otherCopy = await import(`data:text/javascript;base64,${code}#copy`);
const { Type, validators } = config;

const events = new EventTarget();
const storage = new Map();
const warnings = [];
let runtime;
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
console.warn = (message) => warnings.push(message);

const deploy = (moduleName, values) => {
  runtime.portal.modules[moduleName] = { config: values };
};

beforeEach(() => {
  storage.clear();
  warnings.length = 0;
  runtime = { portal: { modules: {} } };
  globalThis.window.__APP_CONFIG__ = runtime;
  delete globalThis.window.portalConfig;
});

const reportsSchema = {
  pageSize: { _type: Type.Number, _default: 25, _validators: [validators.range(5, 200)] },
  title: { _type: Type.String, _default: "Reports", _description: "Page heading." },
  export: {
    enabled: { _type: Type.Boolean, _default: false },
    formats: { _type: Type.Array, _elements: { _type: Type.String }, _default: ["csv"] },
    format: {
      _type: Type.String,
      _default: "csv",
      _validators: [validators.oneOf(["csv", "xlsx"])],
    },
  },
};

test("defaults apply until the deployment sets a value", () => {
  const reports = config.defineConfigSchema("@partner/reports", reportsSchema);
  assert.deepEqual(reports.get(), {
    pageSize: 25,
    title: "Reports",
    export: { enabled: false, formats: ["csv"], format: "csv" },
  });
  deploy("@partner/reports", { pageSize: 50, export: { enabled: true, formats: ["csv", "pdf"] } });
  assert.deepEqual(reports.get(), {
    pageSize: 50,
    title: "Reports",
    export: { enabled: true, formats: ["csv", "pdf"], format: "csv" },
  });
});

test("wrong types, failed validators and unknown keys are ignored and reported", () => {
  const reports = config.defineConfigSchema("@partner/reports", reportsSchema);
  deploy("@partner/reports", {
    pageSize: 1000,
    title: 7,
    export: { formats: ["csv", 3], format: "pdf" },
    colour: "red",
  });
  assert.deepEqual(reports.get(), {
    pageSize: 25,
    title: "Reports",
    export: { enabled: false, formats: ["csv"], format: "csv" },
  });
  const problems = config.getConfigProblems().map((p) => `${p.path} ${p.message}`);
  assert.deepEqual(problems.sort(), [
    "colour is not a setting of @partner/reports",
    'export.format must be one of "csv", "xlsx"; using the next source',
    "export.formats item 1 must be a string; using the next source",
    "pageSize must be between 5 and 200; using the next source",
    "title must be a string; using the next source",
  ]);
  assert.equal(warnings.length, 5);
  reports.get();
  assert.equal(warnings.length, 5, "each problem is logged once");
});

test("bad schemas are refused when defined", () => {
  assert.throws(
    () => config.defineConfigSchema("@x/a", { _private: { _type: Type.String, _default: "" } }),
    /must not start with _/,
  );
  assert.throws(
    () => config.defineConfigSchema("@x/a", { n: { _type: Type.Number, _default: "1" } }),
    /_default must be a number/,
  );
  assert.throws(
    () => config.defineConfigSchema("@x/a", { n: { _type: "Date", _default: 1 } }),
    /unknown _type/,
  );
  assert.throws(() => config.defineConfigSchema("@x/a", { n: 3 }), /must be a field/);
  assert.throws(() => config.getConfig("@x/never-defined"), /no config schema/);
});

test("browser overrides win only while developer tools are on", () => {
  const reports = config.defineConfigSchema("@partner/reports", reportsSchema);
  deploy("@partner/reports", { pageSize: 50 });
  assert.throws(
    () => config.setConfigOverride("@partner/reports", "pageSize", 10),
    /developer tools/,
  );

  runtime.devtools = true;
  config.setConfigOverride("@partner/reports", "pageSize", 10);
  config.setConfigOverride("@partner/reports", "export.format", "xlsx");
  assert.equal(reports.get().pageSize, 10);
  assert.equal(reports.get().export.format, "xlsx");
  const sources = Object.fromEntries(
    config
      .getConfigEntries()
      .find((m) => m.module === "@partner/reports")
      .entries.map((e) => [e.path, e.source]),
  );
  assert.equal(sources.pageSize, "override");
  assert.equal(sources["export.format"], "override");
  assert.equal(sources.title, "default");

  // An invalid override falls through to the deployment's value.
  config.setConfigOverride("@partner/reports", "pageSize", "lots");
  assert.equal(reports.get().pageSize, 50);

  config.setConfigOverride("@partner/reports", "pageSize", null);
  config.setConfigOverride("@partner/reports", "export.format", null);
  assert.deepEqual(JSON.parse(storage.get("moh-sso:config:@partner/reports")), { export: {} });
  runtime.devtools = false;
  assert.equal(reports.get().pageSize, 50);
});

test("defining a schema or changing an override notifies listeners", () => {
  let calls = 0;
  const stop = config.onConfigChange(() => calls++);
  config.defineConfigSchema("@partner/notify", { on: { _type: Type.Boolean, _default: false } });
  runtime.devtools = true;
  config.setConfigOverride("@partner/notify", "on", true);
  stop();
  config.setConfigOverride("@partner/notify", "on", null);
  assert.equal(calls, 2);
});

test("every copy of the package shares one registry", () => {
  otherCopy.defineConfigSchema("@partner/shared", { size: { _type: Type.Number, _default: 3 } });
  assert.deepEqual(config.getConfig("@partner/shared"), { size: 3 });
});

test("with developer tools on, portalConfig is installed in the console", () => {
  config.defineConfigSchema("@partner/quiet", { a: { _type: Type.Number, _default: 1 } });
  assert.equal(globalThis.window.portalConfig, undefined);
  runtime.devtools = true;
  config.defineConfigSchema("@partner/console", { a: { _type: Type.Number, _default: 1 } });
  globalThis.window.portalConfig.set("@partner/console", "a", 2);
  assert.deepEqual(config.getConfig("@partner/console"), { a: 2 });
  globalThis.window.portalConfig.reset("@partner/console", "a");
  assert.deepEqual(config.getConfig("@partner/console"), { a: 1 });
  assert.ok(Array.isArray(globalThis.window.portalConfig.problems()));
});

test("isUrl and matches validators", () => {
  const isUrl = validators.isUrl();
  assert.equal(isUrl("https://example.org/x"), undefined);
  assert.equal(isUrl("/portal-assets/x.png"), undefined);
  assert.match(isUrl("javascript:alert(1)"), /http/);
  assert.match(isUrl("not a url"), /URL/);
  const code = validators.matches(/^[A-Z]{3}$/, "a three-letter code");
  assert.equal(code("UGX"), undefined);
  assert.equal(code("ugx"), "must be a three-letter code");
});
