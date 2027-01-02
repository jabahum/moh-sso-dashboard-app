// Stand-in portal for the mobile sign-in conformance suite. TEST ONLY.
//
// Serves the one portal endpoint phone apps call,
//   GET /api/v1/platform/applications/{clientId}/access
// with the same checks and answers as the real portal
// (backend/internal/features/platform): Keycloak introspection, platform
// audience, identity:read scope, the app's own client, then the person's
// roles. 401 INVALID_IDENTITY when the token is not active, 403
// APPLICATION_ACCESS_DENIED when the person has no role in the app.
//
// Test control endpoints (POST, no auth; bind to loopback only):
//   /test/users/{username}/suspend      disable the account in Keycloak (as the portal does)
//   /test/users/{username}/reinstate    enable it again
//   /test/users/{username}/unassign     remove the person's roles in the app
//   /test/users/{username}/assign       give them back
//   /test/users/{username}/end-sessions Keycloak admin logout plus revoking the mobile clients' offline tokens
//   /test/reset                         reinstate and reassign everyone, end all sessions
// GET /test/stats returns access-check counts per user.
import http from "node:http";

const env = (name, fallback) => process.env[name] ?? fallback;
const KEYCLOAK_URL = env("KEYCLOAK_URL", "http://keycloak:8080").replace(/\/+$/, "");
const REALM = env("KEYCLOAK_REALM", "mobile-conformance");
const PORTAL_CLIENT_ID = env("PORTAL_CLIENT_ID", "conformance-portal");
const PORTAL_CLIENT_SECRET = env("PORTAL_CLIENT_SECRET", "conformance-test-only-portal-secret");
const AUDIENCE = env("PLATFORM_AUDIENCE", "moh-platform-api");
const APPLICATION_ID = env("APPLICATION_ID", "conformance-mobile");
const MOBILE_CLIENTS = env("MOBILE_CLIENTS", "conformance-mobile").split(",");
const ISSUER = env("KEYCLOAK_ISSUER", "http://127.0.0.1:18180/realms/mobile-conformance");
const PORT = Number(env("PORT", "8080"));
// Who starts with a role in the app; never.assigned never has one.
const INITIAL = JSON.parse(
  env(
    "ASSIGNMENTS",
    JSON.stringify({
      "field.worker": ["screener"],
      "suspend.me": ["screener"],
      "unassign.me": ["screener"],
      "end.sessions": ["screener"],
    }),
  ),
);
const PERMISSIONS = { screener: ["screening.read", "screening.write"] };

const realmBase = `${KEYCLOAK_URL}/realms/${REALM}`;
const adminBase = `${KEYCLOAK_URL}/admin/realms/${REALM}`;
const basic = "Basic " + Buffer.from(`${encodeURIComponent(PORTAL_CLIENT_ID)}:${encodeURIComponent(PORTAL_CLIENT_SECRET)}`).toString("base64");

let assignments = structuredClone(INITIAL);
const stats = {};

function send(res, status, body, headers = {}) {
  res.writeHead(status, { "Content-Type": "application/json", "Cache-Control": "no-store", ...headers });
  res.end(JSON.stringify(body));
}
const fail = (res, status, code, message, headers) => send(res, status, { success: false, error: { code, message } }, headers);

