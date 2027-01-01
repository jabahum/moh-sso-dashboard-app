import { useMemo, useRef } from "react";
import type { ComponentType } from "react";
import {
  Content,
  Header,
  HeaderGlobalAction,
  HeaderGlobalBar,
  HeaderName,
  HeaderMenuButton,
  SkipToContent,
  SideNav,
  SideNavItems,
  SideNavLink,
} from "@carbon/react";
import {
  Activity,
  Api,
  Application,
  Bullhorn,
  Dashboard,
  Email,
  Logout,
  ChevronLeft,
  ChevronRight,
  Notification,
  UserAvatarFilled,
  UserMultiple,
  UserRole,
} from "@carbon/react/icons";
import { useSelector } from "react-redux";
import { Outlet, useLocation, useNavigate } from "react-router-dom";

import { HeaderPanelProvider, PublicFooter, useHeaderPanel, useFocusTrap } from "@moh-sso/ui";

import { API } from "@moh-sso/config";
import { PERMISSIONS, selectUser, useAuthorization } from "@moh-sso/auth";
import type { Permission } from "@moh-sso/auth";

import { ConnectedAccountPanel } from "@/app/ui-containers/ConnectedAccountPanel";
import { ConnectedAppMenu } from "@/app/ui-containers/ConnectedAppMenu";
import { useShellNavigation } from "../useShellNavigation";
import { RouteBreadcrumbBar } from "@/app/navigation/RouteBreadcrumbBar";
import { useVersionInfo } from "@/app/version/useVersionInfo";
import { HealthContextSelector } from "@/app/ui-containers/HealthContextSelector";
import { ConnectedNotificationsAction } from "@/app/ui-containers/ConnectedNotificationsAction";
import { HeaderExtensionActions } from "@/app/extensions/HeaderExtensionActions";

import { PanelRouteReset } from "../PanelRouteReset";
import "./admin-layout.scss";

import { BRAND, BRAND_FULL_NAME, isPathEnabled } from "../../../portal";

type CarbonIconComponent = ComponentType<{
  size?: number | string;
  className?: string;
  "aria-label"?: string;
}>;

type AdminNavItem = {
  id: string;
  label: string;
  path: string;
  icon: CarbonIconComponent;
  group: "main" | "identity" | "communications" | "governance";
  exact?: boolean;
  requiredPermission?: Permission;
  requiredAnyPermissions?: Permission[];
};

const ADMIN_NAV_ITEMS: AdminNavItem[] = [
  {
    id: "home",
    label: "Home",
    path: "/admin",
    icon: Dashboard,
    group: "main",
    exact: true,
    requiredPermission: PERMISSIONS.portalAccess,
  },
  {
    id: "users",
    label: "Users",
    path: "/admin/users",
    icon: UserMultiple,
    group: "identity",
    requiredPermission: PERMISSIONS.usersRead,
  },
  {
    id: "clients",
    label: "Clients",
    path: "/admin/clients",
    icon: Api,
    group: "identity",
    requiredPermission: PERMISSIONS.clientsRead,
  },
  {
    id: "systems",
    label: "Systems",
    path: "/admin/systems",
    icon: Application,
    group: "identity",
    // The page lists the registry, which needs rbac:read; systems:read only
    // lets a user see the applications they can open.
    requiredPermission: PERMISSIONS.rbacRead,
  },
  {
    id: "announcements",
    label: "Announcements",
    path: "/admin/announcements",
    icon: Bullhorn,
    group: "communications",
    requiredPermission: PERMISSIONS.announcementsRead,
  },
  {
    id: "emails",
    label: "Emails",
    path: "/admin/emails",
    icon: Email,
    group: "communications",
    // The same permission as the Emails route.
    requiredPermission: PERMISSIONS.emailRead,
  },
  {
    id: "notifications",
    label: "Notifications",
    path: "/admin/notifications",
    icon: Notification,
    group: "communications",
    requiredPermission: PERMISSIONS.notificationsRead,
  },
  {
    id: "audit-logs",
    label: "Audits",
    path: "/admin/audit-logs",
    icon: Activity,
    group: "governance",
    requiredPermission: PERMISSIONS.auditRead,
  },
  {
    id: "rbac",
    label: "RBAC",
    path: "/admin/rbac",
    icon: UserRole,
    group: "governance",
    requiredAnyPermissions: [PERMISSIONS.rbacRead, PERMISSIONS.rbacRolesWrite],
  },
];

