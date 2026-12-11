import type { MicrofrontendRoute } from "@moh-sso/framework";

export const usersRoute: MicrofrontendRoute = {
  appName: "@moh-sso/users",
  path: "/admin/users",
  requiredPermissions: ["users:read"],
};
