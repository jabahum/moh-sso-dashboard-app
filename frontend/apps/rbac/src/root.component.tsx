import type { MicrofrontendRuntimeProps } from "@moh-sso/framework";

import RbacManagementPage from "./pages/rbac-management.page";

export function RbacRoot(props: MicrofrontendRuntimeProps) {
  void props;
  return (
    <div className="moh-microfrontend-root">
      <RbacManagementPage />
    </div>
  );
}
