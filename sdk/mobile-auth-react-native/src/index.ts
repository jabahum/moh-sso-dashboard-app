import { MobileAuthClient } from "./core/client.js";
import { MobileAuthError } from "./core/errors.js";
import type {
  MobileAuthAccess,
  MobileAuthConfig,
  MobileAuthUser,
  PlatformAdapter,
  SessionEndedListener,
} from "./core/types.js";
import { createExpoAdapter } from "./expo/adapter.js";

export * from "./core/index.js";
export { createExpoAdapter, expoAuthorize, expoEndSession, expoSecureStorage } from "./expo/adapter.js";

let client: MobileAuthClient | undefined;
const pendingListeners = new Set<SessionEndedListener>();
const detach = new Map<SessionEndedListener, () => void>();

function current(): MobileAuthClient {
  if (!client) throw new Error("@moh-sso/mobile-auth: call configure() first");
  return client;
}

/**
 * Set up sign-in once, at app start. `adapter` is for tests; apps leave it out
 * and get the Expo adapter.
 */
export function configure(config: MobileAuthConfig, adapter?: PlatformAdapter): void {
  for (const off of detach.values()) off();
  detach.clear();
  client = new MobileAuthClient(config, adapter ?? createExpoAdapter());
  for (const listener of pendingListeners) detach.set(listener, client.onSessionEnded(listener));
}

/** Sign in through the system browser. Resolves with the signed-in person. */
export function signIn(): Promise<MobileAuthUser> {
  return current().signIn();
}

/** The signed-in person from secure storage, or null. No network calls. */
export function currentUser(): Promise<MobileAuthUser | null> {
  return current().currentUser();
}

/** A valid access token; refreshes itself (one refresh at a time). */
export function accessToken(): Promise<string> {
  return current().accessToken();
}

/** The portal's roles, permissions and work areas for this app. */
export function access(): Promise<MobileAuthAccess> {
  return current().access();
}

/** Revoke the refresh token, end the browser session and clear storage. */
export function signOut(): Promise<void> {
  return current().signOut();
}

/**
 * Listen for the session ending on its own (suspended, session_ended,
 * offline_too_long, not_assigned). May be called before `configure`.
 * Returns an unsubscribe function.
 */
export function onSessionEnded(listener: (error: MobileAuthError) => void): () => void {
  pendingListeners.add(listener);
  if (client) detach.set(listener, client.onSessionEnded(listener));
  return () => {
    pendingListeners.delete(listener);
    detach.get(listener)?.();
    detach.delete(listener);
  };
}
