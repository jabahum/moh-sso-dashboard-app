import { createReactMicrofrontendLifecycle } from "@moh-sso/framework";

import { DataVisualizerRoot } from "./root.component";

export const { bootstrap, mount, unmount } =
  createReactMicrofrontendLifecycle(DataVisualizerRoot);
