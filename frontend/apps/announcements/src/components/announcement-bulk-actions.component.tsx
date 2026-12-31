import { TableBatchAction } from "@carbon/react";
import { Archive, Edit, Pin, PinFilled, Send, TrashCan } from "@carbon/react/icons";

import { TableBulkActions } from "@moh-sso/framework";

import type { Announcement } from "../types";

type BulkAction = "publish" | "draft" | "archive" | "pin" | "unpin" | "delete" | null;

type AnnouncementBulkActionsProps = {
  announcements: Announcement[];
  canWrite: boolean;
  canPublish: boolean;
  loadingAction: BulkAction;
  onCancel: () => void;
  onPublish: () => void;
  onMoveToDraft: () => void;
  onArchive: () => void;
  onPin: () => void;
  onUnpin: () => void;
  onDelete: () => void;
};

export function AnnouncementBulkActions({
  announcements,
  canWrite,
  canPublish,
  loadingAction,
  onCancel,
  onPublish,
  onMoveToDraft,
  onArchive,
  onPin,
  onUnpin,
  onDelete,
}: AnnouncementBulkActionsProps) {
  const busy = Boolean(loadingAction);

  return (
    <TableBulkActions
      label="Announcement bulk actions"
      totalSelected={announcements.length}
      onCancel={onCancel}
      busy={busy}
      busyLabel="Processing…"
    >
      {canPublish && (
        <>
          <TableBatchAction
            renderIcon={Send}
            iconDescription="Publish"
            disabled={busy}
            onClick={onPublish}
          >
            Publish
          </TableBatchAction>
          <TableBatchAction
            renderIcon={Edit}
            iconDescription="Move to draft"
            disabled={busy}
            onClick={onMoveToDraft}
          >
            Move to draft
          </TableBatchAction>
        </>
      )}
      {canWrite && (
        <>
          <TableBatchAction renderIcon={Pin} iconDescription="Pin" disabled={busy} onClick={onPin}>
            Pin
          </TableBatchAction>
          <TableBatchAction
            renderIcon={PinFilled}
            iconDescription="Unpin"
            disabled={busy}
            onClick={onUnpin}
          >
            Unpin
          </TableBatchAction>
        </>
      )}
      {canPublish && (
        <TableBatchAction
          renderIcon={Archive}
          iconDescription="Archive"
          disabled={busy}
          onClick={onArchive}
        >
          Archive
        </TableBatchAction>
      )}
      {canWrite && (
        <TableBatchAction
          renderIcon={TrashCan}
          iconDescription="Delete"
          disabled={busy}
          onClick={onDelete}
        >
          Delete
        </TableBatchAction>
      )}
    </TableBulkActions>
  );
}
