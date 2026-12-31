import { OverflowMenu, OverflowMenuItem } from "@carbon/react";
import type { MouseEvent } from "react";

import type { User } from "../types";

/** An action another module adds to the menu (`users.user.actions`). */
export type UserExtensionAction = { instanceId: string; title: string };

type Props = {
  user: User;
  isCurrentUser?: boolean;
  onManageRoles: () => void;
  onViewSessions: () => void;
  /**
   * The changes below are offered only when given: to administrators with
   * users:write, which the server requires for them.
   */
  onEdit?: () => void;
  onToggleStatus?: () => void;
  /** Also needs an email address: the reset is a link sent by email. */
  onResetPassword?: () => void;
  /** Shown only to administrators who may delete users. */
  onDelete?: () => void;
  /** Sends an account email; offered only to administrators with users:write. */
  onSendEmail?: (kind: "onboarding" | "verification") => void;
  extensionActions?: readonly UserExtensionAction[];
  onExtensionAction?: (instanceId: string) => void;
};

export function UserActionsMenu({
  user,
  isCurrentUser = false,
  onEdit,
  onManageRoles,
  onViewSessions,
  onToggleStatus,
  onResetPassword,
  onDelete,
  onSendEmail,
  extensionActions = [],
  onExtensionAction,
}: Props) {
  const stopRowSelection = (event: MouseEvent) => {
    event.stopPropagation();
  };

  return (
    <OverflowMenu size="sm" flipped onClick={stopRowSelection}>
      {onEdit && <OverflowMenuItem itemText="Edit user" hasDivider onClick={onEdit} />}

      <OverflowMenuItem itemText="Manage roles" hasDivider onClick={onManageRoles} />

      <OverflowMenuItem itemText="Sessions" onClick={onViewSessions} />

      {onToggleStatus && (
        <OverflowMenuItem
          itemText={
            isCurrentUser
              ? "Cannot disable your own account"
              : user.isActive
                ? "Disable user"
                : "Enable user"
          }
          disabled={isCurrentUser}
          isDelete={user.isActive}
          onClick={onToggleStatus}
        />
      )}

      {onResetPassword && (
        <OverflowMenuItem
          itemText={user.email ? "Reset password" : "Reset password: no email address"}
          hasDivider
          disabled={!user.email}
          onClick={onResetPassword}
        />
      )}

      {onSendEmail && user.email && (
        <OverflowMenuItem
          itemText="Resend onboarding email"
          onClick={() => onSendEmail("onboarding")}
        />
      )}
      {onSendEmail && user.email && !user.emailVerified && (
        <OverflowMenuItem
          itemText="Send verification email"
          onClick={() => onSendEmail("verification")}
        />
      )}

      {extensionActions.map((action, index) => (
        <OverflowMenuItem
          key={action.instanceId}
          itemText={action.title}
          hasDivider={index === 0}
          onClick={() => onExtensionAction?.(action.instanceId)}
        />
      ))}

      {/* Destructive, so last. */}
      {onDelete && (
        <OverflowMenuItem
          itemText={isCurrentUser ? "Cannot delete your own account" : "Delete user"}
          hasDivider
          isDelete={!isCurrentUser}
          disabled={isCurrentUser}
          onClick={onDelete}
        />
      )}
    </OverflowMenu>
  );
}
