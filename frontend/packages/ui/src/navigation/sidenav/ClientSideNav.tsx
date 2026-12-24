import { useMemo, useRef, type ComponentType } from "react";
import { SideNav, SideNavItems, SideNavLink, SideNavMenu } from "@carbon/react";
import {
  ChartLineData,
  ChevronLeft,
  ChevronRight,
  Document,
  Folder,
  FolderOpen,
  IbmJrs,
  Settings,
  Task,
  User,
  WarningAlt,
} from "@carbon/react/icons";

import type { Client, SystemNavigationItem } from "@moh-sso/types";
import { useFocusTrap } from "../../accessibility";

import "./client-side-nav.scss";

type SideNavItem = SystemNavigationItem;

function PortalFolderIcon() {
  return (
    <>
      <Folder size={20} className="moh-portal-folder-icon--closed" aria-hidden="true" />
      <FolderOpen size={20} className="moh-portal-folder-icon--open" aria-hidden="true" />
    </>
  );
}

function PortalPageIcon() {
  return <Document size={16} aria-hidden="true" />;
}

/* --------------------------------
 * Helpers
 * -------------------------------- */

function normalizePath(path?: string): string {
  if (!path) {
    return "";
  }

  const trimmed = path.trim();

  if (!trimmed) {
    return "";
  }

  return trimmed.startsWith("/") ? trimmed : `/${trimmed}`;
}

function isActivePath(currentPath: string, itemPath?: string): boolean {
  const normalizedItemPath = normalizePath(itemPath);

  if (!normalizedItemPath) {
    return false;
  }

  if (currentPath === normalizedItemPath) {
    return true;
  }

  const currentWithoutQuery = currentPath.split("?")[0];
  const itemWithoutQuery = normalizedItemPath.split("?")[0];

  if (normalizedItemPath.includes("?")) {
    return currentPath === normalizedItemPath;
  }

  return (
    currentWithoutQuery === itemWithoutQuery ||
    currentWithoutQuery.startsWith(`${itemWithoutQuery}/`)
  );
}

function sortItems(items: SideNavItem[]): SideNavItem[] {
  return [...items].sort((a, b) => {
    const aHasOrder = typeof a.order === "number";
    const bHasOrder = typeof b.order === "number";
    const aOrder = aHasOrder ? a.order! : Number.MAX_SAFE_INTEGER;
    const bOrder = bHasOrder ? b.order! : Number.MAX_SAFE_INTEGER;

    if (aOrder !== bOrder) {
      return aOrder - bOrder;
    }

    if (!aHasOrder && !bHasOrder) {
      return 0;
    }

    return a.label.localeCompare(b.label);
  });
}

function getClientOrder(client: Client): number {
  const order = Number(client.attributes?.["ui.order"]);

  return Number.isFinite(order) ? order : Number.MAX_SAFE_INTEGER;
}

function isValidSideNavItem(value: unknown): value is SideNavItem {
  if (!value || typeof value !== "object") {
    return false;
  }

  const item = value as Partial<SideNavItem>;

  return typeof item.id === "string" && typeof item.label === "string";
}

const REMOVED_DASHBOARD_PATHS = new Set(["/apps/dwh", "/apps/dwh/reports", "/apps/dwh/dashboards"]);