async function introspect(token) {
  const response = await fetch(`${realmBase}/protocol/openid-connect/token/introspect`, {
    method: "POST",
    headers: { Authorization: basic, "Content-Type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ token, token_type_hint: "access_token" }),
    redirect: "error",
    signal: AbortSignal.timeout(5000),
  });
  if (!response.ok) throw new Error(`introspection HTTP ${response.status}`);
  return response.json();
}

async function adminToken() {
  const response = await fetch(`${realmBase}/protocol/openid-connect/token`, {
    method: "POST",
    headers: { Authorization: basic, "Content-Type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ grant_type: "client_credentials" }),
    signal: AbortSignal.timeout(5000),
  });
  if (!response.ok) throw new Error(`admin token HTTP ${response.status}`);
  return (await response.json()).access_token;
}

async function admin(method, path, body) {
  const token = await adminToken();
  const response = await fetch(`${adminBase}${path}`, {
    method,
    headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(5000),
  });
  if (!response.ok) throw new Error(`admin ${method} ${path} HTTP ${response.status}: ${await response.text()}`);
  const text = await response.text();
  return text ? JSON.parse(text) : undefined;
}

async function userId(username) {
  const users = await admin("GET", `/users?exact=true&username=${encodeURIComponent(username)}`);
  if (!users?.length) throw Object.assign(new Error(`no user ${username}`), { status: 404 });
  return users[0].id;
}

async function setEnabled(username, enabled) {
  const id = await userId(username);
  const user = await admin("GET", `/users/${id}`);
  await admin("PUT", `/users/${id}`, { ...user, enabled });
}

// Keycloak's admin logout ends browser sessions but NOT offline sessions, so a
// phone's offline refresh token keeps working after it. Ending a person's
// sessions must also revoke the mobile clients' offline tokens (deleting the
// client's consent does that).
async function endSessions(username) {
  const id = await userId(username);
  await admin("POST", `/users/${id}/logout`);
  for (const client of MOBILE_CLIENTS) {
    try {
      await admin("DELETE", `/users/${id}/consents/${encodeURIComponent(client)}`);
    } catch (error) {
      if (!/HTTP 404/.test(String(error.message))) throw error;
    }
  }
}

async function access(req, res, clientId) {
  const fields = (req.headers.authorization ?? "").trim().split(/\s+/);
  if (fields.length !== 2 || fields[0].toLowerCase() !== "bearer") {
    return fail(res, 401, "INVALID_IDENTITY", "valid bearer token required", { "WWW-Authenticate": 'Bearer realm="moh-platform"' });
  }
  let claims;
  try {
    claims = await introspect(fields[1]);
  } catch {
    return fail(res, 503, "PLATFORM_UNAVAILABLE", "platform dependency unavailable");
  }
  const audience = Array.isArray(claims.aud) ? claims.aud : [claims.aud];
  const client = claims.azp ?? claims.client_id;
  if (!claims.active || !claims.sub || !audience.includes(AUDIENCE) || claims.iss !== ISSUER) {
    return fail(res, 401, "INVALID_IDENTITY", "valid bearer token required", { "WWW-Authenticate": 'Bearer realm="moh-platform"' });
  }
  const username = claims.username ?? claims.preferred_username ?? "";
  stats[username] = (stats[username] ?? 0) + 1;
  const scopes = String(claims.scope ?? "").split(/\s+/);
  if (username.startsWith("service-account-") || !scopes.includes("identity:read")) {
    return fail(res, 403, "APPLICATION_ACCESS_DENIED", "application access denied");
  }
  if (clientId !== APPLICATION_ID || !MOBILE_CLIENTS.includes(client)) {
    return fail(res, 403, "APPLICATION_ACCESS_DENIED", "application access denied");
  }
  const roles = assignments[username] ?? [];
  if (!roles.length) return fail(res, 403, "APPLICATION_ACCESS_DENIED", "application access denied");
  const permissions = [...new Set(roles.flatMap((r) => PERMISSIONS[r] ?? []))].sort();
  return send(res, 200, {
    success: true,
    data: {
      applicationId: APPLICATION_ID,
      subject: claims.sub,
      roles,
      permissions,
      healthContexts: [{ id: "00000000-0000-4000-8000-0000000000d1", code: "D001", name: "Conformance District", type: "DISTRICT" }],
    },
  });
}

async function control(res, username, action) {
  switch (action) {
    case "suspend":
      await setEnabled(username, false);
      break;
    case "reinstate":
      await setEnabled(username, true);
      break;
    case "unassign":
      delete assignments[username];
      break;
    case "assign":
      assignments[username] = INITIAL[username] ?? ["screener"];
      break;
    case "end-sessions":
      await endSessions(username);
      break;
    default:
      return fail(res, 404, "NOT_FOUND", "unknown action");
  }
  return send(res, 200, { success: true, data: { username, action } });
}

async function reset(res) {
  assignments = structuredClone(INITIAL);
  for (const key of Object.keys(stats)) delete stats[key];
  for (const username of [...Object.keys(INITIAL), "never.assigned"]) {
    await setEnabled(username, true);
    await endSessions(username);
  }
  return send(res, 200, { success: true });
}

const server = http.createServer(async (req, res) => {
  const url = new URL(req.url ?? "/", "http://portal");
  try {
    let m;
    if (req.method === "GET" && url.pathname === "/healthz") return send(res, 200, { ok: true });
    if (req.method === "GET" && (m = /^\/api\/v1\/platform\/applications\/([^/]+)\/access$/.exec(url.pathname))) {
      return await access(req, res, decodeURIComponent(m[1]));
    }
    if (req.method === "GET" && url.pathname === "/test/stats") return send(res, 200, { success: true, data: stats });
    if (req.method === "POST" && url.pathname === "/test/reset") return await reset(res);
    if (req.method === "POST" && (m = /^\/test\/users\/([^/]+)\/([a-z-]+)$/.exec(url.pathname))) {
      return await control(res, decodeURIComponent(m[1]), m[2]);
    }
    return fail(res, 404, "NOT_FOUND", "resource not found");
  } catch (error) {
    console.error(error);
    return fail(res, error.status ?? 500, "PLATFORM_ERROR", String(error.message ?? error));
  }
});

server.listen(PORT, () => console.log(`stand-in portal on :${PORT} (realm ${REALM}, application ${APPLICATION_ID})`));
