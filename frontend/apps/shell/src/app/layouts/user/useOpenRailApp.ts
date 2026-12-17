import { useCallback } from "react";
import { useDispatch } from "react-redux";
import { useNavigate } from "react-router-dom";

import { resolveSystemLaunchUrl } from "@moh-sso/auth";
import { API } from "@moh-sso/config";
import { setActiveClient } from "@moh-sso/state";

import { recordRecentApp } from "@/app/home/v2/homeModel";

import type { RailApp } from "./railApps";

export function portalPath(href: string): string {
  if (/^https?:\/\//i.test(href)) return href;
  if (href === "/" || href === "/portal") return "/apps";
  return href.startsWith("/portal/") ? href.replace(/^\/portal/, "") : href;
}

export function rememberApp(id: string): void {
  recordRecentApp(typeof window === "undefined" ? undefined : window.localStorage, id, Date.now());
}

/** Opens an application the way the rail does, and remembers it for Home's "Recently used". */
export function useOpenRailApp(onNavigate?: () => void) {
  const navigate = useNavigate();
  const dispatch = useDispatch();

  return useCallback(
    (app: RailApp) => {
      dispatch(setActiveClient(app.id));
      rememberApp(app.id);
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
      navigate(target);
      onNavigate?.();
    },
    [dispatch, navigate, onNavigate],
  );
}
