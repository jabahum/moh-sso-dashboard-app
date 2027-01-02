import type { AuthorizeRequest, EndSessionRequest, PlatformAdapter, SecureStorage } from "../src/core/types.js";

export const ISSUER = "https://sso.example.test/realms/MoH";
export const PORTAL = "https://portal.example.test";
export const CLIENT_ID = "poesgo-mobile";
export const REDIRECT = "ug.go.health.poesgo:/oauth/callback";

export class MemoryStorage implements SecureStorage {
  readonly items = new Map<string, string>();
  async getItem(key: string) {
    return this.items.get(key) ?? null;
  }
  async setItem(key: string, value: string) {
    this.items.set(key, value);
  }
  async deleteItem(key: string) {
    this.items.delete(key);
  }
}

function b64url(value: object): string {
  return Buffer.from(JSON.stringify(value)).toString("base64url");
}

export function idToken(claims: Record<string, unknown>): string {
  return `${b64url({ alg: "none" })}.${b64url(claims)}.sig`;
}

type RefreshMode = "ok" | "disabled" | "session" | "network" | "503" | "no-rotation";
type AccessMode = "ok" | "denied" | "suspended" | "unauthorized" | "503" | "network";

/** A stand-in Keycloak + portal behind a fake fetch. */
export class FakeBackend {
  refreshMode: RefreshMode = "ok";
  accessMode: AccessMode = "ok";
  discoveryDown = false;
  nonce = "nonce-1";
  expiresIn = 300;
  calls = { discovery: 0, code: 0, refresh: 0, revoke: 0, access: 0 };
  revoked: string[] = [];
  bearerSeen: string[] = [];
  private counter = 0;
  /** Resolve pending token requests by hand when set. */
  gate?: Promise<void>;

  fetch: typeof fetch = async (input, init) => {
    const url = String(input);
    const form = new URLSearchParams(typeof init?.body === "string" ? init.body : "");
    if (url === `${ISSUER}/.well-known/openid-configuration`) {
      this.calls.discovery++;
      if (this.discoveryDown) throw new TypeError("Network request failed");
      return json(200, {
        issuer: ISSUER,
        authorization_endpoint: `${ISSUER}/protocol/openid-connect/auth`,
        token_endpoint: `${ISSUER}/protocol/openid-connect/token`,
        revocation_endpoint: `${ISSUER}/protocol/openid-connect/revoke`,
        end_session_endpoint: `${ISSUER}/protocol/openid-connect/logout`,
      });
    }
    if (url === `${ISSUER}/protocol/openid-connect/token`) {
      if (this.gate) await this.gate;
      if (form.get("grant_type") === "authorization_code") {
        this.calls.code++;
        if (form.get("code_verifier") !== "verifier-1" || form.get("code") !== "code-1") {
          return json(400, { error: "invalid_grant", error_description: "PKCE verification failed" });
        }
        return json(200, this.tokens());
      }
      this.calls.refresh++;
      switch (this.refreshMode) {
        case "network":
          throw new TypeError("Network request failed");
        case "503":
          return json(503, {});
        case "disabled":
          return json(400, { error: "invalid_grant", error_description: "User disabled" });
        case "session":
          return json(400, { error: "invalid_grant", error_description: "Session not active" });
        case "no-rotation": {
          const t = this.tokens();
          delete (t as Partial<typeof t>).refresh_token;
          return json(200, t);
        }
        default:
          return json(200, this.tokens());
      }
    }
    if (url === `${ISSUER}/protocol/openid-connect/revoke`) {
      this.calls.revoke++;
      this.revoked.push(form.get("token") ?? "");
      return new Response("", { status: 200 });
    }
    if (url === `${PORTAL}/api/v1/platform/applications/${CLIENT_ID}/access`) {
      this.calls.access++;
      this.bearerSeen.push(new Headers(init?.headers).get("Authorization") ?? "");
      switch (this.accessMode) {
        case "network":
          throw new TypeError("Network request failed");
        case "503":
          return json(503, { success: false, error: { code: "PLATFORM_UNAVAILABLE", message: "x" } });
        case "denied":
          return json(403, { success: false, error: { code: "APPLICATION_ACCESS_DENIED", message: "x" } });
        case "suspended":
          return json(403, { success: false, error: { code: "ACCOUNT_SUSPENDED", message: "x" } });
        case "unauthorized":
          return json(401, { success: false, error: { code: "INVALID_IDENTITY", message: "x" } });
        default:
          return json(200, {
            success: true,
            data: {
              applicationId: CLIENT_ID,
              subject: "user-1",
              roles: ["screener"],
              permissions: ["screening.write"],
              healthContexts: [{ id: "ctx-1", code: "D1", name: "District 1", type: "DISTRICT" }],
            },
          });
      }
    }
    throw new Error(`unexpected request ${url}`);
  };

  tokens() {
    const n = ++this.counter;
    return {
      access_token: `access-${n}`,
      refresh_token: `refresh-${n}`,
      id_token: idToken({ iss: ISSUER, aud: CLIENT_ID, sub: "user-1", nonce: this.nonce, preferred_username: "jdoe", name: "Jane Doe" }),
      expires_in: this.expiresIn,
      token_type: "Bearer",
    };
  }
}

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

export class FakeClock {
  t = Date.UTC(2027, 0, 1);
  now = () => this.t;
  advance(ms: number) {
    this.t += ms;
  }
}

export interface TestAdapter extends PlatformAdapter {
  storage: MemoryStorage;
  authorizeCalls: AuthorizeRequest[];
  endSessionCalls: EndSessionRequest[];
}

export function makeAdapter(backend: FakeBackend, clock: FakeClock, storage = new MemoryStorage()): TestAdapter {
  const adapter: TestAdapter = {
    storage,
    authorizeCalls: [],
    endSessionCalls: [],
    fetch: backend.fetch,
    now: clock.now,
    async authorize(request) {
      adapter.authorizeCalls.push(request);
      return { code: "code-1", codeVerifier: "verifier-1", redirectUri: request.redirectUri, nonce: "nonce-1" };
    },
    async endSession(request) {
      adapter.endSessionCalls.push(request);
    },
  };
  return adapter;
}

export const DAY = 86_400_000;
