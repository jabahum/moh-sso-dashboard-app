import { TableBatchAction } from "@carbon/react";
import { Renew, TrashCan } from "@carbon/react/icons";

import { TableBulkActions } from "@moh-sso/framework";

import type { EmailOutboxItem } from "../types";

type BulkAction = "retry" | "delete" | null;

type EmailOutboxBulkActionsProps = {
  emails: EmailOutboxItem[];
  loadingAction: BulkAction;
  onCancel: () => void;
  onRetry: () => void;
  onDelete: () => void;
};

export function EmailOutboxBulkActions({
  emails,
  loadingAction,
  onCancel,
  onRetry,
  onDelete,
}: EmailOutboxBulkActionsProps) {
  const busy = Boolean(loadingAction);

  return (
    <TableBulkActions
      label="Email bulk actions"
      totalSelected={emails.length}
      onCancel={onCancel}
      busy={busy}
      busyLabel={loadingAction === "delete" ? "Deleting…" : "Retrying…"}
    >
      <TableBatchAction
        renderIcon={Renew}
        iconDescription="Retry"
        disabled={busy}
        onClick={onRetry}
      >
        Retry
      </TableBatchAction>
      <TableBatchAction
        renderIcon={TrashCan}
        iconDescription="Delete"
        disabled={busy}
        onClick={onDelete}
      >
        Delete
      </TableBatchAction>
    </TableBulkActions>
  );
}
