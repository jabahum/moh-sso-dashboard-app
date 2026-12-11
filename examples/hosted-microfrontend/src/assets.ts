/**
 * URL of a file published next to this module (from public/ or the build).
 * Resolve against import.meta.url, never against the page: the page is the
 * portal, on another host. Keep `path` a variable or a plain call argument so
 * Vite leaves the expression for the browser to resolve.
 */
export function assetUrl(path: string): string {
  return new URL(path, import.meta.url).href;
}
