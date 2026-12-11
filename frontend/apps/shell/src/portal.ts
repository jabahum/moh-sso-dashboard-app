import defaultLogo from "./assets/logo.png";
import { APP_CONFIG } from "./config";
import { registeredMicrofrontends } from "./app/microfrontends/registry";

/**
 * The deployment's portal customisation, from portal-config.json. The frontend
 * container writes it into config.js as `portal`; see infra/portal/README.md.
 * Everything is optional: without it the portal looks and behaves as built.
 */
export type PortalBranding = {
  /** Product name in headers, the page title and the About page. */
  name?: string;
  /** Short prefix before the name in headers, e.g. "MOH". */
  prefix?: string;
  /** Logo URL, e.g. /portal-assets/logo.png. */
  logo?: string;
  /** Favicon URL, e.g. /portal-assets/favicon.png. */
  favicon?: string;
};

export type PortalRuntimeConfig = {
  branding?: PortalBranding;
  /** Per frontend module, keyed by package name; `enabled: false` removes it. */
  modules?: Record<string, { enabled?: boolean }>;
  /** Modules whose `extensions` export contributes to slots; unset keeps the built-in list. */
  extensionModules?: string[];
};

const portal: PortalRuntimeConfig = APP_CONFIG.portal ?? {};

export const BRAND = {
  name: portal.branding?.name || "Integrated Health Portal",
  prefix: portal.branding?.prefix ?? "MOH",
  logo: portal.branding?.logo || defaultLogo,
  favicon: portal.branding?.favicon,
};

/** The full product name, e.g. "MOH Integrated Health Portal". */
export const BRAND_FULL_NAME = [BRAND.prefix, BRAND.name].filter(Boolean).join(" ");

/** False only when portal-config.json turns the module off. */
export function isModuleEnabled(appName: string): boolean {
  return portal.modules?.[appName]?.enabled !== false;
}

/** False when the path belongs to a frontend module that is turned off. */
export function isPathEnabled(pathname: string): boolean {
  const owner = registeredMicrofrontends.find((route) =>
    [route.path, ...(route.paths ?? [])].some(
      (path) => pathname === path || pathname.startsWith(`${path}/`),
    ),
  );
  return !owner || isModuleEnabled(owner.appName);
}

/** The extension entry points to load: the configured modules, minus turned-off ones. */
export function extensionModuleSpecifiers(builtIn: readonly string[]): string[] {
  const specifiers = portal.extensionModules
    ? portal.extensionModules.map((name) => `${name}/extensions`)
    : [...builtIn];
  return specifiers.filter((specifier) => isModuleEnabled(specifier.replace(/\/extensions$/, "")));
}

/** Applies the page title and favicon. The rest of the branding is read where it renders. */
export function applyBranding(doc: Document = document) {
  if (portal.branding?.name) doc.title = BRAND.name;
  if (BRAND.favicon) {
    let link = doc.querySelector<HTMLLinkElement>('link[rel~="icon"]');
    if (!link) {
      link = doc.createElement("link");
      link.rel = "icon";
      doc.head.appendChild(link);
    }
    link.href = BRAND.favicon;
  }
}
