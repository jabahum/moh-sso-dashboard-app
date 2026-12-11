import type { MicrofrontendRoute } from "@moh-sso/framework";

export const auditRoute: MicrofrontendRoute = {
  appName: "@moh-sso/audit",
  path: "/admin/audit-logs",
  requiredPermissions: ["audit:read"],
};
