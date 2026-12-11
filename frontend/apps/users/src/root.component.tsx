import type { MicrofrontendRuntimeProps } from "@moh-sso/framework";

import UsersPage from "./pages/user.component";

export function UsersRoot(props: MicrofrontendRuntimeProps) {
  void props;

  return (
    <div className="moh-microfrontend-root">
      <UsersPage />
    </div>
  );
}
