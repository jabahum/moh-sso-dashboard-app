import { beforeEach, describe, expect, it, vi } from "vitest";

import { MobileAuthClient } from "../src/core/client.js";
import { MobileAuthError, type MobileAuthErrorCode } from "../src/core/errors.js";
import { CLIENT_ID, DAY, FakeBackend, FakeClock, ISSUER, MemoryStorage, PORTAL, REDIRECT, makeAdapter, type TestAdapter } from "./fakes.js";

const config = { issuer: ISSUER, clientId: CLIENT_ID, redirectUri: REDIRECT, portalApiBase: PORTAL };
const MIN = 60_000;

let backend: FakeBackend;
let clock: FakeClock;
let adapter: TestAdapter;
let client: MobileAuthClient;
let ended: MobileAuthErrorCode[];

async function rejectsWith(promise: Promise<unknown>, code: MobileAuthErrorCode) {
  const error = await promise.then(
    () => undefined,
    (e: unknown) => e,
  );
  expect(error).toBeInstanceOf(MobileAuthError);
  expect((error as MobileAuthError).code).toBe(code);
}

function storedKeys() {
  return [...adapter.storage.items.keys()].sort();
}

beforeEach(() => {
  backend = new FakeBackend();
  clock = new FakeClock();
  adapter = makeAdapter(backend, clock);
  client = new MobileAuthClient(config, adapter);
  ended = [];
  client.onSessionEnded((e) => ended.push(e.code));
});

describe("configure", () => {
  it("applies the contract defaults", () => {
    expect(client.config.scopes).toEqual(["openid", "offline_access", "identity:read"]);
    expect(client.config.offlineLimitMs).toBe(30 * DAY);
    expect(client.config.applicationId).toBe(CLIENT_ID);
  });

  it("keeps openid and offline_access in custom scopes", () => {
    const c = new MobileAuthClient({ ...config, scopes: ["identity:read", "platform-audience"] }, adapter);
    expect(c.config.scopes).toEqual(["identity:read", "platform-audience", "openid", "offline_access"]);
  });

  it("requires https except on loopback", () => {
    expect(() => new MobileAuthClient({ ...config, issuer: "http://sso.example.test/realms/MoH" }, adapter)).toThrow(/https/);
    expect(() => new MobileAuthClient({ ...config, portalApiBase: "http://10.0.2.2:8080" }, adapter)).not.toThrow();
    expect(() => new MobileAuthClient({ ...config, issuer: "http://127.0.0.1:18180/realms/x" }, adapter)).not.toThrow();
    expect(() => new MobileAuthClient({ ...config, clientId: " " }, adapter)).toThrow(/clientId/);
    expect(() => new MobileAuthClient({ ...config, offlineLimitDays: 0 }, adapter)).toThrow(/offlineLimitDays/);
  });
});

describe("signIn", () => {
  it("runs the browser step, checks access and stores the refresh token in secure storage", async () => {
    const user = await client.signIn();
    expect(user).toEqual({ subject: "user-1", username: "jdoe", name: "Jane Doe" });
    expect(adapter.authorizeCalls[0]).toMatchObject({ clientId: CLIENT_ID, redirectUri: REDIRECT });
    expect(backend.bearerSeen).toEqual(["Bearer access-1"]);
    expect(adapter.storage.items.get("moh-sso.poesgo-mobile.refresh")).toBe("refresh-1");
    // The access token is kept in memory only.
    for (const value of adapter.storage.items.values()) expect(value).not.toContain("access-1");
    expect(await client.accessToken()).toBe("access-1");
    expect(await client.currentUser()).toEqual(user);
    const access = await client.access();
    expect(access).toMatchObject({ roles: ["screener"], permissions: ["screening.write"], offline: false });
    expect(access.healthContexts).toHaveLength(1);
  });

  it("stores nothing and revokes when the person is not assigned", async () => {
    backend.accessMode = "denied";
    await rejectsWith(client.signIn(), "not_assigned");
    expect(storedKeys()).toEqual([]);
    expect(backend.revoked).toEqual(["refresh-1"]);
    expect(ended).toEqual([]);
  });

  it("maps a suspension code from the portal", async () => {
    backend.accessMode = "suspended";
    await rejectsWith(client.signIn(), "suspended");
  });

  it("fails with network when the portal cannot be reached", async () => {
    backend.accessMode = "network";
    await rejectsWith(client.signIn(), "network");
    expect(storedKeys()).toEqual([]);
  });

  it("fails with network when Keycloak cannot be reached", async () => {
    backend.discoveryDown = true;
    await rejectsWith(client.signIn(), "network");
  });

  it("rejects an ID token with the wrong nonce", async () => {
    backend.nonce = "other";
    await rejectsWith(client.signIn(), "session_ended");
    expect(storedKeys()).toEqual([]);
  });
});

