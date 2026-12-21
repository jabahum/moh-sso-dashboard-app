import { TableBatchAction } from "@carbon/react";
import { Application, CheckmarkOutline, Email, Location, Misuse } from "@carbon/react/icons";

import { TableBulkActions } from "@moh-sso/framework";

import type { User } from "../types";

type BulkAction = "enable" | "disable" | null;

type Props = {
  users: User[];
  currentUserId?: string;
  loadingAction: BulkAction;
  onCancel: () => void;
  onEnable: () => Promise<void>;
  onDisable: () => Promise<void>;
  /* Each is shown only when given, i.e. when the admin may do it. */
  onGrantApplication?: () => void;
  onSetWorkArea?: () => void;
  onResendInvite?: () => void;
};

export function UserBulkActions({
  users,
  currentUserId,
  loadingAction,
  onCancel,
  onEnable,
  onDisable,
  onGrantApplication,
  onSetWorkArea,
  onResendInvite,
}: Props) {
  const allEnabled = users.every((u) => u.isActive);
  const allDisabled = users.every((u) => !u.isActive);
  const busy = loadingAction !== null;
  const includesCurrentUser = users.some((user) => user.id === currentUserId);

  return (
    <TableBulkActions
      label="User bulk actions"
      totalSelected={users.length}
      onCancel={onCancel}
      busy={busy}
      busyLabel={loadingAction === "disable" ? "Disabling…" : "Enabling…"}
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
          disabled={busy}
          onClick={onGrantApplication}
        >
          Grant application
        </TableBatchAction>
      )}
      {onSetWorkArea && (
        <TableBatchAction
          renderIcon={Location}
          iconDescription="Set health context"
          disabled={busy}
          onClick={onSetWorkArea}
        >
          Set health context
        </TableBatchAction>
      )}
      {onResendInvite && (
        <TableBatchAction
          renderIcon={Email}
          iconDescription="Resend invite"
          disabled={busy}
          onClick={onResendInvite}
        >
          Resend invite
        </TableBatchAction>
      )}
      <TableBatchAction
        renderIcon={CheckmarkOutline}
        iconDescription="Enable"
        disabled={allEnabled || busy}
        onClick={onEnable}
      >
        Enable
      </TableBatchAction>
      <TableBatchAction
        renderIcon={Misuse}
        iconDescription="Disable"
        disabled={allDisabled || busy || includesCurrentUser}
        onClick={onDisable}
      >
        Disable
      </TableBatchAction>
    </TableBulkActions>
  );
}
