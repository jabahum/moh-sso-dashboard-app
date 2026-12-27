// A hosted module adds its stylesheets to <head> once, when its code loads, and
// never removes them. Left on after the module closes, an unscoped rule in them
// (such as `.page-header { background: … }`) restyles the portal's own pages.
// The shell therefore turns a module's stylesheets off while the module is
// closed and back on when it opens again.

type StylesheetLink = { href: string; disabled: boolean };
type StylesheetDocument = {
  querySelectorAll(selector: string): ArrayLike<StylesheetLink>;
};

// The folder a file URL sits in, or a folder URL itself (asFolder).
function folderOf(raw: string, base: string, asFolder: boolean): string | null {
  try {
    const url = new URL(raw, base);
    if (url.protocol !== "http:" && url.protocol !== "https:") return null;
    url.search = "";
    url.hash = "";
    if (asFolder && !url.pathname.endsWith("/")) url.pathname += "/";
    const folder = new URL(".", url);
    // A module served from a site's root would match every stylesheet there,
    // the portal's own included.
    return folder.pathname === "/" ? null : folder.href;
  } catch {
    return null;
  }
}

/**
 * The folders a module's stylesheets come from: the folder of its entry file
 * and its assetsBaseUrl, if set. A folder at a site's root is left out.
 */
export function moduleStylesheetFolders(
  entryUrl: string | undefined,
  assetsBaseUrl: unknown,
  pageUrl: string,
): string[] {
  const folders = new Set<string>();
  if (entryUrl) {
    const folder = folderOf(entryUrl, pageUrl, false);
    if (folder) folders.add(folder);
  }
  if (typeof assetsBaseUrl === "string" && assetsBaseUrl.trim()) {
    const folder = folderOf(assetsBaseUrl.trim(), pageUrl, true);
    if (folder) folders.add(folder);
  }
  return [...folders];
}

/** Turns on or off every stylesheet link in the document that comes from one of the folders. */
export function setModuleStylesheetsEnabled(
  folders: readonly string[],
  enabled: boolean,
  doc: StylesheetDocument = document,
): void {
  if (folders.length === 0) return;
  const links = doc.querySelectorAll('link[rel~="stylesheet"]');
  for (let i = 0; i < links.length; i += 1) {
    const link = links[i];
    if (folders.some((folder) => link.href.startsWith(folder))) link.disabled = !enabled;
  }
}
