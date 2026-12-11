import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { ReportBrowserRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(ReportBrowserRoot);