function normalizeLegacySideNavItems(items: SideNavItem[]): SideNavItem[] {
  const normalizedItems = items
    .filter(
      (item) => item.id !== "data-exports" && normalizePath(item.path) !== "/apps/dwh/exports",
    )
    // Dashboards (and its older /apps/dwh and /apps/dwh/reports paths) is Health BI's
    // hosted module now, with its own launcher entry.
    .filter((item) => !REMOVED_DASHBOARD_PATHS.has(normalizePath(item.path)))
    .map((item) => {
      const children = item.children ? normalizeLegacySideNavItems(item.children) : undefined;
      const itemPath = normalizePath(item.path);

      if (itemPath === "/apps/dwh/filesvr") {
        return {
          ...item,
          id: item.id === "file-svr" ? "documents" : item.id,
          label: item.label === "File Upload" ? "Documents" : item.label,
          path: "/apps/dwh/documents",
          children,
        };
      }

      if (
        itemPath === "/apps/dwh/issue-tracker?view=dashboard" ||
        item.id === "issue-dashboard" ||
        item.id === "issue-summary"
      ) {
        return {
          ...item,
          id: "issue-summary",
          label: "Issue Summary",
          path: "/apps/dwh/issue-tracker/dashboard",
        };
      }

      if (itemPath === "/apps/dwh/issue-tracker?view=issues" || item.id === "registered-issues") {
        return {
          ...item,
          id: "registered-issues",
          label: item.label || "Registered Issues",
          path: "/apps/dwh/issue-tracker/issues",
        };
      }

      if (
        itemPath === "/apps/dwh/issue-tracker" ||
        item.id === "issue-tracker" ||
        item.id === "issue-tracking"
      ) {
        return {
          ...item,
          id: "issue-tracking",
          label: "Issue Tracking",
          path: undefined,
          children:
            children && children.length > 0
              ? children
              : [
                  {
                    id: "issue-summary",
                    label: "Issue Summary",
                    path: "/apps/dwh/issue-tracker/dashboard",
                    permission: item.permission ?? "issue_tracker:read",
                  },
                  {
                    id: "registered-issues",
                    label: "Registered Issues",
                    path: "/apps/dwh/issue-tracker/issues",
                    permission: item.permission ?? "issue_tracker:read",
                  },
                ],
        };
      }

      return {
        ...item,
        children,
      };
    });

  const seen = new Set<string>();

  return normalizedItems.filter((item) => {
    const key = normalizePath(item.path) || item.id;

    if (seen.has(key)) {
      return false;
    }

    seen.add(key);
    return true;
  });
}

function parseSideNav(client: Client): SideNavItem[] {
  const rawSideNav = client.attributes?.["ui.sidenav"];

  if (!rawSideNav) {
    return [];
  }

  try {
    const parsed = JSON.parse(rawSideNav);

    if (!Array.isArray(parsed)) {
      return [];
    }

    return normalizeLegacySideNavItems(parsed.filter(isValidSideNavItem));
  } catch {
    return [];
  }
}

function isPlatformSideNavClient(client: Client): boolean {
  const systemType = client.attributes?.["ui.systemType"];
  const displayInSideNav = client.attributes?.["ui.displayInSideNav"];
  const navigation = parseSideNav(client);

  if (systemType === "external") {
    return false;
  }

  if (displayInSideNav === "true") {
    return navigation.length > 0;
  }

  if (displayInSideNav === "false") {
    return false;
  }

  return navigation.length > 0;
}

function hasActiveChild(item: SideNavItem, currentPath: string): boolean {
  if (isActivePath(currentPath, item.path)) {
    return true;
  }

  return item.children?.some((child) => hasActiveChild(child, currentPath)) ?? false;
}

function filterByPermission(
  items: SideNavItem[],
  hasPermission?: (permission: string) => boolean,
): SideNavItem[] {
  return items
    .filter((item) => {
      if (item.displayInSideNav === false) {
        return false;
      }

      if (!item.permission) {
        return true;
      }

      return hasPermission?.(item.permission) ?? true;
    })
    .filter((item) => {
      if (!hasPermission) {
        return true;
      }

      if (item.requiredPermissions?.some((permission) => !hasPermission(permission))) {
        return false;
      }

      if (
        item.requiredAnyPermissions?.length &&
        !item.requiredAnyPermissions.some((permission) => hasPermission(permission))
      ) {
        return false;
      }

      return true;
    })
    .map((item) => ({
      ...item,
      children: item.children ? filterByPermission(item.children, hasPermission) : undefined,
    }))
    .filter((item) => {
      const hasChildren = item.children && item.children.length > 0;
      const hasPath = Boolean(normalizePath(item.path));

      return hasPath || hasChildren;
    });
}

function getClientLabel(client: Client): string {
  return client.name || client.clientId || "Application";
}

type RailItem = { item: SideNavItem; trail: string[] };

// The input has already passed the same permission filtering as the tree.
// Include nested destinations without depending on an expanded folder.
function collectRailItems(items: SideNavItem[], trail: string[] = []): RailItem[] {
  return sortItems(items).flatMap((item) => {
    const nextTrail = [...trail, item.label];
    return [
      ...(normalizePath(item.path) ? [{ item, trail: nextTrail }] : []),
      ...collectRailItems(item.children ?? [], nextTrail),
    ];
  });
}

