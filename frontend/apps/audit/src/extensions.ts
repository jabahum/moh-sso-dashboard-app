import { EXTENSION_API_VERSION } from "@moh-sso/framework";
import type { ExtensionDefinition } from "@moh-sso/framework";

/**
 * Audit's extensions. This entry holds metadata only: the portal registers these
 * without loading the app, and `load` fetches an extension's code when a slot shows
 * it to someone allowed to see it.
 */
export const extensions: ExtensionDefinition[] = [
  {
    id: "audit.user-activity",
    module: "@moh-sso/audit",
    apiVersion: EXTENSION_API_VERSION,
    title: "Recent activity",
    // The same access as the Audit logs screen and its API.
    requirements: { requiredPermissions: ["audit:read"] },
    defaultSettings: { limit: 10, days: 30 },
    validateSettings: (settings) => {
      const problems: string[] = [];
      const { limit, days } = settings;
      if (typeof limit !== "number" || !Number.isInteger(limit) || limit < 1 || limit > 50) {
        problems.push("limit must be a whole number from 1 to 50");
      }
      if (typeof days !== "number" || !Number.isInteger(days) || days < 1 || days > 365) {
        problems.push("days must be a whole number from 1 to 365");
      }
      return problems;
    },
    defaultSlots: [{ slot: "users.user.actions", order: 10 }],
    load: () => import("./extensions/user-activity").then((module) => module.parcel),
  },
];