const ADMIN_NAV_GROUPS: Array<{
  id: AdminNavItem["group"];
  label: string;
}> = [
  { id: "main", label: "Overview" },
  { id: "identity", label: "Access" },
  { id: "communications", label: "Messaging" },
  { id: "governance", label: "Governance" },
];

const ADMIN_SIDENAV_STORAGE_KEY = "moh.adminLayout.sideNavVisible";

function isActiveRoute(pathname: string, item: AdminNavItem): boolean {
  if (item.exact) {
    return pathname === item.path || pathname === "portal/admin/home";
  }

  return pathname === item.path || pathname.startsWith(`${item.path}/`);
}

function HeaderActions() {
  const user = useSelector(selectUser);
  const { openPanel } = useHeaderPanel();

  const handleLogout = () => {
    window.location.replace(API.auth.logout());
  };

  // Keep this order in sync with UserHeader (packages/ui/src/shell/UserHeader.component.tsx):
  // module actions, context selector, notifications, app switcher, account, logout.
  return (
    <>
      <HeaderExtensionActions />
      <HealthContextSelector />
      <ConnectedNotificationsAction />
      <ConnectedAppMenu />

      <HeaderGlobalAction
        aria-label={`Signed in as ${user?.username ?? "user"}`}
        tooltipAlignment="end"
        onClick={() =>
          openPanel({
            title: "Your account",
            size: "md",
            maximizable: false,
            content: <ConnectedAccountPanel />,
          })
        }
      >
        <UserAvatarFilled size={20} />
      </HeaderGlobalAction>

      <HeaderGlobalAction
        className="moh-header-logout"
        aria-label="Logout"
        tooltipAlignment="end"
        onClick={handleLogout}
      >
        <Logout size={20} />
      </HeaderGlobalAction>
    </>
  );
}

type AdminSideNavProps = {
  visible: boolean;
  compact: boolean;
  onToggleVisibility: () => void;
  onNavigate?: () => void;
};

function AdminSideNav({ visible, compact, onToggleVisibility, onNavigate }: AdminSideNavProps) {
  const navigate = useNavigate();
  const location = useLocation();
  const { can, canAny } = useAuthorization();
  const navRef = useRef<HTMLElement | null>(null);
  const closeButtonRef = useRef<HTMLButtonElement | null>(null);
  const shouldTrapFocus = visible && compact;
  const hidden = !visible && compact;
  const collapsed = !visible && !compact;

  const navItems = useMemo(
    () =>
      ADMIN_NAV_ITEMS.filter(
        (item) =>
          isPathEnabled(item.path) &&
          (!item.requiredPermission || can(item.requiredPermission)) &&
          (!item.requiredAnyPermissions || canAny(item.requiredAnyPermissions)),
      ),
    [can, canAny],
  );

  useFocusTrap({
    active: shouldTrapFocus,
    containerRef: navRef,
    initialFocusRef: closeButtonRef,
  });

  return (
    <>
      {hidden ? (
        <button
          type="button"
          className="admin-layout__sidenav-toggle admin-layout__sidenav-toggle--rail"
          aria-label="Expand navigation"
          title="Expand navigation"
          aria-controls="admin-sidenav"
          aria-expanded={false}
          onClick={onToggleVisibility}
        >
          <ChevronRight size={20} aria-hidden="true" />
        </button>
      ) : null}

      <SideNav
        ref={navRef}
        id="admin-sidenav"
        isFixedNav
        expanded
        aria-hidden={hidden}
        inert={hidden}
        aria-label="Admin navigation"
        className={`admin-layout__sidenav${hidden ? " admin-layout__sidenav--hidden" : ""}${collapsed ? " admin-layout__sidenav--collapsed" : ""}`}
      >
        <SideNavItems>
          <div className="admin-layout__sidenav-header">
            <div className="admin-layout__sidenav-heading">
              <span className="admin-layout__sidenav-kicker">Administration</span>
              <span className="admin-layout__sidenav-title">Portal Console</span>
            </div>
          </div>

          {ADMIN_NAV_GROUPS.map((group) => {
            const groupItems = navItems.filter((item) => item.group === group.id);

            if (groupItems.length === 0) {
              return null;
            }

            return (
              <div key={group.id} className="admin-layout__sidenav-group">
                <div className="admin-layout__sidenav-group-label">{group.label}</div>

                {groupItems.map((item) => {
                  const active = isActiveRoute(location.pathname, item);

                  return (
                    <SideNavLink
                      key={item.id}
                      isActive={active}
                      aria-label={item.label}
                      title={collapsed ? item.label : undefined}
                      aria-current={active ? "page" : undefined}
                      renderIcon={item.icon}
                      href={`${import.meta.env.BASE_URL.replace(/\/$/, "")}${item.path}`}
                      onClick={(event) => {
                        if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)
                          return;
                        event.preventDefault();
                        if (location.pathname !== item.path) {
                          navigate(item.path);
                        }
                        onNavigate?.();
                      }}
                    >
                      {item.label}
                    </SideNavLink>
                  );
                })}
              </div>
            );
          })}
        </SideNavItems>
        <div className="admin-layout__sidenav-footer">
          <button
            ref={closeButtonRef}
            type="button"
            className="admin-layout__sidenav-toggle"
            aria-label={collapsed ? "Expand navigation" : "Collapse navigation"}
            title={collapsed ? "Expand navigation" : "Collapse navigation"}
            aria-controls="admin-sidenav"
            aria-expanded={visible}
            onClick={onToggleVisibility}
          >
            {collapsed ? (
              <ChevronRight size={20} aria-hidden="true" />
            ) : (
              <ChevronLeft size={20} aria-hidden="true" />
            )}
          </button>
        </div>
      </SideNav>
    </>
  );
}

