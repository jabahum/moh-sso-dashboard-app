import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { ClientsRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(ClientsRoot);
