// Smoke tests for @moh-sso/framework: the entry only re-exports shared packages,
// and the testing harness drives the real auth slice, API cache and providers.
// Run after `npm run build:packages`.
/* global URL */
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

// Node has no page URL, so give the API an absolute base before it loads.
globalThis.window = { __APP_CONFIG__: { API_BASE_URL: "http://portal.test/api" } };
globalThis.window.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };

const { createElement } = await import("react");
const { renderToString } = await import("react-dom/server");
const { useSelector } = await import("react-redux");
const { useLocation } = await import("react-router-dom");
const { baseApi } = await import("@moh-sso/api");
const harness = await import("@moh-sso/framework/testing");

test("the framework entry re-exports the shared packages and bundles none of them", () => {
  const source = readFileSync(
    new URL("../packages/framework/dist/index.js", import.meta.url),
    "utf8",
  );
  // @moh-sso/types exports only types, so the JavaScript has no import from it.
  for (const name of ["api", "auth", "config", "microfrontend", "state", "ui", "utils"]) {
    assert.match(source, new RegExp(`from "@moh-sso/${name}"`));
  }
  assert.match(source, /from "@moh-sso\/ui"/);
  assert.doesNotMatch(source, /function |=>/, "index.js should contain only re-exports");
});

test("createTestStore signs in the test user, or no one", () => {
  const user = harness.testUser({ permissions: ["reports:read"] });
  const state = harness.createTestStore({ user }).getState();
  assert.equal(state.auth.isAuthenticated, true);
  assert.deepEqual(state.auth.user.permissions, ["reports:read"]);
  const signedOut = harness.createTestStore({ user: null }).getState();
  assert.equal(signedOut.auth.isAuthenticated, false);
  assert.equal(signedOut.auth.loaded, true);
});

test("mockApi answers portal API calls in the response envelope and records them", async () => {
  const user = harness.testUser();
  const api = harness.mockApi(harness.portalApiRoutes(user));
  try {
    const store = harness.createTestStore({ user });
    const result = await store.dispatch(baseApi.endpoints.myHealthContexts.initiate());
    assert.equal(result.data[0].name, "Uganda (national)");
    assert.deepEqual(
      api.calls.map((call) => `${call.method} ${call.path}`),
      ["GET /me/health-contexts"],
    );
    const missing = await globalThis.fetch("http://portal.test/api/v1/nowhere");
    assert.equal(missing.status, 404);
  } finally {
    api.restore();
  }
});

test("TestProviders gives a component the store and the router location", () => {
  const store = harness.createTestStore({ user: harness.testUser({ fullName: "Ada Lovelace" }) });
  function Probe() {
    const name = useSelector((state) => state.auth.user.fullName);
    return createElement("p", null, `${name} at ${useLocation().pathname}`);
  }
  const html = renderToString(
    createElement(harness.TestProviders, { store, route: "/apps/reports" }, createElement(Probe)),
  );
  assert.match(html, /Ada Lovelace at \/apps\/reports/);
});

test("createMicrofrontendProps mirrors the shell: config entries become props, shell props win", () => {
  const props = harness.createMicrofrontendProps({
    config: {
      apiBaseUrl: "https://reports.example.org/api",
      keycloakRealm: "moh-realm",
      basename: "/x",
    },
  });
  assert.equal(props.keycloakRealm, "moh-realm");
  assert.equal(props.apiBaseUrl, "https://reports.example.org/api");
  assert.equal(props.basename, "/apps/extensions/test-module");
  assert.equal(props.auth.isAuthenticated, true);
  assert.equal(props.healthContext.activeContext.code, "UG");
});

test("createTestEventBus delivers and records events", () => {
  const bus = harness.createTestEventBus();
  const seen = [];
  const unsubscribe = bus.subscribe("saved", (event) => seen.push(event.payload));
  bus.publish({ type: "saved", source: "test", payload: 1 });
  unsubscribe();
  bus.publish({ type: "saved", source: "test", payload: 2 });
  assert.deepEqual(seen, [1]);
  assert.equal(bus.published.length, 2);
});
