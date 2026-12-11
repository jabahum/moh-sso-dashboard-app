import type { MicrofrontendRoute } from "@moh-sso/framework";

export const issueTrackerRoute: MicrofrontendRoute = {
  appName: "@moh-sso/issue-tracker",
  path: "/apps/dwh/issue-tracker",
  requiredPermissions: ["issue_tracker:read"],
  requiredSystems: ["data-statistics"],
};
