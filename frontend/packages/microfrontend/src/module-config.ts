import { useMemo, useSyncExternalStore } from "react";
import {
  onConfigChange,
  type ConfigSchema,
  type ConfigValues,
  type ModuleConfig,
} from "@moh-sso/config";

/**
 * A module's current config values, updating when its schema is defined again
 * or a developer override changes. See defineConfigSchema in @moh-sso/config.
 *
 *   const { pageSize } = useModuleConfig(reportsConfig);
 */
export function useModuleConfig<S extends ConfigSchema>(config: ModuleConfig<S>): ConfigValues<S> {
  // A string snapshot, so React sees the same value until something changes.
  const read = () => JSON.stringify(config.get());
  const snapshot = useSyncExternalStore(onConfigChange, read, read);
  return useMemo(() => JSON.parse(snapshot) as ConfigValues<S>, [snapshot]);
}
