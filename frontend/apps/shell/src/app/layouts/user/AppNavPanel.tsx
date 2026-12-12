import { ChevronDown, Folder } from "@carbon/react/icons";
import { type MouseEvent, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";

import type { SystemNavigationItem } from "@moh-sso/types";

import { type RailApp, isActiveRailPath } from "./railApps";

type AppNavPanelProps = {
  /** Every application with pages, each shown as a folder. */
  apps: RailApp[];
  /** The application that owns the current page: named in the header, opened first. */
  active?: RailApp;
  pathname: string;
  hrefPrefix: string;
  onNavigate?: () => void;
};

/** Applications the panel shows as folders: portal applications with pages. */
export function panelApps(apps: RailApp[]): RailApp[] {
  return apps.filter((app) => app.launchMode === "internal" && app.navigation.length > 0);
}

/**
 * The application folders beside the rail. Every application with pages is a
 * folder; the open application's folder starts expanded and its name heads the
 * panel. Items with sub-pages render as a labelled group inside their folder.
 */
export function AppNavPanel({ apps, active, pathname, hrefPrefix, onNavigate }: AppNavPanelProps) {
  const navigate = useNavigate();
  const withPrefix = (path: string) => `${hrefPrefix.replace(/\/$/, "")}${path}`;
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(
    () => new Set(active ? [active.id] : []),
  );
  const activeId = active?.id;

  // Opening another application, from the rail or a link, opens its folder too.
  useEffect(() => {
    if (!activeId) return;
    setExpanded((current) => (current.has(activeId) ? current : new Set([...current, activeId])));
  }, [activeId]);

  const toggle = (id: string) =>
    setExpanded((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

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
            <span
              className="app-nav-panel__group-label"
              style={{ paddingLeft: `${indent + 1}rem` }}
            >
              {item.label}
            </span>
            {/* A top-level group's pages line up with its label; deeper ones indent. */}
            <ul>{renderItems(item.children, level === 0 ? indent : indent + 0.75, level + 1)}</ul>
          </li>
        );
      }
      const path = item.path ?? "";
      const current = isActiveRailPath(pathname, path);
      return (
        <li key={item.id}>
          <a
            className={`app-nav-panel__link${current ? " app-nav-panel__link--active" : ""}`}
            href={withPrefix(path)}
            aria-current={current ? "page" : undefined}
            style={{ paddingLeft: `${indent + 1}rem` }}
            onClick={(event) => go(event, path)}
          >
            {item.label}
          </a>
        </li>
      );
    });

  return (
    <nav className="app-nav-panel" aria-label="Application navigation">
      <div className="app-nav-panel__header">
        <span className="app-nav-panel__kicker">{active ? "Application" : "Applications"}</span>
        <span className="app-nav-panel__title">{active?.name ?? "Workspace"}</span>
      </div>
      <ul className="app-nav-panel__list">
        {apps.map((app) => {
          const open = expanded.has(app.id);
          const pagesId = `app-nav-panel-${app.id}`;
          return (
            <li
              key={app.id}
              className={`app-nav-panel__folder${app.id === activeId ? " app-nav-panel__folder--active" : ""}`}
            >
              <button
                type="button"
                className="app-nav-panel__folder-toggle"
                aria-expanded={open}
                aria-controls={pagesId}
                onClick={() => toggle(app.id)}
              >
                <Folder size={16} aria-hidden="true" />
                <span className="app-nav-panel__folder-label">{app.name}</span>
                <ChevronDown size={16} aria-hidden="true" className="app-nav-panel__chevron" />
              </button>
              <ul id={pagesId} hidden={!open}>
                {renderItems(app.navigation, 1.5, 0)}
              </ul>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
