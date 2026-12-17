import { Content } from "@carbon/react";
import { Outlet, useLocation } from "react-router-dom";
import { useEffect, useMemo, useRef } from "react";

import { useAuthorization } from "@moh-sso/auth";
import { HeaderPanelProvider, PublicFooter, useFocusTrap } from "@moh-sso/ui";

import { RouteBreadcrumbBar } from "@/app/navigation/RouteBreadcrumbBar";
import { ConnectedUserHeader } from "@/app/ui-containers";
import { useVersionInfo } from "@/app/version/useVersionInfo";

import { useModuleNavigation } from "@/app/microfrontends/moduleNavigation";

import { useShellNavigation } from "../useShellNavigation";
import { PanelRouteReset } from "../PanelRouteReset";
import { AppNavPanel, hasPanelPages } from "./AppNavPanel";
import { AppRail } from "./AppRail";
import { buildRailApps, findActiveRailApp } from "./railApps";
import { rememberApp } from "./useOpenRailApp";
import "./user-layout.scss";

const USER_SIDENAV_STORAGE_KEY = "moh.userLayout.sideNavVisible";

export default function UserLayout() {
  const { accessibleSystems, can } = useAuthorization();
  const { pathname } = useLocation();
  const versionInfo = useVersionInfo();
  const rail = useMemo(
    () => buildRailApps(accessibleSystems, (permission) => can(permission as never)),
    [accessibleSystems, can],
  );
  const active = useMemo(
    () => findActiveRailApp([...rail.apps, ...rail.extensions, ...rail.more], pathname),
    [rail, pathname],
  );
  // Opening an application by link or bookmark counts as using it, for Home's "Recently used".
  const activeId = active?.id;
  useEffect(() => {
    if (activeId) rememberApp(activeId);
  }, [activeId]);
  // The open application stays reachable in the rail even when it is under More apps.
  const shownRail = useMemo(
    () =>
      active && rail.more.includes(active)
        ? active.extension
          ? { ...rail, extensions: [...rail.extensions, active] }
          : { ...rail, apps: [...rail.apps, active] }
        : rail,
    [rail, active],
  );
  // The panel lists the open application's pages; other applications stay in the
  // rail. Home and other pages that belong to no application show the rail alone.
  // A hosted module can replace its manifest pages with a menu for the signed-in person.
  const moduleMenus = useModuleNavigation();
  const panelApp = useMemo(() => {
    if (!active) return undefined;
    const menu = moduleMenus.get(active.id);
    const app = menu ? { ...active, navigation: menu } : active;
    return hasPanelPages(app) ? app : undefined;
  }, [active, moduleMenus]);
  // Opens the drawer that holds the rail and the panel on narrow screens. Wide
  // screens always show both: the rail has no collapsed state, and a preference
  // stored by the previous side navigation must not hide the panel for good.
  const navigation = useShellNavigation(USER_SIDENAV_STORAGE_KEY, true);
  const drawerOpen = navigation.compact && navigation.visible;
  const navigationRef = useRef<HTMLDivElement | null>(null);
  useFocusTrap({ active: drawerOpen, containerRef: navigationRef });
  const closeDrawer = navigation.compact ? () => navigation.setVisible(false) : undefined;
  const hrefPrefix = import.meta.env.BASE_URL;

  const layoutClassName = [
    "user-layout app-side-panel-layout",
    panelApp ? "user-layout--with-panel" : "",
    navigation.compact ? "user-layout--compact" : "",
    drawerOpen ? "user-layout--drawer-open" : "",
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <div className={layoutClassName}>
      <HeaderPanelProvider>
        <PanelRouteReset />
        <ConnectedUserHeader
          navigationExpanded={drawerOpen}
          onGlobalAction={closeDrawer}
          onToggleNavigation={navigation.compact ? navigation.toggle : undefined}
        />

        <div className="user-layout__body app-side-panel-content">
          <div
            ref={navigationRef}
            id="user-sidenav"
            className="user-layout__navigation"
            aria-hidden={navigation.compact && !drawerOpen ? true : undefined}
            inert={navigation.compact && !drawerOpen ? true : undefined}
          >
            <AppRail
              rail={shownRail}
              active={active}
              pathname={pathname}
              hrefPrefix={hrefPrefix}
              onNavigate={closeDrawer}
            />
            {panelApp ? (
              <AppNavPanel
                key={panelApp.id}
                app={panelApp}
                pathname={pathname}
                hrefPrefix={hrefPrefix}
                onNavigate={closeDrawer}
              />
            ) : null}
          </div>

          {drawerOpen ? (
            <button
              type="button"
              className="user-layout__sidenav-backdrop"
              aria-label="Close navigation"
              onClick={() => navigation.setVisible(false)}
            />
          ) : null}

          <div className="user-layout__content-shell">
            <RouteBreadcrumbBar />

            <Content id="main-content" className="user-layout__content">
              <Outlet />
            </Content>

            <PublicFooter
              frontendVersion={versionInfo.frontend.version}
              backendVersion={versionInfo.backend?.version}
              backendUnavailable={!versionInfo.isLoading && !versionInfo.backend}
            />
          </div>
        </div>
      </HeaderPanelProvider>
    </div>
  );
}
