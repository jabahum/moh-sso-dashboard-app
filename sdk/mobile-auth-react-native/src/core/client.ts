import {
  MobileAuthError,
  type MobileAuthErrorCode,
  type OAuthErrorBody,
  type PortalErrorBody,
  TransportError,
  mapAccessError,
  mapTokenError,
} from "./errors.js";
import { type HttpOptions, requestJson, trimSlash } from "./http.js";
import { decodeJwtClaims } from "./jwt.js";
import type {
  HealthContext,
  MobileAuthAccess,
  MobileAuthConfig,
  MobileAuthUser,
  OidcEndpoints,
  PlatformAdapter,
  SessionEndedListener,
} from "./types.js";

export const DEFAULT_SCOPES: readonly string[] = ["openid", "offline_access", "identity:read"];
export const DEFAULT_OFFLINE_LIMIT_DAYS = 30;
export const DEFAULT_REQUEST_TIMEOUT_MS = 15_000;
/** Refresh this long before the access token expires. */
const EXPIRY_SKEW_MS = 30_000;
const DAY_MS = 86_400_000;

interface TokenResponse extends OAuthErrorBody {
  access_token?: string;
  refresh_token?: string;
  id_token?: string;
  expires_in?: number;
}

/** What is kept in secure storage besides the tokens. */
interface StoredSession {
  user: MobileAuthUser;
  /** Epoch ms of the last successful refresh (or sign-in) plus access check. */
  lastVerifiedAt: number;
}

type StoredAccess = Omit<MobileAuthAccess, "offline">;

interface ResolvedConfig {
  issuer: string;
  clientId: string;
  redirectUri: string;
  portalApiBase: string;
  scopes: string[];
  offlineLimitMs: number;
  applicationId: string;
  requestTimeoutMs: number;
}

/**
 * The platform-neutral sign-in core: token lifecycle, single-flight refresh,
 * the offline limit, portal access checks and error mapping. All platform
 * calls go through the `PlatformAdapter`.
 */
export class MobileAuthClient {
  readonly config: Readonly<ResolvedConfig>;
  private readonly adapter: PlatformAdapter;
  private readonly http: HttpOptions;
  private readonly now: () => number;
  private readonly keys: { refresh: string; idToken: string; session: string; access: string };

  private endpoints?: OidcEndpoints;
  private token?: { value: string; expiresAt: number };
  private inflight?: Promise<string>;
  /** Bumped whenever a session starts or ends, so stale in-flight work is dropped. */
  private generation = 0;
  private listeners = new Set<SessionEndedListener>();
  /** undefined: not read from storage yet; null: no session. */
  private session?: StoredSession | null;
  private cachedAccess?: StoredAccess | null;
  private lastCheckOffline = false;

  constructor(config: MobileAuthConfig, adapter: PlatformAdapter) {
    this.config = resolveConfig(config);
    this.adapter = adapter;
    const fetchImpl = adapter.fetch ?? globalThis.fetch;
    if (typeof fetchImpl !== "function") throw new Error("No fetch implementation available");
    this.http = { fetch: fetchImpl.bind(globalThis), timeoutMs: this.config.requestTimeoutMs };
    this.now = adapter.now ?? (() => Date.now());
    const prefix = `moh-sso.${this.config.clientId.replace(/[^A-Za-z0-9._-]/g, "_")}`;
    this.keys = {
      refresh: `${prefix}.refresh`,
      idToken: `${prefix}.idtoken`,
      session: `${prefix}.session`,
      access: `${prefix}.access`,
    };
  }

  /** The signed-in person from secure storage, or null. Makes no network calls. */
  async currentUser(): Promise<MobileAuthUser | null> {
    const session = await this.loadSession();
    return session?.user ?? null;
  }

