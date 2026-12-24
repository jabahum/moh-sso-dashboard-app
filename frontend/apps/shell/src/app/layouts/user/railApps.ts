import type { SystemAccess } from "@moh-sso/auth";
import type { SystemNavigationItem } from "@moh-sso/types";

import { compareAccessibleSystems, parseSystemNavigation } from "@/app/access/accessClients";

/** Hosted modules imported from a manifest open at this route prefix. */
export const EXTENSION_ROUTE_PREFIX = "/apps/extensions/";

/** Applications the rail shows before the rest move to "More apps". */
export const MAX_RAIL_APPS = 6;

/** Hosted extension applications the rail's extension section shows. */
export const MAX_RAIL_EXTENSIONS = 4;

export type RailLaunchMode = "internal" | "new_tab" | "same_tab";

/**
 * Where the rail shows a system, from the registry's rail placement setting.
 * "auto" decides from the system: hosted extensions in the extensions section,
 * portal applications with pages and launcher systems with the main applications.
 */
export type RailPlacement = "auto" | "main" | "extensions" | "more" | "hidden";

const RAIL_PLACEMENTS: readonly RailPlacement[] = ["auto", "main", "extensions", "more", "hidden"];

// Read loosely: the published @moh-sso/auth SystemAccess may predate the field.
export function railPlacementOf(system: SystemAccess): RailPlacement {
  const value = String((system as { railPlacement?: unknown }).railPlacement ?? "")
    .trim()
    .toLowerCase();
  return (RAIL_PLACEMENTS as readonly string[]).includes(value) ? (value as RailPlacement) : "auto";
}

export type RailApp = {
  id: string;
  /** Short label under the icon. */
  label: string;
  /** Full display name, for tooltips and the application panel. */
  name: string;
  icon: string;
  href: string;
  authenticatedLaunchUrl?: string;
  launchMode: RailLaunchMode;
  /** Pages for the application panel, already filtered by permission. */
  navigation: SystemNavigationItem[];
  /**
   * Whether the portal shows the application panel for it. Off ("Show in the side
   * navigation", or a manifest's `sideNavigation: false`), a hosted module keeps its
   * own navigation instead.
   */
  panel: boolean;
  /** Shown in the rail's extension section (manifest imports, or placed there). */
  extension: boolean;
  /** The registry's rail placement for the system. */
  placement: RailPlacement;
};

export type RailApps = {
  apps: RailApp[];
  extensions: RailApp[];
  /** Applications that did not fit in the rail; "More apps" lists them. */
  more: RailApp[];
};

// Display names written for the launcher are too long for a 5.5rem rail.
const SHORT_LABELS: Record<string, string> = {
  "data & statistics": "Data & Stats",
  "outbreak management": "Outbreaks",
  "health workforce portal": "Workforce",
  "partners portal": "Partners",
  "research & studies": "Research",
  "reference registers": "References",
  "case registers": "Cases",
};

export function railLabel(name: string): string {
  const trimmed = name.trim();
  const known = SHORT_LABELS[trimmed.toLocaleLowerCase()];
  if (known) return known;
  return trimmed.replace(/\s+(portal|management|system|application)$/i, "") || trimmed;
}