const railIcons: Record<string, ComponentType<{ size?: number | string }>> = {
  dashboard: ChartLineData,
  dashboards: ChartLineData,
  chart: ChartLineData,
  "data-visualizer": ChartLineData,
  action: Task,
  tracker: Task,
  "data-validation": Task,
  "issue-summary": Task,
  "registered-issues": Task,
  reporting: IbmJrs,
  "report-scheduler": IbmJrs,
  "warning-alt": WarningAlt,
  surveillance: WarningAlt,
  settings: Settings,
  user: User,
  profile: User,
};

/* --------------------------------
 * Recursive item
 * -------------------------------- */

type RenderSideNavItemProps = {
  item: SideNavItem;
  currentPath: string;
  onNavigate: (path: string) => void;
  hrefPrefix?: string;
};

function RenderSideNavItem({
  item,
  currentPath,
  onNavigate,
  hrefPrefix = "",
}: RenderSideNavItemProps) {
  const children = sortItems(item.children ?? []);
  const hasChildren = children.length > 0;
  const itemPath = normalizePath(item.path);
  const active = isActivePath(currentPath, itemPath);
  const childActive = hasActiveChild(item, currentPath);

  if (hasChildren) {
    return (
      <SideNavMenu
        key={item.id}
        className="moh-portal-nav-folder"
        renderIcon={PortalFolderIcon}
        title={item.label}
        defaultExpanded={childActive}
        isActive={childActive}
      >
        {children.map((child) => (
          <RenderSideNavItem
            key={child.id}
            item={child}
            currentPath={currentPath}
            onNavigate={onNavigate}
            hrefPrefix={hrefPrefix}
          />
        ))}
      </SideNavMenu>
    );
  }

  if (!itemPath) {
    return null;
  }

  return (
    <SideNavLink
      key={item.id}
      className="moh-portal-nav-page"
      renderIcon={PortalPageIcon}
      isActive={active}
      aria-current={active ? "page" : undefined}
      href={`${hrefPrefix.replace(/\/$/, "")}${itemPath}`}
      onClick={(event) => {
        if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        event.preventDefault();
        onNavigate(itemPath);
      }}
    >
      {item.label}
    </SideNavLink>
  );
}

/* --------------------------------
 * Component
 * -------------------------------- */

type ClientSideNavProps = {
  clients?: Client[];
  activeClient?: Client | null;
  currentPath: string;
  onNavigate: (path: string) => void;
  hrefPrefix?: string;
  hasPermission?: (permission: string) => boolean;
  visible?: boolean;
  /** Retain page icons when hidden on desktop. Mobile drawers leave this false. */
  collapsed?: boolean;
  onToggleVisibility?: () => void;
};