  /**
   * Sign in through the system browser, exchange the code, and ask the portal
   * for an access decision. Nothing is stored unless the portal allows access.
   */
  async signIn(): Promise<MobileAuthUser> {
    const endpoints = await this.discover();
    const authorized = await this.adapter.authorize({
      authorizationEndpoint: endpoints.authorizationEndpoint,
      clientId: this.config.clientId,
      redirectUri: this.config.redirectUri,
      scopes: this.config.scopes,
    });
    const tokens = await this.tokenRequest(endpoints, {
      grant_type: "authorization_code",
      code: authorized.code,
      redirect_uri: authorized.redirectUri,
      client_id: this.config.clientId,
      code_verifier: authorized.codeVerifier,
    });
    if (!tokens.refresh_token) {
      throw new MobileAuthError("session_ended", "Keycloak returned no refresh token; the client must allow offline_access");
    }
    let user: MobileAuthUser;
    try {
      user = this.userFromIdToken(tokens.id_token, authorized.nonce);
    } catch (cause) {
      await this.revoke(endpoints, tokens.refresh_token);
      throw new MobileAuthError("session_ended", "The ID token failed validation", { cause });
    }

    let access: StoredAccess;
    try {
      const decision = await this.fetchAccess(tokens.access_token!);
      if (typeof decision === "string") {
        throw new MobileAuthError(decision === "unauthorized" ? "session_ended" : decision);
      }
      access = decision;
    } catch (error) {
      // The portal must allow access before a session exists; there is no cached decision to fall back on.
      await this.revoke(endpoints, tokens.refresh_token);
      throw error instanceof MobileAuthError ? error : new MobileAuthError("network", undefined, { cause: error });
    }

    this.generation++;
    this.inflight = undefined;
    const session: StoredSession = { user, lastVerifiedAt: this.now() };
    await this.adapter.storage.setItem(this.keys.refresh, tokens.refresh_token);
    if (tokens.id_token) await this.adapter.storage.setItem(this.keys.idToken, tokens.id_token);
    await this.saveSession(session);
    await this.saveAccess(access);
    this.lastCheckOffline = false;
    this.setToken(tokens);
    return user;
  }

  /**
   * A valid access token. Refreshes when the current one is (nearly) expired;
   * concurrent callers share one refresh. Every refresh is followed by an
   * access check. Rejects with `network` while offline within the limit.
   */
  accessToken(): Promise<string> {
    if (this.inflight) return this.inflight;
    const token = this.token;
    if (token && token.expiresAt - EXPIRY_SKEW_MS > this.now()) return Promise.resolve(token.value);
    const run = this.refresh().finally(() => {
      if (this.inflight === run) this.inflight = undefined;
    });
    this.inflight = run;
    return run;
  }

  /**
   * The portal's decision (roles, permissions, work areas) for this app. Made
   * at sign-in and at every refresh; while offline within the limit the cached
   * decision is returned with `offline: true`.
   */
  async access(): Promise<MobileAuthAccess> {
    try {
      await this.accessToken();
    } catch (error) {
      if (error instanceof MobileAuthError && error.code === "network") {
        const cached = await this.loadAccess();
        if (cached) return { ...cached, offline: true };
      }
      throw error;
    }
    const cached = await this.loadAccess();
    if (!cached) throw new MobileAuthError("session_ended");
    return { ...cached, offline: this.lastCheckOffline };
  }

  /**
   * Sign out: clear local state, revoke the refresh token at Keycloak and end
   * the browser session. Local state is always cleared, even offline.
   */
  async signOut(): Promise<void> {
    this.generation++;
    this.inflight = undefined;
    const refreshToken = await this.adapter.storage.getItem(this.keys.refresh);
    const idToken = await this.adapter.storage.getItem(this.keys.idToken);
    await this.clear();
    let endpoints: OidcEndpoints | undefined;
    try {
      endpoints = await this.discover();
    } catch {
      return;
    }
    if (refreshToken) await this.revoke(endpoints, refreshToken);
    if (this.adapter.endSession && endpoints.endSessionEndpoint) {
      try {
        await this.adapter.endSession({
          endSessionEndpoint: endpoints.endSessionEndpoint,
          clientId: this.config.clientId,
          idTokenHint: idToken ?? undefined,
          postLogoutRedirectUri: this.config.redirectUri,
        });
      } catch {
        // The browser step is best effort; the refresh token is already revoked.
      }
    }
  }

  /**
   * Called when the session ends without the person signing out (suspended,
   * session_ended, offline_too_long, not_assigned). Returns an unsubscribe function.
   */
  onSessionEnded(listener: SessionEndedListener): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  // ------------------------------------------------------------------ internals

