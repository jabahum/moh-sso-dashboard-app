import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import { URL } from "node:url";
import { runInNewContext } from "node:vm";
import ts from "typescript";

const require = createRequire(import.meta.url);

// Exercise the real handler and reducer with a controlled HTTP transport.
function loadSource(relativePath, imports = {}) {
  const source = readFileSync(new URL(relativePath, import.meta.url), "utf8");
  const { outputText } = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  });
  const exports = {};
  runInNewContext(outputText, {
    exports,
    require: (name) => imports[name] ?? require(name),
  });
  return exports;
}

const auth = loadSource("../packages/auth/src/auth/auth.slice.ts");
const unauthorized = { error: { status: 401, data: { message: "Unauthorized" } } };
const success = { data: { success: true } };

function setup(responses, apiBase = "http://localhost/api/v1") {
  const calls = [];
  let state = auth.default(undefined, auth.loginSuccess({ user: { id: "user-1" } }));
  const { baseApi } = loadSource("../packages/api/src/api/baseApi.ts", {
    "@reduxjs/toolkit/query/react": {
      createApi: (config) => config,
      fetchBaseQuery: () => async (args) => {
        calls.push(args);
        assert.ok(responses.length, "Unexpected extra HTTP request");
        const response = responses.shift();
        return typeof response === "function" ? response() : response;
      },
    },
    "@moh-sso/config": { API: { base: apiBase } },
    "../../../auth/src/auth/auth.slice": auth,
  });
  return {
    calls,
    state: () => state,
    query: (args) =>
      baseApi.baseQuery(args, { dispatch: (action) => (state = auth.default(state, action)) }, {}),
  };
}

test("persistent 401 after refresh clears auth for the login route guard", async () => {
  const app = setup([unauthorized, success, unauthorized]);
  assert.equal(await app.query("/documents"), unauthorized);
  assert.equal(app.state().isAuthenticated, false);
  assert.equal(app.state().user, null);
  assert.equal(app.state().loaded, true);
  assert.equal(app.state().loading, false);
  assert.equal(app.calls.length, 3);
});

test("successful refresh and retry keep the user signed in", async () => {
  const app = setup([unauthorized, success, success]);
  assert.equal(await app.query("/documents"), success);
  assert.equal(app.state().isAuthenticated, true);
  assert.equal(app.calls[1].url, "/auth/refresh");
});

test("failed refresh clears auth without retrying the original endpoint", async () => {
  const app = setup([unauthorized, unauthorized]);
  await app.query("/documents");
  assert.equal(app.state().isAuthenticated, false);
  assert.equal(app.calls.length, 2);
});

test("403 permission errors do not expire the session", async () => {
  const forbidden = { error: { status: 403, data: {} } };
  const app = setup([forbidden]);
  assert.equal(await app.query("/documents"), forbidden);
  assert.equal(app.state().isAuthenticated, true);
  assert.equal(app.calls.length, 1);
});

test("auth endpoints never recursively refresh on 401", async () => {
  for (const endpoint of ["refresh", "login", "logout", "callback"]) {
    const app = setup([unauthorized]);
    await app.query(`/auth/${endpoint}`);
    assert.equal(app.state().isAuthenticated, false);
    assert.equal(app.calls.length, 1);
  }
});

test("concurrent 401 responses share one refresh request", async () => {
  let finishRefresh;
  const refresh = new Promise((resolve) => (finishRefresh = resolve));
  const app = setup([unauthorized, unauthorized, () => refresh, success, unauthorized]);
  const results = [app.query("/documents"), app.query("/users")];
  await Promise.resolve();
  await Promise.resolve();
  finishRefresh(success);
  await Promise.all(results);
  assert.equal(app.calls.filter((args) => args.url === "/auth/refresh").length, 1);
  assert.equal(app.state().isAuthenticated, false);
});

test("a refresh that fails on the server or the network keeps the user signed in", async () => {
  const outages = [
    { error: { status: 503, data: { code: "SESSION_UNAVAILABLE" } } },
    { error: { status: 500, data: {} } },
    { error: { status: 429, data: {} } },
    { error: { status: "FETCH_ERROR", error: "TypeError: Failed to fetch" } },
    { error: { status: "TIMEOUT_ERROR", error: "AbortError" } },
    () => {
      throw new Error("network down");
    },
  ];
  for (const outage of outages) {
    const app = setup([unauthorized, outage]);
    // The request fails with its own 401, without a retry, but nobody is signed out.
    assert.equal(await app.query("/documents"), unauthorized);
    assert.equal(app.state().isAuthenticated, true);
    assert.equal(app.state().user?.id, "user-1");
    assert.equal(app.calls.length, 2);
  }
});

test("server errors and dropped connections on ordinary requests keep the user signed in", async () => {
  for (const failure of [
    { error: { status: 502, data: {} } },
    { error: { status: "FETCH_ERROR", error: "TypeError: Failed to fetch" } },
  ]) {
    const app = setup([failure]);
    assert.equal(await app.query("/auth/me"), failure);
    assert.equal(app.state().isAuthenticated, true);
    assert.equal(app.calls.length, 1);
  }
});

const { sessionEnded } = loadSource("../packages/auth/src/auth/session-ended.ts");

