import type { MicrofrontendRoute } from "@moh-sso/framework";

export const rbacRoute: MicrofrontendRoute = {
  appName: "@moh-sso/rbac",
  path: "/admin/rbac",
  requiredPermissions: ["rbac:read"],
};