export function ClientSideNav({
  clients = [],
  activeClient,
  currentPath,
  onNavigate,
  hasPermission,
  visible = true,
  collapsed = false,
  onToggleVisibility,
  hrefPrefix = "",
}: ClientSideNavProps) {
  const showRail = collapsed && !visible;
  const hidden = !visible && !showRail;
  const navRef = useRef<HTMLElement | null>(null);
  const closeButtonRef = useRef<HTMLButtonElement | null>(null);
  const shouldTrapFocus =
    visible && typeof window !== "undefined" && window.matchMedia("(max-width: 1056px)").matches;

  const navClients = useMemo(() => {
    return clients
      .filter(isPlatformSideNavClient)
      .map((client) => {
        const items = filterByPermission(parseSideNav(client), hasPermission);

        return {
          client,
          items: sortItems(items),
        };
      })
      .filter(({ items }) => items.length > 0)
      .sort((a, b) => {
        const orderDiff = getClientOrder(a.client) - getClientOrder(b.client);

        if (orderDiff !== 0) {
          return orderDiff;
        }

        return getClientLabel(a.client).localeCompare(getClientLabel(b.client));
      });
  }, [clients, hasPermission]);

  const railItems = useMemo(() => {
    const seen = new Set<string>();
    return navClients.flatMap(({ client, items }) =>
      collectRailItems(items, [getClientLabel(client)]).filter(({ item }) => {
        const path = normalizePath(item.path);
        if (seen.has(path)) return false;
        seen.add(path);
        return true;
      }),
    );
  }, [navClients]);

  useFocusTrap({
    active: shouldTrapFocus,
    containerRef: navRef,
    initialFocusRef: closeButtonRef,
  });

  if (navClients.length === 0) {
    return null;
  }

  const handleNavigate = (path: string) => {
    if (currentPath === path) {
      return;
    }

    onNavigate(path);
  };

  return (
    <>
      {hidden && onToggleVisibility ? (
        <button
          type="button"
          className="moh-client-sidenav__toggle moh-client-sidenav__toggle--rail"
          aria-label="Expand navigation"
          title="Expand navigation"
          aria-controls="user-sidenav"
          aria-expanded={false}
          onClick={onToggleVisibility}
        >
          <ChevronRight size={20} aria-hidden="true" />
        </button>
      ) : null}

      <SideNav
        ref={navRef}
        id="user-sidenav"
        isFixedNav
        expanded
        aria-hidden={hidden}
        inert={hidden}
        aria-label="Application navigation"
        className={`moh-client-sidenav${showRail ? " moh-client-sidenav--collapsed" : ""}`}
      >
        <SideNavItems>
          <div className="moh-client-sidenav__tree" hidden={showRail}>
            <div className="moh-client-sidenav__header">
              <div className="moh-client-sidenav__heading">
                <span className="moh-client-sidenav__kicker">Applications</span>
                <span className="moh-client-sidenav__title">Workspace</span>
              </div>
            </div>

            {navClients.map(({ client, items }) => {
              const clientActive =
                client.clientId === activeClient?.clientId ||
                items.some((item) => hasActiveChild(item, currentPath));

              return (
                <SideNavMenu
                  key={client.clientId}
                  className="moh-portal-nav-folder"
                  renderIcon={PortalFolderIcon}
                  title={getClientLabel(client)}
                  defaultExpanded={clientActive}
                  isActive={clientActive}
                >
                  {items.map((item) => (
                    <RenderSideNavItem
                      key={item.id}
                      item={item}
                      currentPath={currentPath}
                      onNavigate={handleNavigate}
                      hrefPrefix={hrefPrefix}
                    />
                  ))}
                </SideNavMenu>
              );
            })}
          </div>
          {showRail
            ? railItems.map(({ item, trail }) => {
                const path = normalizePath(item.path);
                const active = isActivePath(currentPath, path);
                const Icon =
                  railIcons[item.icon?.toLowerCase() ?? ""] ?? railIcons[item.id] ?? Document;
                return (
                  <SideNavLink
                    key={path}
                    className="moh-client-sidenav__rail-link"
                    renderIcon={Icon}
                    aria-label={item.label}
                    title={trail.join(" › ")}
                    isActive={active}
                    aria-current={active ? "page" : undefined}
                    href={`${hrefPrefix.replace(/\/$/, "")}${path}`}
                    onClick={(event) => {
                      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
                      event.preventDefault();
                      handleNavigate(path);
                    }}
                  >
                    {item.label}
                  </SideNavLink>
                );
              })
            : null}
        </SideNavItems>
        <div className="moh-client-sidenav__footer">
          {onToggleVisibility ? (
            <button
              ref={closeButtonRef}
              type="button"
              className="moh-client-sidenav__toggle"
              aria-label={showRail ? "Expand navigation" : "Collapse navigation"}
              title={showRail ? "Expand navigation" : "Collapse navigation"}
              aria-controls="user-sidenav"
              aria-expanded={visible}
              onClick={onToggleVisibility}
            >
              {showRail ? (
                <ChevronRight size={20} aria-hidden="true" />
              ) : (
                <ChevronLeft size={20} aria-hidden="true" />
              )}
            </button>
          ) : null}
        </div>
      </SideNav>
    </>
  );
}

export function hasVisibleClientSideNav(
  clients: Client[],
  hasPermission?: (permission: string) => boolean,
): boolean {
  return clients.some((client) => {
    if (!isPlatformSideNavClient(client)) {
      return false;
    }
    return filterByPermission(parseSideNav(client), hasPermission).length > 0;
  });
}
