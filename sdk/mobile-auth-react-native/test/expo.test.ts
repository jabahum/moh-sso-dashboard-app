import { beforeEach, describe, expect, it, vi } from "vitest";

import { SignInCancelledError } from "../src/core/errors.js";
import { expoAuthorize, expoEndSession, expoSecureStorage } from "../src/expo/adapter.js";
import * as lib from "../src/index.js";
import { CLIENT_ID, FakeBackend, FakeClock, ISSUER, PORTAL, REDIRECT, makeAdapter } from "./fakes.js";

const { prompt, constructed, secure, openAuthSessionAsync } = vi.hoisted(() => ({
  prompt: vi.fn(),
  constructed: [] as unknown[],
  secure: new Map<string, string>(),
  openAuthSessionAsync: vi.fn(async (_url: string, _redirect: string) => ({ type: "success" })),
}));

vi.mock("expo-auth-session", () => ({
  ResponseType: { Code: "code" },
  CodeChallengeMethod: { S256: "S256" },
  AuthRequest: class {
    codeVerifier = "verifier-xyz";
    constructor(config: unknown) {
      constructed.push(config);
    }
    promptAsync = prompt;
  },
}));
vi.mock("expo-crypto", () => ({ randomUUID: () => "nonce-uuid" }));
vi.mock("expo-secure-store", () => ({
  AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY: 7,
  getItemAsync: async (k: string) => secure.get(k) ?? null,
  setItemAsync: async (k: string, v: string) => void secure.set(k, v),
  deleteItemAsync: async (k: string) => void secure.delete(k),
}));
vi.mock("expo-web-browser", () => ({ openAuthSessionAsync, maybeCompleteAuthSession: () => ({ type: "failed" }) }));


const request = {
  authorizationEndpoint: "https://sso.example.test/auth",
  clientId: "poesgo-mobile",
  redirectUri: "ug.go.health.poesgo:/oauth/callback",
  scopes: ["openid", "offline_access", "identity:read"],
};

beforeEach(() => {
  prompt.mockReset();
  constructed.length = 0;
});

describe("expo adapter", () => {
  it("asks for an authorization code with PKCE S256 and a nonce", async () => {
    prompt.mockResolvedValue({ type: "success", params: { code: "abc" } });
    const result = await expoAuthorize(request);
    expect(constructed[0]).toMatchObject({
      clientId: "poesgo-mobile",
      responseType: "code",
      usePKCE: true,
      codeChallengeMethod: "S256",
      extraParams: { nonce: "nonce-uuid" },
      scopes: request.scopes,
    });
    expect(prompt).toHaveBeenCalledWith({ authorizationEndpoint: request.authorizationEndpoint });
    expect(result).toEqual({ code: "abc", codeVerifier: "verifier-xyz", redirectUri: request.redirectUri, nonce: "nonce-uuid" });
  });

  it("reports a closed browser as cancelled", async () => {
    prompt.mockResolvedValue({ type: "cancel" });
    await expect(expoAuthorize(request)).rejects.toBeInstanceOf(SignInCancelledError);
  });

  it("surfaces an authorization error", async () => {
    prompt.mockResolvedValue({ type: "error", params: { error: "access_denied" } });
    await expect(expoAuthorize(request)).rejects.toThrow("access_denied");
  });

  it("opens the end-session URL with the ID token hint", async () => {
    await expoEndSession({
      endSessionEndpoint: "https://sso.example.test/logout",
      clientId: "poesgo-mobile",
      idTokenHint: "idt",
      postLogoutRedirectUri: "ug.go.health.poesgo:/oauth/callback",
    });
    expect(openAuthSessionAsync).toHaveBeenCalledWith(
      "https://sso.example.test/logout?client_id=poesgo-mobile&post_logout_redirect_uri=ug.go.health.poesgo%3A%2Foauth%2Fcallback&id_token_hint=idt",
      "ug.go.health.poesgo:/oauth/callback",
    );
  });

  it("stores values in SecureStore", async () => {
    await expoSecureStorage.setItem("k", "v");
    expect(await expoSecureStorage.getItem("k")).toBe("v");
    await expoSecureStorage.deleteItem("k");
    expect(await expoSecureStorage.getItem("k")).toBeNull();
  });
});

describe("default instance", () => {
  it("requires configure first", () => {
    expect(() => lib.accessToken()).toThrow(/configure/);
  });

  it("attaches listeners registered before configure", async () => {
    const seen: string[] = [];
    const off = lib.onSessionEnded((e) => seen.push(e.code));
    const backend = new FakeBackend();
    const clock = new FakeClock();
    lib.configure({ issuer: ISSUER, clientId: CLIENT_ID, redirectUri: REDIRECT, portalApiBase: PORTAL }, makeAdapter(backend, clock));
    await lib.signIn();
    backend.refreshMode = "session";
    clock.advance(10 * 60_000);
    await expect(lib.accessToken()).rejects.toMatchObject({ code: "session_ended" });
    expect(seen).toEqual(["session_ended"]);
    off();
  });
});
