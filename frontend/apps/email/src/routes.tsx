import type { MicrofrontendRoute } from "@moh-sso/framework";

export const emailRoute: MicrofrontendRoute = {
  appName: "@moh-sso/email",
  path: "/admin/emails",
  requiredPermissions: ["email:read"],
};