  private async refresh(): Promise<string> {
    const generation = this.generation;
    const session = await this.loadSession();
    const refreshToken = await this.adapter.storage.getItem(this.keys.refresh);
    if (!session || !refreshToken) throw new MobileAuthError("session_ended", "Not signed in");

    let endpoints: OidcEndpoints;
    try {
      endpoints = await this.discover();
    } catch (error) {
      return this.unreachable(session, generation, error);
    }

    let response;
    try {
      response = await requestJson<TokenResponse>(this.http, endpoints.tokenEndpoint, {
        method: "POST",
        form: { grant_type: "refresh_token", refresh_token: refreshToken, client_id: this.config.clientId },
      });
    } catch (error) {
      return this.unreachable(session, generation, error);
    }
    this.assertCurrent(generation);
    const tokens = response.body;
    if (response.status !== 200 || !tokens?.access_token) {
      const code = mapTokenError(response.status, tokens);
      if (code === "network") return this.unreachable(session, generation, tokens);
      return this.end(generation, code, tokens);
    }

    if (tokens.refresh_token) await this.adapter.storage.setItem(this.keys.refresh, tokens.refresh_token);
    if (tokens.id_token) await this.adapter.storage.setItem(this.keys.idToken, tokens.id_token);
    this.assertCurrent(generation);
    this.setToken(tokens);

    let decision: StoredAccess | MobileAuthErrorCode | "unauthorized";
    try {
      decision = await this.fetchAccess(tokens.access_token);
    } catch (error) {
      decision = "network";
      if (!(error instanceof TransportError)) throw error;
    }
    this.assertCurrent(generation);
    if (decision === "network") {
      // Keycloak answered but the portal did not: keep working within the offline limit.
      if (this.now() - session.lastVerifiedAt > this.config.offlineLimitMs) {
        return this.end(generation, "offline_too_long");
      }
      this.lastCheckOffline = true;
      return tokens.access_token;
    }
    if (decision === "unauthorized") return this.end(generation, "session_ended");
    if (typeof decision === "string") {
      return this.end(generation, decision, undefined, decision === "not_assigned" ? endpoints : undefined);
    }

    const updated: StoredSession = { ...session, lastVerifiedAt: this.now() };
    await this.saveSession(updated);
    await this.saveAccess(decision);
    this.lastCheckOffline = false;
    return tokens.access_token;
  }

  /** Keycloak or the portal could not be reached. */
  private async unreachable(session: StoredSession, generation: number, cause: unknown): Promise<never> {
    this.assertCurrent(generation);
    if (this.now() - session.lastVerifiedAt > this.config.offlineLimitMs) {
      return this.end(generation, "offline_too_long", cause);
    }
    throw new MobileAuthError("network", undefined, { cause });
  }

  /** End the session (not a sign-out the person asked for) and tell listeners. */
  private async end(
    generation: number,
    code: MobileAuthErrorCode,
    cause?: unknown,
    revokeWith?: OidcEndpoints,
  ): Promise<never> {
    this.assertCurrent(generation);
    this.generation++;
    const error = new MobileAuthError(code, undefined, cause === undefined ? undefined : { cause });
    if (revokeWith) {
      const refreshToken = await this.adapter.storage.getItem(this.keys.refresh);
      if (refreshToken) await this.revoke(revokeWith, refreshToken);
    }
    await this.clear();
    for (const listener of [...this.listeners]) {
      try {
        listener(error);
      } catch {
        // A listener's failure must not keep the session alive.
      }
    }
    throw error;
  }

  private assertCurrent(generation: number): void {
    if (generation !== this.generation) {
      throw new MobileAuthError("session_ended", "The session ended while a request was in flight");
    }
  }

