import { EXTENSION_API_VERSION } from "@moh-sso/framework";
import type { ExtensionDefinition } from "@moh-sso/framework";

/**
 * Report Scheduler's extensions. This entry holds metadata only: the portal
 * registers these without loading the app, and `load` fetches a widget's code
 * when a slot shows it to someone allowed to see it.
 */
export const extensions: ExtensionDefinition[] = [
  {
    id: "report-scheduler.scheduled-reports-summary",
    module: "@moh-sso/report-scheduler",
    apiVersion: EXTENSION_API_VERSION,
    title: "Scheduled reports",
    // The same access as the Report Scheduler screen and its schedules API.
    requirements: {
      requiredPermissions: ["report_scheduler:read"],
      requiredSystems: ["data-statistics"],
    },
    defaultSettings: { limit: 5, enabledOnly: true },
    validateSettings: (settings) => {
      const problems: string[] = [];
      const { limit, enabledOnly } = settings;
      if (typeof limit !== "number" || !Number.isInteger(limit) || limit < 1 || limit > 20) {
        problems.push("limit must be a whole number from 1 to 20");
      }
      if (typeof enabledOnly !== "boolean") problems.push("enabledOnly must be true or false");
      return problems;
    },
    defaultSlots: [{ slot: "admin.home.widgets", order: 10 }],
    load: () => import("./extensions/scheduled-reports-summary").then((module) => module.parcel),
  },
  {
    id: "report-scheduler.my-scheduled-reports",
    module: "@moh-sso/report-scheduler",
    apiVersion: EXTENSION_API_VERSION,
    title: "My scheduled reports",
    requirements: {
      requiredPermissions: ["report_scheduler:read"],
      requiredSystems: ["data-statistics"],
    },
    defaultSlots: [{ slot: "shell.account.links", order: 10 }],
    load: () => import("./extensions/scheduler-shortcuts").then((module) => module.linkParcel),
  },
  {
    id: "report-scheduler.schedule-report",
    module: "@moh-sso/report-scheduler",
    apiVersion: EXTENSION_API_VERSION,
    title: "Schedule a report",
    // Creating a schedule needs report_scheduler:create, as on the Report Scheduler screen.
    requirements: {
      requiredPermissions: ["report_scheduler:create"],
      requiredSystems: ["data-statistics"],
    },
    defaultSlots: [{ slot: "admin.home.quick-actions", order: 10 }],
    load: () =>
      import("./extensions/scheduler-shortcuts").then((module) => module.quickActionParcel),
  },
];
