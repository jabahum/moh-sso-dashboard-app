import { Button, InlineLoading, InlineNotification } from "@carbon/react";
import { ArrowRight } from "@carbon/react/icons";

import { createReactExtensionParcel } from "@moh-sso/framework";
import type { ExtensionMountProps } from "@moh-sso/framework";

import { useGetReportSchedulesQuery } from "../api";
import type { ReportSchedule } from "../types";
import "./scheduled-reports-summary.scss";

export type ScheduledReportsSummarySettings = {
  /** How many upcoming runs to list. */
  limit: number;
  /** Count and list only enabled schedules. */
  enabledOnly: boolean;
};

const SCHEDULER_PATH = "/apps/dwh/report-scheduler";
// Enough to count what a dashboard needs; more shows as "100+".
const FETCH_LIMIT = 100;

const dateFormatter = new Intl.DateTimeFormat("en-GB", {
  dateStyle: "medium",
  timeStyle: "short",
  timeZone: "Africa/Kampala",
});

function nextRunLabel(value?: string) {
  if (!value) return "Not scheduled";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "Not scheduled" : dateFormatter.format(date);
}

function upcoming(schedules: ReportSchedule[], limit: number) {
  return schedules
    .filter((schedule) => schedule.enabled && schedule.nextRunAt)
    .sort((a, b) => Date.parse(a.nextRunAt ?? "") - Date.parse(b.nextRunAt ?? ""))
    .slice(0, limit);
}

function errorStatus(error: unknown) {
  return typeof error === "object" && error !== null && "status" in error
    ? (error as { status: unknown }).status
    : undefined;
}

/**
 * A read-only summary of the user's report schedules for a dashboard slot: how many
 * are active and which run next. It uses the same API and permission
 * (report_scheduler:read) as the Report Scheduler screen.
 */
export function ScheduledReportsSummary({
  settings,
  navigate,
}: ExtensionMountProps<ScheduledReportsSummarySettings>) {
  const { data, error, isLoading, isFetching, refetch } = useGetReportSchedulesQuery({
    limit: FETCH_LIMIT,
    enabled: settings.enabledOnly ? true : undefined,
  });
  const open = () => {
    if (navigate) navigate(SCHEDULER_PATH);
    else window.location.assign(SCHEDULER_PATH);
  };

  let body;
  if (isLoading) {
    body = <InlineLoading description="Loading scheduled reports…" />;
  } else if (error) {
    const status = errorStatus(error);
    body = (
      <>
        <InlineNotification
          kind="error"
          lowContrast
          hideCloseButton
          title={
            status === 403
              ? "You don't have access to scheduled reports."
              : "Scheduled reports could not be loaded."
          }
        />
        {status !== 403 && (
          <Button kind="tertiary" size="sm" onClick={() => void refetch()} disabled={isFetching}>
            Try again
          </Button>
        )}
      </>
    );
  } else if (!data || data.length === 0) {
    body = (
      <p className="moh-scheduled-reports-summary__empty">
        {settings.enabledOnly ? "No active scheduled reports." : "No scheduled reports yet."}
      </p>
    );
  } else {
    const next = upcoming(data, settings.limit);
    const count = data.length >= FETCH_LIMIT ? `${FETCH_LIMIT}+` : String(data.length);
    body = (
      <>
        <p className="moh-scheduled-reports-summary__count">
          <strong>{count}</strong> {settings.enabledOnly ? "active " : ""}
          {data.length === 1 ? "schedule" : "schedules"}
        </p>
        {next.length > 0 ? (
          <ul className="moh-scheduled-reports-summary__list" aria-label="Next runs">
            {next.map((schedule) => (
              <li key={schedule.id}>
                <span className="moh-scheduled-reports-summary__name">{schedule.reportName}</span>
                <span className="moh-scheduled-reports-summary__when">
                  {nextRunLabel(schedule.nextRunAt)}
                </span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="moh-scheduled-reports-summary__empty">No upcoming runs.</p>
        )}
      </>
    );
  }

  return (
    <div className="moh-scheduled-reports-summary">
      <h3 className="moh-scheduled-reports-summary__title">Scheduled reports</h3>
      {body}
      <Button kind="ghost" size="sm" renderIcon={ArrowRight} onClick={open}>
        Open Report Scheduler
      </Button>
    </div>
  );
}

export const parcel = createReactExtensionParcel(ScheduledReportsSummary);