  private async fetchAccess(accessToken: string): Promise<StoredAccess | MobileAuthErrorCode | "unauthorized"> {
    const url = `${this.config.portalApiBase}/api/v1/platform/applications/${encodeURIComponent(this.config.applicationId)}/access`;
    const response = await requestJson<{ data?: Partial<StoredAccess> } & Partial<StoredAccess> & PortalErrorBody>(
      this.http,
      url,
      { method: "GET", headers: { Authorization: `Bearer ${accessToken}` } },
    );
    if (response.status !== 200) return mapAccessError(response.status, response.body);
    const data = response.body?.data ?? response.body;
    if (!data || typeof data.subject !== "string") return "network";
    return {
      applicationId: data.applicationId ?? this.config.applicationId,
      subject: data.subject,
      roles: Array.isArray(data.roles) ? data.roles : [],
      permissions: Array.isArray(data.permissions) ? data.permissions : [],
      healthContexts: Array.isArray(data.healthContexts) ? (data.healthContexts as HealthContext[]) : [],
      ...(data.activeContextId ? { activeContextId: data.activeContextId } : {}),
      checkedAt: new Date(this.now()).toISOString(),
    };
  }

  private async tokenRequest(endpoints: OidcEndpoints, form: Record<string, string>): Promise<TokenResponse> {
    let response;
    try {
      response = await requestJson<TokenResponse>(this.http, endpoints.tokenEndpoint, { method: "POST", form });
    } catch (cause) {
      throw new MobileAuthError("network", undefined, { cause });
    }
    if (response.status !== 200 || !response.body?.access_token) {
      throw new MobileAuthError(mapTokenError(response.status, response.body), response.body?.error_description);
    }
    return response.body;
  }

  private async revoke(endpoints: OidcEndpoints, refreshToken: string): Promise<boolean> {
    if (!endpoints.revocationEndpoint) return false;
    try {
      const response = await requestJson(this.http, endpoints.revocationEndpoint, {
        method: "POST",
        form: { token: refreshToken, token_type_hint: "refresh_token", client_id: this.config.clientId },
      });
      return response.status === 200;
    } catch {
      return false;
    }
  }

  private async discover(): Promise<OidcEndpoints> {
    if (this.endpoints) return this.endpoints;
    let response;
    try {
      response = await requestJson<Record<string, unknown>>(
        this.http,
        `${this.config.issuer}/.well-known/openid-configuration`,
        { method: "GET" },
      );
    } catch (cause) {
      throw new MobileAuthError("network", undefined, { cause });
    }
    const doc = response.body;
    if (response.status !== 200 || !doc) {
      throw new MobileAuthError("network", `Discovery failed with HTTP ${response.status}`);
    }
    if (trimSlash(String(doc.issuer ?? "")) !== this.config.issuer) {
      throw new Error(`Discovery issuer ${String(doc.issuer)} does not match the configured issuer ${this.config.issuer}`);
    }
    const str = (v: unknown) => (typeof v === "string" && v ? v : undefined);
    const authorizationEndpoint = str(doc.authorization_endpoint);
    const tokenEndpoint = str(doc.token_endpoint);
    if (!authorizationEndpoint || !tokenEndpoint) throw new Error("Discovery document lacks authorization or token endpoint");
    this.endpoints = {
      authorizationEndpoint,
      tokenEndpoint,
      revocationEndpoint: str(doc.revocation_endpoint),
      endSessionEndpoint: str(doc.end_session_endpoint),
    };
    return this.endpoints;
  }

  private userFromIdToken(idToken: string | undefined, nonce: string | undefined): MobileAuthUser {
    if (!idToken) throw new Error("No ID token; request the openid scope");
    const claims = decodeJwtClaims(idToken);
    if (trimSlash(String(claims.iss ?? "")) !== this.config.issuer) throw new Error("ID token issuer mismatch");
    const aud = Array.isArray(claims.aud) ? claims.aud : [claims.aud];
    if (!aud.includes(this.config.clientId)) throw new Error("ID token audience mismatch");
    if (nonce !== undefined && claims.nonce !== nonce) throw new Error("ID token nonce mismatch");
    if (typeof claims.sub !== "string" || !claims.sub) throw new Error("ID token has no subject");
    const text = (v: unknown) => (typeof v === "string" && v ? v : undefined);
    const user: MobileAuthUser = { subject: claims.sub };
    const username = text(claims.preferred_username);
    const name = text(claims.name);
    const email = text(claims.email);
    if (username) user.username = username;
    if (name) user.name = name;
    if (email) user.email = email;
    return user;
  }

