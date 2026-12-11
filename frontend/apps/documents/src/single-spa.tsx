import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { DocumentsRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(DocumentsRoot);
