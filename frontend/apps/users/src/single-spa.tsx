import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { UsersRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(UsersRoot);
