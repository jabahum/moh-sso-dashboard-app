import type { MicrofrontendRoute } from "@moh-sso/framework";

export const eServicesRoute: MicrofrontendRoute = {
  appName: "@moh-sso/e-services",
  path: "/apps/eservices",
  requiredPermissions: ["systems:launch"],
};
