import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { EServicesRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(EServicesRoot);
