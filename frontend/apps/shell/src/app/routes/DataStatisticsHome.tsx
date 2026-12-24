import { Navigate } from "react-router-dom";
import { useAuthorization } from "@moh-sso/auth";
import type { SystemNavigationItem } from "@moh-sso/types";

import { parseSystemNavigation } from "@/app/access/accessClients";
import { DATA_STATISTICS_CLIENT_ID, filterRailNavigation } from "@/app/layouts/user/railApps";

function firstPage(items: SystemNavigationItem[]): string | undefined {
  for (const item of items) {
    if (item.children?.length) {
      const below = firstPage(item.children);
      if (below) return below;
    } else if (item.path?.startsWith("/apps/dwh/")) {
      return item.path;
    }
  }
  return undefined;
}

/**
 * /apps/dwh, where the rail's Data & Statistics item leads: the first page of its
 * panel the person may open. Health BI, which used to be here, has its own rail item.
 */
export function DataStatisticsHome() {
  const { accessibleSystems, can } = useAuthorization();
  const system = accessibleSystems.find((item) => item.clientId === DATA_STATISTICS_CLIENT_ID);
  const pages = filterRailNavigation(parseSystemNavigation(system?.navigation), (permission) =>
    can(permission as never),
  );
  return <Navigate to={firstPage(pages) ?? "/apps"} replace />;
}
