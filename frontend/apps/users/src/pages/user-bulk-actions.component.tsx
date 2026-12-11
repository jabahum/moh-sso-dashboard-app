import { TableBatchAction } from "@carbon/react";
import { CheckmarkOutline, Misuse } from "@carbon/react/icons";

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
};

export function UserBulkActions({
  users,
  currentUserId,
  loadingAction,
  onCancel,
  onEnable,
  onDisable,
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