describe("accessToken", () => {
  beforeEach(async () => {
    await client.signIn();
  });

  it("reuses the token until it is about to expire, then refreshes and re-checks access", async () => {
    clock.advance(4 * MIN);
    expect(await client.accessToken()).toBe("access-1");
    expect(backend.calls.refresh).toBe(0);
    clock.advance(31_000); // within the 30 s skew of expiry
    expect(await client.accessToken()).toBe("access-2");
    expect(backend.calls.refresh).toBe(1);
    expect(backend.calls.access).toBe(2);
    expect(adapter.storage.items.get("moh-sso.poesgo-mobile.refresh")).toBe("refresh-2");
  });

  it("keeps the old refresh token when Keycloak does not rotate it", async () => {
    backend.refreshMode = "no-rotation";
    clock.advance(10 * MIN);
    await client.accessToken();
    expect(adapter.storage.items.get("moh-sso.poesgo-mobile.refresh")).toBe("refresh-1");
  });

  it("makes one refresh for concurrent callers", async () => {
    clock.advance(10 * MIN);
    let open!: () => void;
    backend.gate = new Promise((r) => (open = r));
    const calls = Array.from({ length: 5 }, () => client.accessToken());
    open();
    const tokens = await Promise.all(calls);
    expect(new Set(tokens)).toEqual(new Set(["access-2"]));
    expect(backend.calls.refresh).toBe(1);
  });

  it("ends the session as suspended when Keycloak says the user is disabled", async () => {
    backend.refreshMode = "disabled";
    clock.advance(10 * MIN);
    await rejectsWith(client.accessToken(), "suspended");
    expect(ended).toEqual(["suspended"]);
    expect(storedKeys()).toEqual([]);
    await rejectsWith(client.accessToken(), "session_ended");
    expect(ended).toEqual(["suspended"]);
  });

  it("ends the session when the Keycloak session is gone", async () => {
    backend.refreshMode = "session";
    clock.advance(10 * MIN);
    await rejectsWith(client.accessToken(), "session_ended");
    expect(ended).toEqual(["session_ended"]);
  });

  it("ends the session as not_assigned when the portal refuses after a refresh, and revokes", async () => {
    backend.accessMode = "denied";
    clock.advance(10 * MIN);
    await rejectsWith(client.accessToken(), "not_assigned");
    expect(ended).toEqual(["not_assigned"]);
    expect(backend.revoked).toEqual(["refresh-2"]);
    expect(storedKeys()).toEqual([]);
  });

  it("ends the session when the portal says the token is not active", async () => {
    backend.accessMode = "unauthorized";
    clock.advance(10 * MIN);
    await rejectsWith(client.accessToken(), "session_ended");
    expect(ended).toEqual(["session_ended"]);
  });
});