export default function AdminLayout() {
  const navigate = useNavigate();
  const navigation = useShellNavigation(ADMIN_SIDENAV_STORAGE_KEY);
  const isSideNavVisible = navigation.visible;
  const versionInfo = useVersionInfo();

  return (
    <div
      className={`admin-layout app-side-panel-layout${isSideNavVisible ? "" : " admin-layout--sidenav-hidden"}`}
    >
      <HeaderPanelProvider>
        <PanelRouteReset />
        <Header aria-label={BRAND_FULL_NAME} className="admin-layout__header">
          <SkipToContent />
          <HeaderMenuButton
            isCollapsible
            aria-label={isSideNavVisible ? "Close navigation" : "Open navigation"}
            aria-controls="admin-sidenav"
            aria-expanded={isSideNavVisible}
            isActive={isSideNavVisible}
            onClick={navigation.toggle}
          />
          <div className="admin-layout__brand">
            <button
              type="button"
              className="admin-layout__brand-logo-button"
              onClick={() => navigate("/admin")}
              aria-label="Go to admin home"
            >
              <img
                src={BRAND.logo}
                className="admin-layout__brand-logo"
                alt=""
                aria-hidden="true"
              />
            </button>

            <HeaderName
              prefix={BRAND.prefix}
              href={`${import.meta.env.BASE_URL}admin`}
              onClick={(event) => {
                if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
                event.preventDefault();
                navigate("/admin");
              }}
              className="admin-layout__brand-name"
            >
              {BRAND.name}
            </HeaderName>
          </div>

          <HeaderGlobalBar
            onClickCapture={navigation.compact ? () => navigation.setVisible(false) : undefined}
          >
            <HeaderActions />
          </HeaderGlobalBar>
        </Header>

        <AdminSideNav
          visible={isSideNavVisible}
          compact={navigation.compact}
          onToggleVisibility={navigation.toggle}
          onNavigate={() => {
            if (window.matchMedia("(max-width: 1056px)").matches) {
              navigation.setVisible(false);
            }
          }}
        />

        {isSideNavVisible ? (
          <button
            type="button"
            className="admin-layout__sidenav-backdrop"
            aria-label="Close navigation"
            onClick={() => navigation.setVisible(false)}
          />
        ) : null}

        <div className="admin-layout__content-shell app-side-panel-content">
          <RouteBreadcrumbBar />

          <Content id="main-content" className="admin-layout__content">
            <Outlet />
          </Content>
        </div>
        <PublicFooter
          frontendVersion={versionInfo.frontend.version}
          backendVersion={versionInfo.backend?.version}
          backendUnavailable={!versionInfo.isLoading && !versionInfo.backend}
        />
      </HeaderPanelProvider>
    </div>
  );
}
