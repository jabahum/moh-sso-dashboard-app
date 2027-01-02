// A headless stand-in for the phone's system browser and secure storage, used
// by the conformance runner to drive the library core against a real Keycloak.
//
// The browser step is done the way a person would do it, over plain HTTP:
// open the authorization URL (auth code + PKCE S256 + state + nonce), read
// Keycloak's login form, post the username and password, and stop at the
// redirect to the app's custom-scheme redirect URI. A cookie jar keeps the
// Keycloak browser session, so sign-out can be checked the same way.
import { createHash, randomBytes } from "node:crypto";

const b64url = (buf) => Buffer.from(buf).toString("base64url");

export class MemoryStorage {
  items = new Map();
  async getItem(key) {
    return this.items.get(key) ?? null;
  }
  async setItem(key, value) {
    this.items.set(key, value);
  }
  async deleteItem(key) {
    this.items.delete(key);
  }
}

export class HeadlessBrowser {
  constructor({ username, password }) {
    this.username = username;
    this.password = password;
    this.cookies = new Map();
    /** Every authorization URL opened, for checks on the request. */
    this.authorizationUrls = [];
    /** Whether the last authorize showed the login form (no live browser session). */
    this.sawLoginForm = false;
    this.endSessionResults = [];
  }

  async get(url) {
    return this.request(url, { method: "GET" });
  }

  async request(url, init) {
    const headers = { ...(init.headers ?? {}) };
    if (this.cookies.size) headers.Cookie = [...this.cookies].map(([k, v]) => `${k}=${v}`).join("; ");
    const response = await fetch(url, { ...init, headers, redirect: "manual", signal: AbortSignal.timeout(15000) });
    for (const cookie of response.headers.getSetCookie?.() ?? []) {
      const [pair, ...attrs] = cookie.split(";");
      const eq = pair.indexOf("=");
      const name = pair.slice(0, eq).trim();
      const value = pair.slice(eq + 1).trim();
      const expired = attrs.some((a) => /max-age=0\b/i.test(a) || /expires=thu, 01 jan 1970/i.test(a));
      if (expired || value === "") this.cookies.delete(name);
      else this.cookies.set(name, value);
    }
    return response;
  }

  /** Follow HTTP redirects until one leaves for `stopAt` or a page is shown. */
  async follow(response, stopAt) {
    for (let hops = 0; hops < 10; hops++) {
      if (response.status < 300 || response.status >= 400) return { response };
      const location = new URL(response.headers.get("location"), response.url).toString();
      const raw = response.headers.get("location");
      if (raw.startsWith(stopAt)) return { redirect: raw };
      response = await this.get(location);
    }
    throw new Error("too many redirects");
  }

  /** PlatformAdapter.authorize */
  authorize = async ({ authorizationEndpoint, clientId, redirectUri, scopes }) => {
    const codeVerifier = b64url(randomBytes(32));
    const challenge = b64url(createHash("sha256").update(codeVerifier).digest());
    const state = b64url(randomBytes(16));
    const nonce = b64url(randomBytes(16));
    const params = new URLSearchParams({
      response_type: "code",
      client_id: clientId,
      redirect_uri: redirectUri,
      scope: scopes.join(" "),
      state,
      nonce,
      code_challenge: challenge,
      code_challenge_method: "S256",
    });
    const url = `${authorizationEndpoint}?${params}`;
    this.authorizationUrls.push(url);
    let step = await this.follow(await this.get(url), redirectUri);
    this.sawLoginForm = false;
    if (!step.redirect) {
      const html = await step.response.text();
      const form = /<form[^>]*id="kc-form-login"[^>]*action="([^"]+)"/i.exec(html);
      if (!form) throw new Error(`Keycloak showed no login form (HTTP ${step.response.status})`);
      this.sawLoginForm = true;
      const action = form[1].replace(/&amp;/g, "&");
      const posted = await this.request(action, {
        method: "POST",
        headers: { "Content-Type": "application/x-www-form-urlencoded" },
        body: new URLSearchParams({ username: this.username, password: this.password, credentialId: "" }).toString(),
      });
      step = await this.follow(posted, redirectUri);
      if (!step.redirect) {
        const page = await step.response.text();
        const message = /<span[^>]*id="input-error"[^>]*>([^<]*)</i.exec(page)?.[1]?.trim()
          ?? /class="[^"]*alert-error[^"]*"[\s\S]*?<span[^>]*>([^<]*)</i.exec(page)?.[1]?.trim();
        throw new Error(`Keycloak did not redirect after login${message ? `: ${message}` : ""}`);
      }
    }
    const query = new URLSearchParams(step.redirect.slice(step.redirect.indexOf("?") + 1));
    if (query.get("state") !== state) throw new Error("state mismatch");
    if (query.get("error")) throw new Error(`authorization error: ${query.get("error")} ${query.get("error_description") ?? ""}`);
    const code = query.get("code");
    if (!code) throw new Error("no code in the redirect");
    return { code, codeVerifier, redirectUri, nonce };
  };

  /** PlatformAdapter.endSession: open the end-session URL with the browser cookies. */
  endSession = async ({ endSessionEndpoint, clientId, idTokenHint, postLogoutRedirectUri }) => {
    const params = new URLSearchParams({ client_id: clientId, post_logout_redirect_uri: postLogoutRedirectUri });
    if (idTokenHint) params.set("id_token_hint", idTokenHint);
    const step = await this.follow(await this.get(`${endSessionEndpoint}?${params}`), postLogoutRedirectUri);
    this.endSessionResults.push(step.redirect ? "redirected" : `page ${step.response.status}`);
  };
}

/** fetch wrapper that can pretend the phone is offline, per host, and counts calls. */
export class Network {
  offline = new Set();
  calls = [];
  fetch = async (input, init) => {
    const url = String(input);
    this.calls.push({ url, method: init?.method ?? "GET", body: typeof init?.body === "string" ? init.body : "" });
    const host = new URL(url).host;
    if (this.offline.has("*") || this.offline.has(host)) throw new TypeError("Network request failed");
    return fetch(input, init);
  };
  count(predicate) {
    return this.calls.filter(predicate).length;
  }
}

export class Clock {
  t = Date.now();
  now = () => this.t;
  advance(ms) {
    this.t += ms;
  }
}
