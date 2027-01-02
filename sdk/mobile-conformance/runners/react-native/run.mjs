// Conformance runner for @moh-sso/mobile-auth (React Native). Drives the
// library core with a headless adapter against the suite's Keycloak and
// stand-in portal. Each test ID matches an item in ../../CHECKLIST.md.
//
//   npm --prefix sdk/mobile-auth-react-native run build
//   node --test sdk/mobile-conformance/runners/react-native/run.mjs
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { beforeEach, describe, test } from "node:test";

import { Clock, HeadlessBrowser, MemoryStorage, Network } from "./headless.mjs";

const require = createRequire(import.meta.url);
const core = require("../../../mobile-auth-react-native/dist/core/index.js");
const { MobileAuthClient, MobileAuthError, decodeJwtClaims } = core;

const ISSUER = process.env.CONFORMANCE_ISSUER ?? "http://127.0.0.1:18180/realms/mobile-conformance";
const PORTAL = process.env.CONFORMANCE_PORTAL ?? "http://127.0.0.1:18181";
const CLIENT_ID = "conformance-mobile";
const REDIRECT = "ug.go.health.conformance:/oauth/callback";
const PASSWORD = "conformance-test-only";
const REFRESH_KEY = `moh-sso.${CLIENT_ID}.refresh`;
const MIN = 60_000;
const DAY = 86_400_000;

const config = { issuer: ISSUER, clientId: CLIENT_ID, redirectUri: REDIRECT, portalApiBase: PORTAL };
const keycloakHost = new URL(ISSUER).host;
const portalHost = new URL(PORTAL).host;

/** One phone: a client with its own browser, storage, network and clock. */
function phone(username, overrides = {}) {
  const browser = new HeadlessBrowser({ username, password: PASSWORD });
  const storage = new MemoryStorage();
  const network = new Network();
  const clock = new Clock();
  const client = new MobileAuthClient(
    { ...config, ...overrides },
    { authorize: browser.authorize, endSession: browser.endSession, storage, fetch: network.fetch, now: clock.now },
  );
  const ended = [];
  client.onSessionEnded((error) => ended.push(error.code));
  return { client, browser, storage, network, clock, ended };
}

async function portal(path, method = "POST") {
  const response = await fetch(`${PORTAL}${path}`, { method, signal: AbortSignal.timeout(15000) });
  const body = await response.json();
  assert.equal(response.status, 200, `${method} ${path}: ${JSON.stringify(body)}`);
  return body.data;
}

async function rejectsWith(promise, code) {
  await assert.rejects(promise, (error) => {
    assert.ok(error instanceof MobileAuthError, `expected MobileAuthError(${code}), got ${error}`);
    assert.equal(error.code, code);
    return true;
  });
}

/** Refresh directly at Keycloak, outside the library, to see if a refresh token still works. */
async function refreshDirect(refreshToken) {
  const response = await fetch(`${ISSUER}/protocol/openid-connect/token`, {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ grant_type: "refresh_token", refresh_token: refreshToken, client_id: CLIENT_ID }),
    signal: AbortSignal.timeout(15000),
  });
  return { status: response.status, body: await response.json() };
}

const tokenCalls = (network) => network.count((c) => c.url.endsWith("/protocol/openid-connect/token"));
const accessCalls = (network) => network.count((c) => c.url.includes("/api/v1/platform/applications/"));

beforeEach(async () => {
  await portal("/test/reset");
});

