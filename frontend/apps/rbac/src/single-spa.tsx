import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { RbacRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(RbacRoot);
