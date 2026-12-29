/* global URL */
// Pure helpers for module-check.mjs, kept separate so they can be unit tested.
import { initSync, parse } from "es-module-lexer";

/**
 * Static and dynamic import specifiers in an ES module's source (minified or not).
 * Uses a real lexer, so text in comments and strings is never taken for an import.
 * Throws when the source is not a valid ES module.
 */
export function importSpecifiers(source) {
  initSync();
  const [imports] = parse(source);
  // `n` is undefined for a dynamic import of a computed value, which cannot be checked.
  return [
    ...new Set(
      imports.filter((entry) => entry.n !== undefined && entry.d !== -2).map((entry) => entry.n),
    ),
  ];
}

/** A bare specifier is resolved by the import map rather than as a URL or path. */
export function isBareSpecifier(specifier) {
  return !/^(?:\.{1,2}\/|\/|[a-z][a-z0-9+.-]*:)/i.test(specifier);
}

/** True when the import map resolves the specifier (exact key, or a key ending in "/" that prefixes it). */
export function importMapResolves(specifier, imports) {
  if (Object.hasOwn(imports, specifier)) return true;
  return Object.keys(imports).some((key) => key.endsWith("/") && specifier.startsWith(key));
}

/** Rewrites an import map's relative addresses against the portal's URL. */
export function absolutizeImportMap(map, baseUrl) {
  const absolute = (value) => new URL(value, baseUrl).href;
  const imports = Object.fromEntries(
    Object.entries(map.imports ?? {}).map(([key, value]) => [key, absolute(value)]),
  );
  const scopes = Object.fromEntries(
    Object.entries(map.scopes ?? {}).map(([scope, entries]) => [
      absolute(scope),
      Object.fromEntries(Object.entries(entries).map(([key, value]) => [key, absolute(value)])),
    ]),
  );
  return Object.keys(scopes).length ? { imports, scopes } : { imports };
}

/** Reads an inline <script type="importmap"> from the portal's HTML. */
export function importMapFromHtml(html) {
  const match = html.match(/<script[^>]*type=["']importmap["'][^>]*>([\s\S]*?)<\/script>/i);
  return match ? JSON.parse(match[1]) : null;
}

/** Whether an Access-Control-Allow-Origin value lets the portal origin load the module. */
export function corsAllows(header, origin) {
  if (!header) return false;
  const value = header.trim();
  return value === "*" || value === origin;
}

/** Whether a module's entry URL is acceptable for the given portal environment. */
export function entryUrlProblem(value) {
  let url;
  try {
    url = new URL(value);
  } catch {
    return "is not an absolute URL";
  }
  if (url.username || url.password || url.search || url.hash) {
    return "must not contain credentials, a query or a fragment";
  }
  if (url.protocol === "https:") return null;
  if (url.protocol === "http:" && ["localhost", "127.0.0.1", "[::1]"].includes(url.hostname)) {
    return null;
  }
  return "must use HTTPS (loopback HTTP is accepted for development and test only)";
}

/**
 * Signs that a copy of React itself was bundled into the module instead of
 * coming from the portal's import map. Two Reacts on one page break hooks.
 */
export function bundledReactMarker(source) {
  const markers = [
    "__CLIENT_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE",
    "__SECRET_INTERNALS_DO_NOT_USE_OR_YOU_WILL_BE_FIRED",
    "https://react.dev/errors/",
  ];
  return markers.find((marker) => source.includes(marker)) ?? null;
}

/** Whether a response content type is one browsers execute as a module script. */
export function isJavaScriptContentType(value) {
  return /^(?:text|application)\/(?:javascript|ecmascript|x-javascript)\b/i.test(value ?? "");
}

/**
 * Stylesheets a module's code refers to: string literals naming a .css file,
 * such as `new URL("./style.css", import.meta.url)` or `assetUrl("style.css")`,
 * resolved against the module file's URL.
 */
export function stylesheetUrls(source, moduleUrl) {
  const urls = new Set();
  for (const match of source.matchAll(/["'`]([^"'`\s]+\.css)(?:\?[^"'`\s]*)?["'`]/g)) {
    try {
      urls.add(new URL(match[1], moduleUrl).href);
    } catch {
      // Not a URL (for example a template fragment); skip it.
    }
  }
  return [...urls];
}

/**
 * What a mounted module drew that the portal already provides. `found` comes
 * from the harness page: `banners` (a top bar: role="banner", a Carbon header,
 * or a <header> that is not inside a section of the page), `signOut` (labels of
 * sign-out controls) and `sideNavs` (a sidebar such as a Carbon side nav, while
 * the portal passed the `navigation` prop). A top bar or a sign-out control is a
 * failure: the portal has both. A sidebar is a warning, because a module that
 * turns the portal's side panel off (sideNavigation: false) keeps its own.
 */
export function portalChromeProblems(found) {
  const failures = [];
  const warnings = [];
  if (found?.banners)
    failures.push(
      `Draws its own top bar (${found.banners} header element(s)) inside the portal, which already has one`,
    );
  if (found?.signOut?.length)
    failures.push(
      `Draws its own sign-out control inside the portal (${found.signOut.map((label) => `"${label}"`).join(", ")})`,
    );
  if (found?.sideNavs)
    warnings.push(
      `Draws its own sidebar (${found.sideNavs}) although the portal passed the navigation prop`,
    );
  return { failures, warnings };
}
