/**
 * The fixed error codes shared by every platform library.
 *
 * - `suspended`: the account is disabled (suspended in the portal).
 * - `session_ended`: the Keycloak session is gone (signed out elsewhere,
 *   ended by an administrator, expired, or the refresh token was revoked).
 * - `offline_too_long`: the portal could not be reached and the last
 *   successful check is older than the offline limit.
 * - `not_assigned`: the person has no access to this app in the portal.
 * - `network`: Keycloak or the portal could not be reached. The session is
 *   kept; this is the only code that does not sign the person out.
 */
export type MobileAuthErrorCode =
  | "suspended"
  | "session_ended"
  | "offline_too_long"
  | "not_assigned"
  | "network";

export const SESSION_ENDING_CODES: readonly MobileAuthErrorCode[] = [
  "suspended",
  "session_ended",
  "offline_too_long",
  "not_assigned",
];

export class MobileAuthError extends Error {
  readonly code: MobileAuthErrorCode;
  /** Whether the session was ended (every code except `network`). */
  readonly sessionEnded: boolean;

  constructor(code: MobileAuthErrorCode, message?: string, options?: { cause?: unknown }) {
    super(message ?? defaultMessage(code), options);
    this.name = "MobileAuthError";
    this.code = code;
    this.sessionEnded = code !== "network";
  }
}

/** The person closed the browser before finishing sign-in. Not a session error. */
export class SignInCancelledError extends Error {
  constructor() {
    super("Sign-in was cancelled");
    this.name = "SignInCancelledError";
  }
}

export function isMobileAuthError(error: unknown, code?: MobileAuthErrorCode): error is MobileAuthError {
  return error instanceof MobileAuthError && (code === undefined || error.code === code);
}

function defaultMessage(code: MobileAuthErrorCode): string {
  switch (code) {
    case "suspended":
      return "Your account is suspended. Contact your administrator.";
    case "session_ended":
      return "Your session has ended. Sign in again.";
    case "offline_too_long":
      return "You have been offline too long. Connect to the internet and sign in again.";
    case "not_assigned":
      return "You do not have access to this app. Ask your administrator for access.";
    case "network":
      return "The sign-in service could not be reached. Check your connection.";
  }
}

/** Thrown by the HTTP helpers when the request never got an HTTP answer. */
export class TransportError extends Error {
  constructor(message: string, options?: { cause?: unknown }) {
    super(message, options);
    this.name = "TransportError";
  }
}

/** An OAuth error response from Keycloak's token endpoint. */
export interface OAuthErrorBody {
  error?: string;
  error_description?: string;
}

/**
 * Map a failed refresh (or code exchange) to an error code.
 * Keycloak answers `invalid_grant` with "User disabled" / "Account disabled"
 * for a disabled account, and other descriptions ("Session not active",
 * "Token is not active", "Stale token", …) when the session is gone.
 */
export function mapTokenError(status: number, body: OAuthErrorBody | undefined): MobileAuthErrorCode {
  if (status >= 500 || status === 429) return "network";
  const description = body?.error_description ?? "";
  if (body?.error === "invalid_grant" && /disabled/i.test(description)) return "suspended";
  if (status >= 400) return "session_ended";
  return "network";
}

/** The portal's error envelope: `{ success: false, error: { code, message } }`. */
export interface PortalErrorBody {
  error?: { code?: string; message?: string };
}

/** Portal error codes that mean the account itself is suspended. */
const SUSPENDED_CODES = new Set(["ACCOUNT_SUSPENDED", "USER_SUSPENDED", "IDENTITY_SUSPENDED"]);

/**
 * Map a refused access decision.
 * - 401 `INVALID_IDENTITY`: the token is no longer active (session gone or account disabled).
 * - 403 `APPLICATION_ACCESS_DENIED` (and any other 4xx): not assigned to this app (or app inactive).
 * - 403 with a suspension code: suspended.
 * - 5xx / 429 (`PLATFORM_UNAVAILABLE`, …): treated as unreachable.
 */
export function mapAccessError(status: number, body: PortalErrorBody | undefined): MobileAuthErrorCode | "unauthorized" {
  if (status >= 500 || status === 429) return "network";
  const code = body?.error?.code ?? "";
  if (SUSPENDED_CODES.has(code)) return "suspended";
  if (status === 401) return "unauthorized";
  if (status >= 400) return "not_assigned";
  return "network";
}