test("only a 401 counts as an ended session", () => {
  assert.equal(sessionEnded({ status: 401, data: {} }), true);
  assert.equal(sessionEnded({ error: { status: 401, data: {} } }), true);
  for (const failure of [
    { status: 500 },
    { status: 503 },
    { status: 403 },
    { status: "FETCH_ERROR" },
    { error: { status: "TIMEOUT_ERROR" } },
    { error: { status: 502 } },
    new Error("network down"),
    undefined,
    null,
  ]) {
    assert.equal(sessionEnded(failure), false, JSON.stringify(failure));
  }
});

test("the session check signs the user out only when the server says the session ended", async () => {
  let endpoints;
  const { authApi } = loadSource("../packages/auth/src/api/auth.api.ts", {
    "@moh-sso/config": { API: { auth: { me: () => "/auth/me", refresh: () => "/auth/refresh" } } },
    "@moh-sso/api": {
      baseApi: {
        injectEndpoints: ({ endpoints: build }) => {
          endpoints = build({
            query: (definition) => definition,
            mutation: (definition) => definition,
          });
          return { endpoints };
        },
      },
    },
    "../auth/auth.slice": auth,
    "./session-ended": { sessionEnded },
    "../auth/session-ended": { sessionEnded },
  });
  assert.ok(authApi);
  const check = async (failure) => {
    let state = auth.default(undefined, auth.loginSuccess({ user: { id: "user-1" } }));
    await endpoints.me.onQueryStarted(undefined, {
      dispatch: (action) => (state = auth.default(state, action)),
      queryFulfilled: Promise.reject(failure),
    });
    return state;
  };
  for (const outage of [
    { error: { status: 500 } },
    { error: { status: 503 } },
    { error: { status: "FETCH_ERROR" } },
  ]) {
    const state = await check(outage);
    assert.equal(state.isAuthenticated, true, JSON.stringify(outage));
    assert.equal(state.user?.id, "user-1");
  }
  const ended = await check({ error: { status: 401 } });
  assert.equal(ended.isAuthenticated, false);
  assert.equal(ended.user, null);
});

test("root-relative API constants are joined exactly once by the real RTK transport", async (t) => {
  const { fetchBaseQuery } = require("@reduxjs/toolkit/query/react");
  const OriginalRequest = globalThis.Request;
  globalThis.Request = class BrowserRequest extends OriginalRequest {
    constructor(input, init) {
      super(
        typeof input === "string" ? new URL(input, "http://100.83.41.39:8080").href : input,
        init,
      );
    }
  };
  t.after(() => {
    globalThis.Request = OriginalRequest;
  });

  const requests = [];
  const { baseApi } = loadSource("../packages/api/src/api/baseApi.ts", {
    "@reduxjs/toolkit/query/react": {
      createApi: (config) => config,
      fetchBaseQuery: (options) =>
        fetchBaseQuery({
          ...options,
          fetchFn: async (request) => {
            requests.push({
              url: request.url,
              method: request.method,
              credentials: request.credentials,
            });
            return new globalThis.Response(JSON.stringify({ success: true, data: {} }), {
              headers: { "content-type": "application/json" },
            });
          },
        }),
    },
    "@moh-sso/config": { API: { base: "/ssobackend/api/v1" } },
    "../../../auth/src/auth/auth.slice": auth,
  });
  const api = {
    dispatch() {},
    getState: () => ({}),
    signal: new globalThis.AbortController().signal,
  };
  for (const args of [
    "/ssobackend/api/v1/auth/me",
    { url: "/ssobackend/api/v1/auth/refresh", method: "POST" },
    "/documents",
    "users?search=test",
    "https://other.example.org/endpoint",
    "/ssobackend/api/v1?limit=1",
    "/visualizer-proxy/visualizer/datasets",
    "/visualizer_proxy/issues?limit=10",
  ]) {
    const result = await baseApi.baseQuery(args, api, {});
    assert.equal(result.error, undefined);
  }
  assert.deepEqual(
    requests.map((request) => request.url),
    [
      "http://100.83.41.39:8080/ssobackend/api/v1/auth/me",
      "http://100.83.41.39:8080/ssobackend/api/v1/auth/refresh",
      "http://100.83.41.39:8080/ssobackend/api/v1/documents",
      "http://100.83.41.39:8080/ssobackend/api/v1/users?search=test",
      "https://other.example.org/endpoint",
      "http://100.83.41.39:8080/ssobackend/api/v1?limit=1",
      "http://100.83.41.39:8080/visualizer-proxy/visualizer/datasets",
      "http://100.83.41.39:8080/visualizer_proxy/issues?limit=10",
    ],
  );
  assert.equal(requests[1].method, "POST");
  assert.ok(requests.every((request) => request.credentials === "include"));
});

test("relative API constants preserve single-flight refresh and retry", async () => {
  const app = setup([unauthorized, success, success], "/ssobackend/api/v1");
  await app.query({ url: "/ssobackend/api/v1/auth/me", method: "GET" });
  assert.deepEqual(
    app.calls.map((args) => args.url),
    ["/auth/me", "/auth/refresh", "/auth/me"],
  );
  assert.equal(app.state().isAuthenticated, true);
});
