import { Button, InlineLoading, InlineNotification } from "@carbon/react";
import { ArrowRight } from "@carbon/react/icons";
import { useMemo } from "react";

import { createReactExtensionParcel } from "@moh-sso/framework";
import type { ExtensionMountProps } from "@moh-sso/framework";

import { useListAuditLogsQuery } from "../api";
import "./user-activity.scss";

export type UserActivitySettings = {
  /** How many recent events to list. */
  limit: number;
  /** How far back to look, in days. */
  days: number;
};

type UserSlotState = {
  user?: { id?: string; username?: string };
};

const AUDIT_PATH = "/admin/audit-logs";
const DAY_MS = 24 * 60 * 60 * 1000;

const dateFormatter = new Intl.DateTimeFormat("en-GB", {
  dateStyle: "medium",
  timeStyle: "short",
  timeZone: "Africa/Kampala",
});

function formatDate(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : dateFormatter.format(date);
}

function errorStatus(error: unknown) {
  return typeof error === "object" && error !== null && "status" in error
    ? (error as { status: unknown }).status
    : undefined;
}

/**
 * A user's recent audit events, for the Users row menu (`users.user.actions`). It
 * reads the user from slotState and uses the Audit API's `user_id` filter, with the
 * same permission (audit:read) as the Audit logs screen.
 */
export function UserActivity({
  settings,
  slotState,
  navigate,
}: ExtensionMountProps<UserActivitySettings>) {
  const user = (slotState as UserSlotState | undefined)?.user;
  // Fixed per setting (the Users panel mounts once per user): re-renders must not move
  // the window, or the query would refetch.
  const range = useMemo(() => {
    const to = new Date();
    return {
      from: new Date(to.getTime() - settings.days * DAY_MS).toISOString(),
      to: to.toISOString(),
    };
  }, [settings.days]);
  const { data, error, isLoading, isFetching, refetch } = useListAuditLogsQuery(
    { ...range, user_id: user?.id, limit: settings.limit },
    { skip: !user?.id },
  );

  if (!user?.id) {
    return <p>No user was given to this action.</p>;
  }
  if (isLoading) {
    return <InlineLoading description="Loading recent activity…" />;
  }
  if (error) {
    const forbidden = errorStatus(error) === 403;
    return (
      <div className="audit-user-activity">
        <InlineNotification
          kind="error"
          lowContrast
          hideCloseButton
          title={
            forbidden
              ? "You don't have access to audit logs."
              : "Recent activity could not be loaded."
          }
        />
        {forbidden ? null : (
          <Button kind="tertiary" size="sm" disabled={isFetching} onClick={() => void refetch()}>
            Try again
          </Button>
        )}
      </div>
    );
  }

  const events = data?.items ?? [];
  return (
    <div className="audit-user-activity">
      <p className="audit-user-activity__context">
        Last {settings.days} days for {user.username ?? "this user"}
        {data?.has_more ? ` (latest ${events.length})` : ""}
      </p>
      {events.length ? (
        <ul className="audit-user-activity__list" aria-label="Recent audit events">
          {events.map((event) => (
            <li key={event.id}>
              <span className="audit-user-activity__action">{event.action}</span>
              <span className="audit-user-activity__meta">
                {formatDate(event.createdAt)}
                {event.metadata?.success === false ? " · failed" : ""}
                {event.metadata?.ip ? ` · ${event.metadata.ip}` : ""}
              </span>
            </li>
          ))}
        </ul>
      ) : (
        <p>No audit events in this period.</p>
      )}
      <Button
        kind="ghost"
        size="sm"
        renderIcon={ArrowRight}
        onClick={() => navigate?.(`${AUDIT_PATH}?user_id=${encodeURIComponent(user.id ?? "")}`)}
      >
        Open audit logs
      </Button>
    </div>
  );
}

export const parcel = createReactExtensionParcel(UserActivity);
