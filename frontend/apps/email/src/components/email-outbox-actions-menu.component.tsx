import { OverflowMenu, OverflowMenuItem } from "@carbon/react";

import type { EmailOutboxItem } from "../types";

type EmailOutboxActionsMenuProps = {
  email: EmailOutboxItem;
  isMutating?: boolean;
  /** Whether the user may retry and delete emails (email:manage). */
  canManage?: boolean;
  onView: () => void;
  onRetry: () => void;
  onDelete: () => void;
};

export function EmailOutboxActionsMenu({
  email,
  isMutating = false,
  canManage = false,
  onView,
  onRetry,
  onDelete,
}: EmailOutboxActionsMenuProps) {
  // Only a failed email can be retried; the backend refuses any other status.
  const canRetry = canManage && email.status === "FAILED";

  return (
    <OverflowMenu size="sm" flipped>
      <OverflowMenuItem itemText="View details" onClick={onView} />

      {canRetry && <OverflowMenuItem itemText="Retry" onClick={onRetry} disabled={isMutating} />}

      {canManage && (
        <OverflowMenuItem
          itemText="Delete"
          onClick={onDelete}
          disabled={isMutating}
          isDelete
          hasDivider
        />
      )}
    </OverflowMenu>
  );
}
