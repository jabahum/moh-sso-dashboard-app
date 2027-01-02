import * as AuthSession from "expo-auth-session";
import * as Crypto from "expo-crypto";
import * as SecureStore from "expo-secure-store";
import * as WebBrowser from "expo-web-browser";

import { SignInCancelledError } from "../core/errors.js";
import type { AuthorizeRequest, AuthorizeResult, EndSessionRequest, PlatformAdapter, SecureStorage } from "../core/types.js";

/** Keychain items stay on this device and are readable after the first unlock. */
const STORE_OPTIONS: SecureStore.SecureStoreOptions = {
  keychainAccessible: SecureStore.AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY,
};

export const expoSecureStorage: SecureStorage = {
  getItem: (key) => SecureStore.getItemAsync(key, STORE_OPTIONS),
  setItem: (key, value) => SecureStore.setItemAsync(key, value, STORE_OPTIONS),
  deleteItem: (key) => SecureStore.deleteItemAsync(key, STORE_OPTIONS),
};

/**
 * Open the system browser (Custom Tabs / ASWebAuthenticationSession) with an
 * authorization code + PKCE S256 request. expo-auth-session creates the
 * verifier and the state and rejects a response whose state does not match.
 */
export async function expoAuthorize(request: AuthorizeRequest): Promise<AuthorizeResult> {
  const nonce = Crypto.randomUUID();
  const authRequest = new AuthSession.AuthRequest({
    clientId: request.clientId,
    redirectUri: request.redirectUri,
    scopes: request.scopes,
    responseType: AuthSession.ResponseType.Code,
    usePKCE: true,
    codeChallengeMethod: AuthSession.CodeChallengeMethod.S256,
    extraParams: { nonce },
  });
  const result = await authRequest.promptAsync({ authorizationEndpoint: request.authorizationEndpoint });
  if (result.type === "success") {
    const code = result.params.code;
    if (!code || !authRequest.codeVerifier) throw new Error("The authorization response had no code");
    return { code, codeVerifier: authRequest.codeVerifier, redirectUri: request.redirectUri, nonce };
  }
  if (result.type === "error") {
    throw new Error(result.params.error_description || result.params.error || "Sign-in failed");
  }
  throw new SignInCancelledError();
}

/** Clear Keycloak's browser session cookie through the end-session endpoint. */
export async function expoEndSession(request: EndSessionRequest): Promise<void> {
  const params = [`client_id=${encodeURIComponent(request.clientId)}`];
  params.push(`post_logout_redirect_uri=${encodeURIComponent(request.postLogoutRedirectUri)}`);
  if (request.idTokenHint) params.push(`id_token_hint=${encodeURIComponent(request.idTokenHint)}`);
  const separator = request.endSessionEndpoint.includes("?") ? "&" : "?";
  await WebBrowser.openAuthSessionAsync(
    `${request.endSessionEndpoint}${separator}${params.join("&")}`,
    request.postLogoutRedirectUri,
  );
}

/** The adapter used by `configure` in React Native / Expo apps. */
export function createExpoAdapter(): PlatformAdapter {
  // Completes a pending browser session when running on web; a no-op on phones.
  WebBrowser.maybeCompleteAuthSession();
  return { authorize: expoAuthorize, endSession: expoEndSession, storage: expoSecureStorage };
}
