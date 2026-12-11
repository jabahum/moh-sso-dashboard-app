import {
  type AuthUser,
  hasAllPermissions,
  hasAnyPermission,
  hasSystem,
  hasSystemRole,
  type Permission,
} from "@moh-sso/auth";

import type { ExtensionAccessContext } from "@moh-sso/extensions";

/**
 * Access context for a signed-in user, using the same checks as the shell's
 * route guards. Without a user, nothing that has requirements is visible.
 */
export function createExtensionAccessContext(
  user: AuthUser | null | undefined,
  isFeatureEnabled?: (flag: string) => boolean,
): ExtensionAccessContext {
  return {
    hasAllPermissions: (permissions) => hasAllPermissions(user, permissions as Permission[]),
    hasAnyPermission: (permissions) => hasAnyPermission(user, permissions as Permission[]),
    hasSystem: (system) => hasSystem(user, system),
    hasSystemRole: (system, role) => hasSystemRole(user, system, role),
    isFeatureEnabled,
  };
}