describe("mobile sign-in conformance (React Native core)", () => {
  test("MC-01 sign in: PKCE S256 in the system browser, offline refresh token in secure storage, access decision", async () => {
    const p = phone("field.worker");
    const user = await p.client.signIn();
    assert.match(user.subject, /^[0-9a-f-]{36}$/);
    assert.equal(user.username, "field.worker");

    const authUrl = new URL(p.browser.authorizationUrls[0]);
    assert.equal(authUrl.searchParams.get("code_challenge_method"), "S256");
    assert.ok(authUrl.searchParams.get("code_challenge"));
    assert.ok(authUrl.searchParams.get("state"));
    assert.deepEqual(authUrl.searchParams.get("scope").split(" ").sort(), ["identity:read", "offline_access", "openid"]);
    assert.equal(authUrl.searchParams.get("redirect_uri"), REDIRECT);

    const refreshToken = p.storage.items.get(REFRESH_KEY);
    assert.ok(refreshToken, "refresh token stored in secure storage");
    assert.equal(decodeJwtClaims(refreshToken).typ, "Offline", "refresh token is an offline token");
    const accessToken = await p.client.accessToken();
    for (const value of p.storage.items.values()) assert.ok(!value.includes(accessToken), "access token is not persisted");
    assert.ok(decodeJwtClaims(accessToken).aud.includes("moh-platform-api") || decodeJwtClaims(accessToken).aud === "moh-platform-api");

    const access = await p.client.access();
    assert.deepEqual(access.roles, ["screener"]);
    assert.deepEqual(access.permissions, ["screening.read", "screening.write"]);
    assert.equal(access.subject, user.subject);
    assert.equal(access.offline, false);
    assert.equal(accessCalls(p.network), 1, "one access check at sign-in");
  });

  test("MC-01b the realm refuses an authorization request without PKCE", async () => {
    const browser = new HeadlessBrowser({ username: "field.worker", password: PASSWORD });
    const params = new URLSearchParams({ response_type: "code", client_id: CLIENT_ID, redirect_uri: REDIRECT, scope: "openid", state: "s" });
    const step = await browser.follow(await browser.get(`${ISSUER}/protocol/openid-connect/auth?${params}`), REDIRECT);
    assert.ok(step.redirect, "Keycloak redirects back with an error");
    assert.match(step.redirect, /error=invalid_request/);
  });

  test("MC-02 refresh: a new token after expiry, one refresh for concurrent callers, access re-checked", async () => {
    const p = phone("field.worker");
    await p.client.signIn();
    const first = await p.client.accessToken();
    const before = { token: tokenCalls(p.network), access: accessCalls(p.network) };

    p.clock.advance(6 * MIN);
    const tokens = await Promise.all(Array.from({ length: 10 }, () => p.client.accessToken()));
    assert.equal(new Set(tokens).size, 1, "every caller gets the same token");
    assert.notEqual(tokens[0], first);
    assert.equal(tokenCalls(p.network) - before.token, 1, "single-flight refresh");
    assert.equal(accessCalls(p.network) - before.access, 1, "access checked after the refresh");
    assert.equal((await p.client.access()).offline, false);
  });

  test("MC-03 suspended: locked out within one refresh", async () => {
    const p = phone("suspend.me");
    await p.client.signIn();
    await portal("/test/users/suspend.me/suspend");
    p.clock.advance(6 * MIN);
    await rejectsWith(p.client.accessToken(), "suspended");
    assert.deepEqual(p.ended, ["suspended"]);
    assert.equal(p.storage.items.size, 0, "secure storage cleared");
    assert.equal(await p.client.currentUser(), null);
  });

  test("MC-04 sign-out: refresh token revoked, Keycloak session ended, storage cleared", async () => {
    const p = phone("field.worker");
    await p.client.signIn();
    const refreshToken = p.storage.items.get(REFRESH_KEY);
    await p.client.signOut();

    assert.equal(p.storage.items.size, 0, "secure storage cleared");
    assert.ok(p.network.calls.some((c) => c.url.endsWith("/protocol/openid-connect/revoke") && c.body.includes("token_type_hint=refresh_token")));
    const direct = await refreshDirect(refreshToken);
    assert.equal(direct.status, 400, "the revoked refresh token no longer works");
    assert.equal(direct.body.error, "invalid_grant");
    assert.deepEqual(p.browser.endSessionResults, ["redirected"], "end-session redirected back to the app");
    await rejectsWith(p.client.accessToken(), "session_ended");
    assert.deepEqual(p.ended, [], "sign-out is not reported as an ended session");

    // The browser's Keycloak session is gone: signing in again shows the login form.
    await p.client.signIn();
    assert.equal(p.browser.sawLoginForm, true);
  });

  test("MC-04b sign-out revokes the refresh token even without the browser step", async () => {
    const p = phone("field.worker");
    await p.client.signIn();
    const refreshToken = p.storage.items.get(REFRESH_KEY);
    const headless = new MobileAuthClient(config, { authorize: p.browser.authorize, storage: p.storage, fetch: p.network.fetch, now: p.clock.now });
    await headless.signOut();
    assert.equal(p.storage.items.size, 0);
    const direct = await refreshDirect(refreshToken);
    assert.equal(direct.status, 400);
    assert.equal(direct.body.error, "invalid_grant");
  });

  test("MC-05 offline within the limit: session kept, cached access served", async () => {
    const p = phone("field.worker");
    await p.client.signIn();
    p.network.offline.add("*");
    p.clock.advance(29 * DAY);
    await rejectsWith(p.client.accessToken(), "network");
    const cached = await p.client.access();
    assert.equal(cached.offline, true);
    assert.deepEqual(cached.roles, ["screener"]);
    assert.deepEqual(p.ended, []);
    assert.ok(await p.client.currentUser());

    p.network.offline.clear();
    await p.client.accessToken();
    assert.equal((await p.client.access()).offline, false, "back online: fresh decision");
  });

  test("MC-06 offline past the limit: session ends with offline_too_long", async () => {
    const p = phone("field.worker");
    await p.client.signIn();
    p.network.offline.add("*");
    p.clock.advance(30 * DAY + MIN);
    await rejectsWith(p.client.accessToken(), "offline_too_long");
    assert.deepEqual(p.ended, ["offline_too_long"]);
    assert.equal(p.storage.items.size, 0);

    // Keycloak reachable but the portal not, with a shorter configured limit.
    const q = phone("field.worker", { offlineLimitDays: 1 });
    await q.client.signIn();
    q.network.offline.add(portalHost);
    q.clock.advance(12 * 60 * MIN);
    await q.client.accessToken();
    assert.equal((await q.client.access()).offline, true, "within the limit the cached decision is used");
    q.clock.advance(13 * 60 * MIN);
    await rejectsWith(q.client.accessToken(), "offline_too_long");
    assert.deepEqual(q.ended, ["offline_too_long"]);
  });

  test("MC-07 not_assigned: refused at sign-in, and ends a session when access is removed", async () => {
    const never = phone("never.assigned");
    await rejectsWith(never.client.signIn(), "not_assigned");
    assert.equal(never.storage.items.size, 0, "nothing stored");

    const p = phone("unassign.me");
    await p.client.signIn();
    const refreshToken = p.storage.items.get(REFRESH_KEY);
    await portal("/test/users/unassign.me/unassign");
    p.clock.advance(6 * MIN);
    await rejectsWith(p.client.accessToken(), "not_assigned");
    assert.deepEqual(p.ended, ["not_assigned"]);
    assert.equal(p.storage.items.size, 0);
    const direct = await refreshDirect(refreshToken);
    assert.equal(direct.status, 400, "the refresh token was revoked");
  });

  test("MC-08 session_ended: an administrator ends the person's sessions", async () => {
    const p = phone("end.sessions");
    await p.client.signIn();
    await portal("/test/users/end.sessions/end-sessions");
    p.clock.advance(6 * MIN);
    await rejectsWith(p.client.accessToken(), "session_ended");
    assert.deepEqual(p.ended, ["session_ended"]);
  });

  test("MC-09 network: unreachable Keycloak or portal maps to network and stores nothing", async () => {
    const noPortal = phone("field.worker", { portalApiBase: "http://127.0.0.1:9" });
    await rejectsWith(noPortal.client.signIn(), "network");
    assert.equal(noPortal.storage.items.size, 0);

    const noKeycloak = phone("field.worker");
    noKeycloak.network.offline.add(keycloakHost);
    await rejectsWith(noKeycloak.client.signIn(), "network");
    assert.equal(noKeycloak.storage.items.size, 0);
  });
});
