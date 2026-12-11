import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";
import { ReportSchedulerRoot } from "./root.component";

export const { bootstrap, mount, unmount } = createReactMicrofrontendLifecycle(ReportSchedulerRoot);
