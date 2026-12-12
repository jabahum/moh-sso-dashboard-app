import { Content } from "@carbon/react";
import { Outlet, useLocation } from "react-router-dom";
import { useMemo, useRef } from "react";

import { useAuthorization } from "@moh-sso/auth";
import { HeaderPanelProvider, PublicFooter, useFocusTrap } from "@moh-sso/ui";

import { RouteBreadcrumbBar } from "@/app/navigation/RouteBreadcrumbBar";
import { ConnectedUserHeader } from "@/app/ui-containers";
import { useVersionInfo } from "@/app/version/useVersionInfo";

import { useShellNavigation } from "../useShellNavigation";
import { PanelRouteReset } from "../PanelRouteReset";
import { AppNavPanel, panelApps } from "./AppNavPanel";
import { AppRail } from "./AppRail";
import { buildRailApps, findActiveRailApp } from "./railApps";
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
  // Every application with pages is a folder in the panel, as in the previous
  // side navigation; the open one starts expanded.
  const folders = useMemo(
    () => panelApps([...rail.apps, ...rail.extensions, ...rail.more]),
    [rail],
  );
  // Opens the drawer that holds the rail and the panel on narrow screens. Wide
  // screens always show both: the rail has no collapsed state, and a preference
  // stored by the previous side navigation must not hide the panel for good.
  const navigation = useShellNavigation(USER_SIDENAV_STORAGE_KEY, true);
  const drawerOpen = navigation.compact && navigation.visible;
  const panelShown = folders.length > 0;
  const navigationRef = useRef<HTMLDivElement | null>(null);
  useFocusTrap({ active: drawerOpen, containerRef: navigationRef });
  const closeDrawer = navigation.compact ? () => navigation.setVisible(false) : undefined;
  const hrefPrefix = import.meta.env.BASE_URL;

  const layoutClassName = [
    "user-layout app-side-panel-layout",
    panelShown ? "user-layout--with-panel" : "",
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
            {panelShown ? (
              <AppNavPanel
                apps={folders}
                active={active}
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
