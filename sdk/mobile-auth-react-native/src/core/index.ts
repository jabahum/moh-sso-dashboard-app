/**
 * Platform-neutral core of @moh-sso/mobile-auth. Import from
 * `@moh-sso/mobile-auth/core` to run it without Expo (tests, the conformance
 * runner, or a custom adapter).
 */
export { MobileAuthClient, DEFAULT_SCOPES, DEFAULT_OFFLINE_LIMIT_DAYS, DEFAULT_REQUEST_TIMEOUT_MS } from "./client.js";
export {
  MobileAuthError,
  SignInCancelledError,
  isMobileAuthError,
  mapAccessError,
  mapTokenError,
  SESSION_ENDING_CODES,
  type MobileAuthErrorCode,
} from "./errors.js";
export { decodeJwtClaims } from "./jwt.js";
export type {
  AuthorizeRequest,
  AuthorizeResult,
  EndSessionRequest,
  HealthContext,
  MobileAuthAccess,
  MobileAuthConfig,
  MobileAuthUser,
  OidcEndpoints,
  PlatformAdapter,
  SecureStorage,
  SessionEndedListener,
} from "./types.js";
