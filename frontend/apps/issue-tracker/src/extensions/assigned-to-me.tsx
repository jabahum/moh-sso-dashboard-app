import { HeaderGlobalAction } from "@carbon/react";
import { TaskView } from "@carbon/react/icons";
import { useMemo } from "react";
import { useSelector } from "react-redux";

import { createReactExtensionParcel, selectUser } from "@moh-sso/framework";
import type { ExtensionMountProps } from "@moh-sso/framework";

import { useGetIssuesQuery } from "../api";
import { isIssueResolved, safeLower } from "../lib/issueAggregation";
import "./assigned-to-me.scss";

export type AssignedToMeSettings = {
  /** How often to refresh the count, in minutes. */
  refreshMinutes: number;
};

/** The Issue Tracker page opens on its "Assigned to me" tab when the URL has no filters. */
const ASSIGNED_TO_ME_PATH = "/apps/dwh/issue-tracker/issues";
// Enough for one person's assignments; more shows as "99+".
const FETCH_LIMIT = 500;

/**
 * "Issues assigned to me" on the primary navigation bar (`shell.header.actions`):
 * an icon button whose badge counts the signed-in user's open issues, the same
 * issues as the Issue Tracker's "Assigned to me" tab, which it opens.
 */
export function AssignedToMeAction({
  settings,
  navigate,
}: ExtensionMountProps<AssignedToMeSettings>) {
  const user = useSelector(selectUser);
  // The same identity the Issue Tracker page matches assignments against.
  const identifier = user?.email || user?.username || user?.id || "";
  const { data, isError } = useGetIssuesQuery(
    { limit: FETCH_LIMIT, offset: 0, assignedTo: identifier },
    { skip: !identifier, pollingInterval: settings.refreshMinutes * 60_000 },
  );

  const openCount = useMemo(
    () =>
      (data?.items ?? []).filter(
        (issue) =>
          safeLower(issue.assigned_to) === safeLower(identifier) && !isIssueResolved(issue.status),
      ).length,
    [data?.items, identifier],
  );
  const showCount = !isError && openCount > 0;

  return (
    <HeaderGlobalAction
      className="issue-assigned-action"
      aria-label={showCount ? `Issues assigned to me, ${openCount} open` : "Issues assigned to me"}
      tooltipAlignment="center"
      onClick={() => navigate?.(ASSIGNED_TO_ME_PATH)}
    >
      <TaskView size={20} />
      {showCount ? (
        <span className="issue-assigned-action__badge" aria-hidden="true">
          {openCount > 99 ? "99+" : openCount}
        </span>
      ) : null}
    </HeaderGlobalAction>
  );
}

export const parcel = createReactExtensionParcel(AssignedToMeAction);
