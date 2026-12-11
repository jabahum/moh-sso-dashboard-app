import { Button } from "@carbon/react";
import { ArrowRight, CalendarAdd } from "@carbon/react/icons";

import { createReactExtensionParcel } from "@moh-sso/framework";
import type { ExtensionMountProps } from "@moh-sso/framework";

const SCHEDULER_PATH = "/apps/dwh/report-scheduler";

/**
 * "My scheduled reports" in the account panel (`shell.account.links`): a full-width
 * tertiary button like the panel's own links. The slot closes the panel on navigate.
 */
export function MyScheduledReportsLink({ navigate }: ExtensionMountProps) {
  return (
    <Button kind="tertiary" renderIcon={ArrowRight} onClick={() => navigate?.(SCHEDULER_PATH)}>
      My scheduled reports
    </Button>
  );
}

/**
 * "Schedule a report" in the Admin Overview's Quick actions
 * (`admin.home.quick-actions`), built with the shell's quick-action classes.
 */
export function ScheduleReportQuickAction({ navigate }: ExtensionMountProps) {
  return (
    <button
      type="button"
      className="quick-action"
      aria-describedby="report-scheduler-quick-action-description"
      onClick={() => navigate?.(SCHEDULER_PATH)}
    >
      <span className="quick-action__icon" aria-hidden="true">
        <CalendarAdd size={20} />
      </span>
      <span className="quick-action__content">
        <span className="quick-action__label">Schedule a report</span>
        <span id="report-scheduler-quick-action-description" className="quick-action__description">
          Deliver a HealthBI report on a regular schedule.
        </span>
      </span>
      <ArrowRight size={16} className="quick-action__arrow" aria-hidden="true" />
    </button>
  );
}

export const linkParcel = createReactExtensionParcel(MyScheduledReportsLink);
export const quickActionParcel = createReactExtensionParcel(ScheduleReportQuickAction);
