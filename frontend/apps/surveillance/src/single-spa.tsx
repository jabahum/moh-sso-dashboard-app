import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { SurveillanceRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(SurveillanceRoot);
