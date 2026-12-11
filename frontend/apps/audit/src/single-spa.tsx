import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { AuditRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(AuditRoot);
