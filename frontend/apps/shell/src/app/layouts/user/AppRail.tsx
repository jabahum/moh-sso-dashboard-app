import { Help, Home, Settings, Switcher } from "@carbon/react/icons";
import type { ComponentType, MouseEvent } from "react";
import { useDispatch, useSelector } from "react-redux";
import { useNavigate } from "react-router-dom";

import { resolveSystemLaunchUrl, selectUser } from "@moh-sso/auth";
import { API } from "@moh-sso/config";
import { setActiveClient } from "@moh-sso/state";
import { useHeaderPanel } from "@moh-sso/ui";

import { RailExtensionApps } from "@/app/extensions/RailExtensionApps";
import { ConnectedAppGridContent } from "@/app/ui-containers/ConnectedAppGridContent";

import type { RailApp, RailApps } from "./railApps";
import { railIcon } from "./railIcons";

export const RAIL_HOME_PATH = "/apps/news";

type RailLinkProps = {
  label: string;
  title?: string;
  icon: ComponentType<{ size?: number | string }>;
  href?: string;
  active?: boolean;
  external?: boolean;
  onActivate: () => void;
};

function RailLink({ label, title, icon: Icon, href, active, external, onActivate }: RailLinkProps) {
  const className = `app-rail__item${active ? " app-rail__item--active" : ""}`;
  const content = (
    <>
      <Icon size={20} aria-hidden="true" />
      <span className="app-rail__label">{label}</span>
    </>
  );
  if (!href) {
    return (
      <button type="button" className={className} title={title ?? label} onClick={onActivate}>
        {content}
      </button>
    );
  }
  return (
    <a
      className={className}
      href={href}
      title={title ?? label}
      aria-current={active ? "page" : undefined}
      target={external ? "_blank" : undefined}
      rel={external ? "noopener noreferrer" : undefined}
      onClick={(event: MouseEvent<HTMLAnchorElement>) => {
        // Let the browser handle new-tab and modified clicks.
        if (external || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        event.preventDefault();
        onActivate();
      }}
    >
      {content}
    </a>
  );
}

function portalPath(href: string): string {
  if (/^https?:\/\//i.test(href)) return href;
  if (href === "/" || href === "/portal") return "/apps";
  return href.startsWith("/portal/") ? href.replace(/^\/portal/, "") : href;
}

type AppRailProps = {
  rail: RailApps;
  active?: RailApp;
  pathname: string;
  hrefPrefix: string;
  /** Runs after the rail navigates, e.g. to close the drawer on small screens. */
  onNavigate?: () => void;
};

/**
 * The portal's application rail: Home, the user's applications, hosted extensions
 * (manifest imports and the `shell.app-rail` slot), More apps, then Admin and Help.
 */
export function AppRail({ rail, active, pathname, hrefPrefix, onNavigate }: AppRailProps) {
  const navigate = useNavigate();
  const dispatch = useDispatch();
  const user = useSelector(selectUser);
  const { openPanel, closePanel } = useHeaderPanel();
  const withPrefix = (path: string) => `${hrefPrefix.replace(/\/$/, "")}${path}`;

  const go = (path: string) => {
    navigate(path);
    onNavigate?.();
  };

  const open = (app: RailApp) => {
    dispatch(setActiveClient(app.id));
    const target = portalPath(
      resolveSystemLaunchUrl(
        { launchUrl: app.href, authenticatedLaunchUrl: app.authenticatedLaunchUrl },
        { apiBaseUrl: API.serviceBase, hasPortalSession: true },
      ),
    );
    if (app.launchMode === "new_tab") {
      window.open(target, "_blank", "noopener,noreferrer");
      return;
    }
    if (app.launchMode === "same_tab") {
      window.location.assign(target);
      return;
    }
    go(target);
  };

  const renderApp = (app: RailApp) => {
    const internal = app.launchMode === "internal";
    return (
      <li key={app.id}>
        <RailLink
          label={app.label}
          title={app.name}
          icon={railIcon(app.id, app.icon)}
          href={internal ? withPrefix(portalPath(app.href)) : undefined}
          active={active?.id === app.id}
          onActivate={() => open(app)}
        />
      </li>
    );
  };

  const homeActive = !active && (pathname === "/apps" || pathname.startsWith(RAIL_HOME_PATH));
  const adminActive = pathname === "/admin" || pathname.startsWith("/admin/");

  return (
    <nav className="app-rail" aria-label="Applications">
      <ul className="app-rail__list">
        <li>
          <RailLink
            label="Home"
            icon={Home}
            href={withPrefix(RAIL_HOME_PATH)}
            active={homeActive}
            onActivate={() => go(RAIL_HOME_PATH)}
          />
        </li>
        {rail.apps.map(renderApp)}
      </ul>

      <div className="app-rail__extensions" aria-label="Extensions">
        <ul className="app-rail__list">{rail.extensions.map(renderApp)}</ul>
        <RailExtensionApps onNavigate={onNavigate} />
      </div>

      <ul className="app-rail__list">
        <li>
          <RailLink
            label="More apps"
            icon={Switcher}
            title="All applications"
            onActivate={() =>
              openPanel({
                title: "All applications",
                size: "md",
                maximizable: false,
                content: (
                  <ConnectedAppGridContent
                    onSelect={() => {
                      closePanel();
                      onNavigate?.();
                    }}
                  />
                ),
              })
            }
          />
        </li>
      </ul>

      <ul className="app-rail__list app-rail__list--footer">
        {user?.isAdmin ? (
          <li>
            <RailLink
              label="Admin"
              icon={Settings}
              title="Administration"
              href={withPrefix("/admin")}
              active={adminActive}
              onActivate={() => go("/admin")}
            />
          </li>
        ) : null}
        <li>
          <RailLink
            label="Help"
            icon={Help}
            title="Help and about this portal"
            href={withPrefix("/apps/settings/about")}
            active={pathname.startsWith("/apps/settings/about")}
            onActivate={() => go("/apps/settings/about")}
          />
        </li>
      </ul>
    </nav>
  );
}
