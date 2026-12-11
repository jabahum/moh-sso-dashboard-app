import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { DataValidationRoot } from "./root.component";

export const { bootstrap, mount, unmount } =
  createReactMicrofrontendLifecycle(DataValidationRoot);
