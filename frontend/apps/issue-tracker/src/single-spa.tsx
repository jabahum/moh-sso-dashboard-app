import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { IssueTrackerRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(IssueTrackerRoot);