function normalizePath(path?: string): string {
  return (path ?? "").trim().split(/[?#]/)[0].replace(/\/+$/, "");
}

function isExternalUrl(url: string): boolean {
  return /^https?:\/\//i.test(url);
}

/**
 * Pages that no longer exist, dropped from navigation still stored with them: the
 * Report Browser's Dashboards, now Health BI's own rail item. Migration 000074
 * removes it from the registry; this covers a backend that has not run it yet.
 */
const REMOVED_PAGES = new Set(["/apps/dwh/dashboards", "/apps/dwh/reports"]);

function canSee(item: SystemNavigationItem, can?: (permission: string) => boolean): boolean {
  if (item.displayInSideNav === false) return false;
  if (REMOVED_PAGES.has(normalizePath(item.path))) return false;
  if (!can) return true;
  if (item.permission && !can(item.permission)) return false;
  if (item.requiredPermissions?.some((permission) => !can(permission))) return false;
  if (
    item.requiredAnyPermissions?.length &&
    !item.requiredAnyPermissions.some((permission) => can(permission))
  ) {
    return false;
  }
  return true;
}

function sortNavigation(items: SystemNavigationItem[]): SystemNavigationItem[] {
  return items
    .map((item, index) => ({ item, index }))
    .sort((a, b) => {
      const orderA = Number.isFinite(a.item.order) ? Number(a.item.order) : a.index;
      const orderB = Number.isFinite(b.item.order) ? Number(b.item.order) : b.index;
      return orderA - orderB || a.index - b.index;
    })
    .map(({ item }) => item);
}

/** Pages the user may open, in order; groups without any are dropped. */
export function filterRailNavigation(
  items: SystemNavigationItem[],
  can?: (permission: string) => boolean,
): SystemNavigationItem[] {
  return sortNavigation(items)
    .filter((item) => canSee(item, can))
    .map((item) => ({
      ...item,
      children: item.children ? filterRailNavigation(item.children, can) : undefined,
    }))
    .filter((item) => Boolean(normalizePath(item.path)) || Boolean(item.children?.length));
}

function launchModeOf(system: SystemAccess, href: string): RailLaunchMode {
  if (
    system.launchMode === "internal" ||
    system.launchMode === "new_tab" ||
    system.launchMode === "same_tab"
  ) {
    return system.launchMode;
  }
  return isExternalUrl(href) ? "new_tab" : "internal";
}

function isRailCandidate(
  system: SystemAccess,
  navigation: SystemNavigationItem[],
  placement: RailPlacement,
): boolean {
  const href = normalizePath(system.launchUrl);
  // The portal's own entry ("/" or the legacy "/portal") is the Home item.
  if (!system.clientId || !href || href === "/portal") return false;
  if (placement === "hidden") return false;
  // An explicit placement shows the system even where "auto" would not.
  if (placement !== "auto") return true;
  if (href.startsWith(EXTENSION_ROUTE_PREFIX)) return true;
  const external = system.systemType === "external" || isExternalUrl(href);
  if (external) return system.displayInLauncher ?? true;
  // Portal applications appear when they have pages for the panel.
  return (system.displayInSideNav ?? navigation.length > 0) && navigation.length > 0;
}

function toRailApp(
  system: SystemAccess,
  navigation: SystemNavigationItem[],
  placement: RailPlacement,
): RailApp {
  const href = (system.launchUrl ?? "").trim();
  const name = system.displayName || system.clientId;
  const hosted = normalizePath(href).startsWith(EXTENSION_ROUTE_PREFIX);
  return {
    id: system.clientId,
    label: railLabel(name),
    name,
    icon: system.icon ?? "",
    href,
    authenticatedLaunchUrl: system.authenticatedLaunchUrl,
    launchMode: launchModeOf(system, href),
    navigation,
    panel: system.displayInSideNav !== false,
    extension: placement === "extensions" || (hosted && placement !== "main"),
    placement,
  };
}

/**
 * The first `limit` apps for a rail section, in their registry order. Apps
 * placed there explicitly take the places before automatic ones.
 */
function fillSection(apps: RailApp[], limit: number): { shown: RailApp[]; rest: RailApp[] } {
  const explicit = apps.filter((app) => app.placement !== "auto");
  const chosen = new Set(
    [...explicit, ...apps.filter((app) => app.placement === "auto")].slice(0, limit),
  );
  return {
    shown: apps.filter((app) => chosen.has(app)),
    rest: apps.filter((app) => !chosen.has(app)),
  };
}

/**
 * The rail's applications from the registry systems the user may open: portal
 * applications with pages and external systems in registry order, then hosted
 * extensions (manifest imports) in a section of their own, so a newly imported
 * module appears without any shell change. A system's rail placement overrides
 * this: main or extensions puts it in that section (taking a place before
 * automatic apps), more lists it only under More apps, hidden leaves it out.
 */
/**
 * Health BI (the hosted module datawarehouse-report-browser) holds the rail place
 * directly above Data & Statistics, with the main applications, whatever the two
 * systems' sort orders. A rail placement set for Health BI overrides this.
 */
export const HEALTH_BI_CLIENT_ID = "datawarehouse-report-browser";
export const DATA_STATISTICS_CLIENT_ID = "data-statistics";

function placeHealthBi(apps: RailApp[]): RailApp[] {
  const healthBi = apps.find((app) => app.id === HEALTH_BI_CLIENT_ID && app.placement === "auto");
  const dataStatistics = apps.find((app) => app.id === DATA_STATISTICS_CLIENT_ID);
  if (!healthBi || !dataStatistics) return apps;
  const rest = apps.filter((app) => app !== healthBi);
  rest.splice(rest.indexOf(dataStatistics), 0, {
    ...healthBi,
    extension: dataStatistics.extension,
  });
  return rest;
}

export function buildRailApps(
  systems: SystemAccess[],
  can?: (permission: string) => boolean,
): RailApps {
  const seen = new Set<string>();
  const all: RailApp[] = [];
  for (const system of [...systems].sort(compareAccessibleSystems)) {
    const navigation = filterRailNavigation(parseSystemNavigation(system.navigation), can);
    const placement = railPlacementOf(system);
    if (!isRailCandidate(system, navigation, placement)) continue;
    const key = normalizePath(system.launchUrl);
    if (seen.has(key)) continue;
    seen.add(key);
    all.push(toRailApp(system, navigation, placement));
  }

  const listed = placeHealthBi(all).filter((app) => app.placement !== "more");
  const main = fillSection(
    listed.filter((app) => !app.extension),
    MAX_RAIL_APPS,
  );
  const extensions = fillSection(
    listed.filter((app) => app.extension),
    MAX_RAIL_EXTENSIONS,
  );
  return {
    apps: main.shown,
    extensions: extensions.shown,
    more: [...main.rest, ...extensions.rest, ...all.filter((app) => app.placement === "more")],
  };
}

function matchLength(pathname: string, path?: string): number {
  const target = normalizePath(path);
  if (!target || isExternalUrl(target)) return 0;
  return pathname === target || pathname.startsWith(`${target}/`) ? target.length : 0;
}

function bestNavigationMatch(pathname: string, items: SystemNavigationItem[]): number {
  return items.reduce(
    (best, item) =>
      Math.max(
        best,
        matchLength(pathname, item.path),
        bestNavigationMatch(pathname, item.children ?? []),
      ),
    0,
  );
}

/** The application that owns the current page: the longest matching page or launch path. */
export function findActiveRailApp(apps: RailApp[], pathname: string): RailApp | undefined {
  const current = normalizePath(pathname) || "/";
  let active: RailApp | undefined;
  let longest = 0;
  for (const app of apps) {
    const length = Math.max(
      matchLength(current, app.href),
      bestNavigationMatch(current, app.navigation),
    );
    if (length > longest) {
      longest = length;
      active = app;
    }
  }
  return active;
}

/** Whether a page link is the current page or one of its sub-pages. */
export function isActiveRailPath(pathname: string, path?: string): boolean {
  return matchLength(normalizePath(pathname) || "/", path) > 0;
}
