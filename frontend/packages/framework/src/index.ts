/**
 * @moh-sso/framework: the public API of every @moh-sso shared package, from one
 * import. Modules depend on this package alone instead of nine.
 *
 *   import { useAuthorization, ErrorState, createReactMicrofrontendLifecycle } from "@moh-sso/framework";
 *
 * Nothing is bundled here: each line re-exports a package that the portal's import
 * map already provides, so the page keeps one copy of each (one store, one
 * extension registry, one React tree).
 */
export * from "@moh-sso/api";
export * from "@moh-sso/auth";
export * from "@moh-sso/config";
// Includes the extension runtime: @moh-sso/microfrontend re-exports
// @moh-sso/extensions, and re-exporting it from here too would bundle a copy.
export * from "@moh-sso/microfrontend";
export * from "@moh-sso/state";
export * from "@moh-sso/types";
export * from "@moh-sso/ui";
export * from "@moh-sso/utils";

// @moh-sso/ui and @moh-sso/utils both export these names, with different
// signatures. The ui versions also accept numeric (Unix) timestamps, so they win.
export { formatDateTime, formatRelativeTime } from "@moh-sso/ui";
