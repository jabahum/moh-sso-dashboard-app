import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { UtilitiesRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(UtilitiesRoot);