describe("offline limit", () => {
  beforeEach(async () => {
    await client.signIn();
  });

  it("keeps the session and the cached access while offline within the limit", async () => {
    backend.refreshMode = "network";
    clock.advance(29 * DAY);
    await rejectsWith(client.accessToken(), "network");
    expect(ended).toEqual([]);
    const access = await client.access();
    expect(access).toMatchObject({ roles: ["screener"], offline: true });
    expect(await client.currentUser()).not.toBeNull();
  });

  it("treats Keycloak 5xx like offline", async () => {
    backend.refreshMode = "503";
    clock.advance(DAY);
    await rejectsWith(client.accessToken(), "network");
    expect(ended).toEqual([]);
  });

  it("ends the session once the last check is older than the limit", async () => {
    backend.refreshMode = "network";
    clock.advance(30 * DAY + MIN);
    await rejectsWith(client.accessToken(), "offline_too_long");
    expect(ended).toEqual(["offline_too_long"]);
    expect(storedKeys()).toEqual([]);
  });

  it("counts from the last successful check, not from sign-in", async () => {
    clock.advance(20 * DAY);
    await client.accessToken(); // online refresh + access check
    backend.refreshMode = "network";
    clock.advance(20 * DAY);
    await rejectsWith(client.accessToken(), "network");
    expect(ended).toEqual([]);
  });

  it("returns the fresh token when only the portal is unreachable, within the limit", async () => {
    backend.accessMode = "503";
    clock.advance(DAY);
    expect(await client.accessToken()).toBe("access-2");
    expect((await client.access()).offline).toBe(true);
    backend.accessMode = "ok";
    clock.advance(10 * MIN);
    await client.accessToken();
    expect((await client.access()).offline).toBe(false);
  });

  it("ends the session when only the portal is unreachable past the limit", async () => {
    backend.accessMode = "network";
    clock.advance(31 * DAY);
    await rejectsWith(client.accessToken(), "offline_too_long");
  });

  it("honours a custom offline limit", async () => {
    const c = new MobileAuthClient({ ...config, offlineLimitDays: 2 }, makeAdapter(backend, clock, new MemoryStorage()));
    await c.signIn();
    backend.refreshMode = "network";
    clock.advance(2 * DAY + MIN);
    await rejectsWith(c.accessToken(), "offline_too_long");
  });
});

describe("signOut", () => {
  beforeEach(async () => {
    await client.signIn();
  });

  it("revokes the refresh token, ends the browser session and clears storage", async () => {
    await client.signOut();
    expect(backend.revoked).toEqual(["refresh-1"]);
    expect(adapter.endSessionCalls).toHaveLength(1);
    expect(adapter.endSessionCalls[0]).toMatchObject({ clientId: CLIENT_ID, postLogoutRedirectUri: REDIRECT });
    expect(adapter.endSessionCalls[0]!.idTokenHint).toBeTruthy();
    expect(storedKeys()).toEqual([]);
    expect(await client.currentUser()).toBeNull();
    await rejectsWith(client.accessToken(), "session_ended");
    expect(ended).toEqual([]);
  });

  it("clears storage even when offline", async () => {
    const c = new MobileAuthClient(config, makeAdapter(backend, clock, adapter.storage));
    backend.discoveryDown = true;
    await c.signOut();
    expect(storedKeys()).toEqual([]);
  });

  it("drops a refresh that finishes after sign-out", async () => {
    clock.advance(10 * MIN);
    let open!: () => void;
    backend.gate = new Promise((r) => (open = r));
    const pending = client.accessToken();
    await vi.waitFor(() => expect(backend.calls.discovery).toBe(1));
    await client.signOut();
    open();
    await rejectsWith(pending, "session_ended");
    expect(adapter.storage.items.get("moh-sso.poesgo-mobile.refresh")).toBeUndefined();
    expect(ended).toEqual([]);
  });
});

describe("restore", () => {
  it("picks up a stored session in a new client (app restart)", async () => {
    await client.signIn();
    const restarted = new MobileAuthClient(config, makeAdapter(backend, clock, adapter.storage));
    expect(await restarted.currentUser()).toMatchObject({ subject: "user-1" });
    expect(await restarted.accessToken()).toBe("access-2");
    expect(backend.calls.refresh).toBe(1);
  });

  it("applies the offline limit to a stored session", async () => {
    await client.signIn();
    backend.refreshMode = "network";
    clock.advance(31 * DAY);
    const restarted = new MobileAuthClient(config, makeAdapter(backend, clock, adapter.storage));
    await rejectsWith(restarted.accessToken(), "offline_too_long");
  });
});
