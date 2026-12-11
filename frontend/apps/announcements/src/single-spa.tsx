import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { AnnouncementsRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(AnnouncementsRoot);
