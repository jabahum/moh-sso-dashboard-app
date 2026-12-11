import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { EmailRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(EmailRoot);
