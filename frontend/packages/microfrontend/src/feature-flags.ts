import { useSyncExternalStore } from "react";
import { isFeatureEnabled, onFeatureFlagsChange } from "@moh-sso/config";

/**
 * Whether a feature flag is on, updating when flags are registered or
 * overridden. See registerFeatureFlag in @moh-sso/config.
 *
 *   const bulkExport = useFeatureFlag("reports.bulk-export");
 */
export function useFeatureFlag(name: string): boolean {
  const read = () => isFeatureEnabled(name);
  return useSyncExternalStore(onFeatureFlagsChange, read, read);
}
