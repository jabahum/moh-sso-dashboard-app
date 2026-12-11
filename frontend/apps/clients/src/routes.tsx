import type { MicrofrontendRoute } from "@moh-sso/framework";

export const clientsRoute: MicrofrontendRoute = {
  appName: "@moh-sso/clients",
  path: "/admin/clients",
  requiredPermissions: ["clients:read"],
};
