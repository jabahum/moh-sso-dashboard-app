import type { MicrofrontendRoute } from "@moh-sso/framework";

export const announcementsRoute: MicrofrontendRoute = {
  appName: "@moh-sso/announcements",
  path: "/admin/announcements",
  requiredPermissions: ["announcements:read"],
};
