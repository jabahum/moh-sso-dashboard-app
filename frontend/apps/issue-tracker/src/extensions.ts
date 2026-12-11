import { EXTENSION_API_VERSION } from "@moh-sso/framework";
import type { ExtensionDefinition } from "@moh-sso/framework";

/**
 * Issue Tracker's extensions. This entry holds metadata only: the portal registers
 * these without loading the app, and `load` fetches an extension's code when a slot
 * shows it to someone allowed to see it.
 */
export const extensions: ExtensionDefinition[] = [
  {
    id: "issue-tracker.assigned-to-me",
    module: "@moh-sso/issue-tracker",
    apiVersion: EXTENSION_API_VERSION,
    title: "Issues assigned to me",
    // The same access as the Issue Tracker route and its issues API.
    requirements: {
      requiredPermissions: ["issue_tracker:read"],
      requiredSystems: ["data-statistics"],
    },
    defaultSettings: { refreshMinutes: 5 },
    validateSettings: ({ refreshMinutes }) =>
      typeof refreshMinutes === "number" &&
      Number.isInteger(refreshMinutes) &&
      refreshMinutes >= 1 &&
      refreshMinutes <= 60
        ? []
        : ["refreshMinutes must be a whole number from 1 to 60"],
    defaultSlots: [{ slot: "shell.header.actions", order: 10 }],
    load: () => import("./extensions/assigned-to-me").then((module) => module.parcel),
  },
];
