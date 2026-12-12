import type { MouseEvent } from "react";
import { useNavigate } from "react-router-dom";

import type { SystemNavigationItem } from "@moh-sso/types";

import { type RailApp, isActiveRailPath } from "./railApps";

type AppNavPanelProps = {
  app: RailApp;
  pathname: string;
  hrefPrefix: string;
  onNavigate?: () => void;
};

/** Whether the application panel has anything to add to the rail. */
export function hasAppNavPanel(app?: RailApp): app is RailApp {
  if (!app || app.launchMode !== "internal") return false;
  const pages = app.navigation;
  // One page that is the application itself (e.g. a hosted extension) needs no panel.
  if (pages.length === 1 && !pages[0].children?.length) {
    return pages[0].path?.replace(/\/+$/, "") !== app.href.replace(/\/+$/, "");
  }
  return pages.length > 0;
}

/**
 * The open application's pages, beside the rail: its name, then its navigation.
 * Items with sub-pages render as a labelled group, as in the registry's navigation.
 */
export function AppNavPanel({ app, pathname, hrefPrefix, onNavigate }: AppNavPanelProps) {
  const navigate = useNavigate();
  const withPrefix = (path: string) => `${hrefPrefix.replace(/\/$/, "")}${path}`;

  const go = (event: MouseEvent<HTMLAnchorElement>, path: string) => {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    if (pathname !== path) navigate(path);
    onNavigate?.();
  };

  // `indent` is in rem; `level` counts groups above the items.
  const renderItems = (items: SystemNavigationItem[], indent: number, level: number) =>
    items.map((item) => {
      if (item.children?.length) {
        return (
          <li key={item.id} className="app-nav-panel__group">
            <span className="app-nav-panel__group-label" style={{ paddingLeft: `${indent + 1}rem` }}>
              {item.label}
            </span>
            {/* A top-level group's pages line up with its label; deeper ones indent. */}
            <ul>{renderItems(item.children, level === 0 ? indent : indent + 0.75, level + 1)}</ul>
          </li>
        );
      }
      const path = item.path ?? "";
      const active = isActiveRailPath(pathname, path);
      return (
        <li key={item.id}>
          <a
            className={`app-nav-panel__link${active ? " app-nav-panel__link--active" : ""}`}
            href={withPrefix(path)}
            aria-current={active ? "page" : undefined}
            style={{ paddingLeft: `${indent + 1}rem` }}
            onClick={(event) => go(event, path)}
          >
            {item.label}
          </a>
        </li>
      );
    });

  return (
    <nav className="app-nav-panel" aria-label={`${app.name} pages`}>
      <div className="app-nav-panel__header">
        <span className="app-nav-panel__kicker">Application</span>
        <span className="app-nav-panel__title">{app.name}</span>
      </div>
      <ul className="app-nav-panel__list">{renderItems(app.navigation, 0, 0)}</ul>
    </nav>
  );
}
