/**
 * Settings an app passes to `configure`. The same names are used by every
 * platform library (React Native, Flutter, Kotlin).
 */
export interface MobileAuthConfig {
  /** Keycloak realm issuer, e.g. `https://sso.health.go.ug/realms/MoH`. */
  issuer: string;
  /** The app's public Keycloak client, e.g. `poesgo-mobile`. */
  clientId: string;
  /** The app's redirect URI, `ug.go.health.<app>:/oauth/callback`. */
  redirectUri: string;
  /** Portal API origin, e.g. `https://portals.health.go.ug`. */
  portalApiBase: string;
  /**
   * Scopes to request. Default: `openid offline_access identity:read`.
   * Add the platform audience scope when the realm does not give it to the
   * client by default.
   */
  scopes?: string[];
  /**
   * How long the app may keep working without reaching the portal, counted
   * from the last successful refresh and access check. Default: 30.
   */
  offlineLimitDays?: number;
  /**
   * Application ID used in the access-decision path
   * (`/api/v1/platform/applications/{applicationId}/access`). Defaults to
   * `clientId`; set it only when the portal registers the app under a
   * different ID than its mobile client.
   */
  applicationId?: string;
  /** Per-request timeout in milliseconds. Default: 15000. */
  requestTimeoutMs?: number;
}

/** The signed-in person, from the ID token. */
export interface MobileAuthUser {
  /** Keycloak user ID (`sub`); the same ID the portal uses. */
  subject: string;
  username?: string;
  name?: string;
  email?: string;
}

/** One of a person's work areas, as the portal returns it. */
export interface HealthContext {
  id: string;
  code: string;
  name: string;
  type: string;
  [key: string]: unknown;
}

/** The portal's access decision for this app, plus when it was made. */
export interface MobileAuthAccess {
  applicationId: string;
  subject: string;
  roles: string[];
  permissions: string[];
  healthContexts: HealthContext[];
  activeContextId?: string;
  /** When the portal last confirmed this decision (ISO 8601). */
  checkedAt: string;
  /** True when the portal could not be reached and this is the cached decision. */
  offline: boolean;
}

/** OIDC endpoints read from the issuer's discovery document. */
export interface OidcEndpoints {
  authorizationEndpoint: string;
  tokenEndpoint: string;
  revocationEndpoint?: string;
  endSessionEndpoint?: string;
}

export interface AuthorizeRequest {
  authorizationEndpoint: string;
  clientId: string;
  redirectUri: string;
  scopes: string[];
}

/**
 * Result of the browser step. The adapter creates the PKCE verifier (S256)
 * and the state and checks the state on return; the core exchanges the code.
 */
export interface AuthorizeResult {
  code: string;
  codeVerifier: string;
  redirectUri: string;
  /** Nonce sent in the authorization request; checked against the ID token. */
  nonce?: string;
}

export interface EndSessionRequest {
  endSessionEndpoint: string;
  clientId: string;
  idTokenHint?: string;
  postLogoutRedirectUri: string;
}

/** Key-value storage backed by the Android Keystore / iOS Keychain. */
export interface SecureStorage {
  getItem(key: string): Promise<string | null>;
  setItem(key: string, value: string): Promise<void>;
  deleteItem(key: string): Promise<void>;
}

/**
 * Everything the core needs from the platform. The Expo adapter implements it
 * with expo-auth-session, expo-web-browser and expo-secure-store; tests and the
 * conformance runner implement it headlessly.
 */
export interface PlatformAdapter {
  /** Open the system browser for sign-in (auth code + PKCE S256). */
  authorize(request: AuthorizeRequest): Promise<AuthorizeResult>;
  /** End the browser's Keycloak session (optional; errors are ignored). */
  endSession?(request: EndSessionRequest): Promise<void>;
  storage: SecureStorage;
  /** Defaults to the global `fetch`. */
  fetch?: typeof fetch;
  /** Defaults to `Date.now`. */
  now?: () => number;
}

export type SessionEndedListener = (error: import("./errors.js").MobileAuthError) => void;
