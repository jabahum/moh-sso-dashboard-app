import { OverflowMenu, OverflowMenuItem } from "@carbon/react";

import type { Announcement } from "../types";

type AnnouncementActionsMenuProps = {
  announcement: Announcement;
  /** announcements:write: create, edit drafts, pin, delete. */
  canWrite: boolean;
  /** announcements:publish: publish, schedule, archive, edit live or scheduled. */
  canPublish: boolean;
  onEdit: () => void;
  onPublish: () => void;
  onMoveToDraft: () => void;
  onTogglePin: () => void;
  onArchive: () => void;
  onDelete: () => void;
};

/** Whether this user may edit the announcement: editing a scheduled or live one can send it. */
export function canEditAnnouncement(
  announcement: Announcement,
  canWrite: boolean,
  canPublish: boolean,
) {
  if (!canWrite) return false;
  return canPublish || announcement.status === "DRAFT" || announcement.status === "ARCHIVED";
}

export function AnnouncementActionsMenu({
  announcement,
  canWrite,
  canPublish,
  onEdit,
  onPublish,
  onMoveToDraft,
  onTogglePin,
  onArchive,
  onDelete,
}: AnnouncementActionsMenuProps) {
  if (!canWrite && !canPublish) return null;

  return (
    <OverflowMenu size="sm" flipped aria-label="Announcement actions">
      {canEditAnnouncement(announcement, canWrite, canPublish) && (
        <OverflowMenuItem itemText="Edit" onClick={onEdit} />
      )}

      {canPublish && announcement.status !== "PUBLISHED" && (
        <OverflowMenuItem itemText="Publish now" onClick={onPublish} />
      )}

      {canPublish && announcement.status !== "DRAFT" && (
        <OverflowMenuItem itemText="Move to draft" onClick={onMoveToDraft} />
      )}

      {canWrite && (
        <OverflowMenuItem
          itemText={announcement.is_pinned ? "Unpin" : "Pin"}
          onClick={onTogglePin}
        />
      )}

      {canPublish && announcement.status !== "ARCHIVED" && (
        <OverflowMenuItem itemText="Archive" onClick={onArchive} />
      )}

      {canWrite && <OverflowMenuItem itemText="Delete" onClick={onDelete} isDelete hasDivider />}
    </OverflowMenu>
  );
}
