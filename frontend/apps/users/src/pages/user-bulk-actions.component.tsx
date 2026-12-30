import { TableBatchAction } from "@carbon/react";
import { Application, CheckmarkOutline, Email, Location, Misuse } from "@carbon/react/icons";

import { TableBulkActions } from "@moh-sso/framework";

import type { User } from "../types";

type Props = {
  users: User[];
  currentUserId?: string;
  onCancel: () => void;
  /* Each opens a dialog that confirms first. */
  onEnable: () => void;
  onDisable: () => void;
  /* Each is shown only when given, i.e. when the admin may do it. */
  onGrantApplication?: () => void;
  onSetWorkArea?: () => void;
  onResendInvite?: () => void;
};

export function UserBulkActions({
  users,
  currentUserId,
  onCancel,
  onEnable,
  onDisable,
  onGrantApplication,
  onSetWorkArea,
  onResendInvite,
}: Props) {
  const allEnabled = users.every((u) => u.isActive);
  const allDisabled = users.every((u) => !u.isActive);
  const includesCurrentUser = users.some((user) => user.id === currentUserId);

  return (
    <TableBulkActions
      label="User bulk actions"
      totalSelected={users.length}
      onCancel={onCancel}
      notice={
        includesCurrentUser
          ? "Your own account is selected. Deselect it to disable the other users."
          : undefined
      }
    >
      {onGrantApplication && (
        <TableBatchAction
          renderIcon={Application}
          iconDescription="Grant application"
          onClick={onGrantApplication}
        >
          Grant application
        </TableBatchAction>
      )}
      {onSetWorkArea && (
        <TableBatchAction
          renderIcon={Location}
          iconDescription="Set health context"
          onClick={onSetWorkArea}
        >
          Set health context
        </TableBatchAction>
      )}
      {onResendInvite && (
        <TableBatchAction
          renderIcon={Email}
          iconDescription="Resend invite"
          onClick={onResendInvite}
        >
          Resend invite
        </TableBatchAction>
      )}
      <TableBatchAction
        renderIcon={CheckmarkOutline}
        iconDescription="Enable"
        disabled={allEnabled}
        onClick={onEnable}
      >
        Enable
      </TableBatchAction>
      <TableBatchAction
        renderIcon={Misuse}
        iconDescription="Disable"
        disabled={allDisabled || includesCurrentUser}
        onClick={onDisable}
      >
        Disable
      </TableBatchAction>
    </TableBulkActions>
  );
}