  private setToken(tokens: TokenResponse): void {
    const lifetime = typeof tokens.expires_in === "number" && tokens.expires_in > 0 ? tokens.expires_in : 60;
    this.token = { value: tokens.access_token!, expiresAt: this.now() + lifetime * 1000 };
  }

  private async loadSession(): Promise<StoredSession | null> {
    if (this.session !== undefined) return this.session;
    const raw = await this.adapter.storage.getItem(this.keys.session);
    let parsed: StoredSession | null = null;
    if (raw) {
      try {
        const value = JSON.parse(raw) as StoredSession;
        if (value?.user?.subject && typeof value.lastVerifiedAt === "number") parsed = value;
      } catch {
        parsed = null;
      }
    }
    this.session = parsed;
    return parsed;
  }

  private async loadAccess(): Promise<StoredAccess | null> {
    if (this.cachedAccess !== undefined) return this.cachedAccess;
    const raw = await this.adapter.storage.getItem(this.keys.access);
    let parsed: StoredAccess | null = null;
    if (raw) {
      try {
        parsed = JSON.parse(raw) as StoredAccess;
      } catch {
        parsed = null;
      }
    }
    this.cachedAccess = parsed;
    return parsed;
  }

  private async saveSession(session: StoredSession): Promise<void> {
    await this.adapter.storage.setItem(this.keys.session, JSON.stringify(session));
    this.session = session;
  }

  private async saveAccess(access: StoredAccess): Promise<void> {
    await this.adapter.storage.setItem(this.keys.access, JSON.stringify(access));
    this.cachedAccess = access;
  }

  private async clear(): Promise<void> {
    this.token = undefined;
    this.session = null;
    this.cachedAccess = null;
    this.lastCheckOffline = false;
    for (const key of Object.values(this.keys)) {
      try {
        await this.adapter.storage.deleteItem(key);
      } catch {
        // Keep clearing the other keys.
      }
    }
  }
}

function resolveConfig(config: MobileAuthConfig): ResolvedConfig {
  const required = ["issuer", "clientId", "redirectUri", "portalApiBase"] as const;
  for (const key of required) {
    if (typeof config?.[key] !== "string" || !config[key].trim()) throw new Error(`configure: ${key} is required`);
  }
  const issuer = trimSlash(config.issuer.trim());
  const portalApiBase = trimSlash(config.portalApiBase.trim());
  requireSecureUrl("issuer", issuer);
  requireSecureUrl("portalApiBase", portalApiBase);
  const offlineLimitDays = config.offlineLimitDays ?? DEFAULT_OFFLINE_LIMIT_DAYS;
  if (!(typeof offlineLimitDays === "number" && offlineLimitDays > 0 && Number.isFinite(offlineLimitDays))) {
    throw new Error("configure: offlineLimitDays must be a positive number");
  }
  const scopes = config.scopes?.length ? [...config.scopes] : [...DEFAULT_SCOPES];
  for (const needed of ["openid", "offline_access"]) if (!scopes.includes(needed)) scopes.push(needed);
  return {
    issuer,
    clientId: config.clientId.trim(),
    redirectUri: config.redirectUri.trim(),
    portalApiBase,
    scopes,
    offlineLimitMs: offlineLimitDays * DAY_MS,
    applicationId: (config.applicationId ?? config.clientId).trim(),
    requestTimeoutMs: config.requestTimeoutMs ?? DEFAULT_REQUEST_TIMEOUT_MS,
  };
}

const LOOPBACK = new Set(["localhost", "127.0.0.1", "[::1]", "10.0.2.2"]);

/**
 * HTTPS only, except loopback hosts used in development and the conformance
 * suite. Parsed by hand: React Native's URL class does not implement `hostname`.
 */
function requireSecureUrl(name: string, value: string): void {
  const match = /^([a-z][a-z0-9+.-]*):\/\/(\[[^\]]*\]|[^/:?#]+)/i.exec(value);
  if (!match) throw new Error(`configure: ${name} must be an absolute URL`);
  const scheme = match[1]!.toLowerCase();
  const host = match[2]!.toLowerCase();
  if (scheme === "https") return;
  if (scheme === "http" && LOOPBACK.has(host)) return;
  throw new Error(`configure: ${name} must use https`);
}
