import { useEffect, useId, useRef, useState } from "react";
import { Button } from "@carbon/react";
import { useAuthorization, PERMISSIONS } from "@moh-sso/auth";
import type { Notification } from "@moh-sso/types";
import { NotificationsPanel, useHeaderPanel } from "@moh-sso/ui";
import {
  useGetNotificationsQuery,
  useGetUnreadNotificationsCountQuery,
  useMarkNotificationAsReadMutation,
  useMarkAllNotificationsAsReadMutation,
  useDeleteNotificationMutation,
} from "../api";
import { NotificationDetailPanel } from "../layouts/admin/NotificationDetailPanel";

export function ConnectedNotificationsPanel({
  initialNotification,
}: {
  initialNotification?: Notification;
}) {
  const { can } = useAuthorization();
  const [selected, setSelected] = useState<Notification | null>(initialNotification ?? null);
  const root = useRef<HTMLDivElement>(null);
  const origin = useRef<HTMLElement | null>(null);
  const savedScroll = useRef(0);
  const recent = useGetNotificationsQuery(
    { limit: 10, offset: 0 },
    { refetchOnMountOrArgChange: true },
  );
  const { data: count } = useGetUnreadNotificationsCountQuery(undefined, {
    refetchOnMountOrArgChange: true,
  });
  const [markRead] = useMarkNotificationAsReadMutation();
  const [remove] = useDeleteNotificationMutation();
  const [markAllRead, markingAll] = useMarkAllNotificationsAsReadMutation();

  useEffect(() => {
    const scroller = root.current?.querySelector(".notifications-panel__list");
    if (!scroller) return;
    if (selected) {
      savedScroll.current = scroller.scrollTop;
      scroller.scrollTop = 0;
    } else {
      scroller.scrollTop = savedScroll.current;
    }
  }, [selected]);

  const open = (notification?: Notification) => {
    origin.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    setSelected(notification ?? null);
  };
  const back = () => {
    setSelected(null);
    requestAnimationFrame(() => {
      if (origin.current?.isConnected) origin.current.focus();
      else root.current?.querySelector<HTMLButtonElement>(".notification-card__open")?.focus();
    });
  };

  return (
    <div
      ref={root}
      className={`notification-center ${selected === null ? "notification-center--feed" : ""}`}
    >
      <div hidden={selected !== null}>
        {(count ?? 0) > 0 && (
          <div className="notification-center__toolbar">
            <Button
              kind="ghost"
              size="sm"
              disabled={markingAll.isLoading}
              onClick={() => void markAllRead()}
            >
              {markingAll.isLoading ? "Marking all read…" : "Mark all as read"}
            </Button>
            {markingAll.isError && (
              <span role="alert" className="notification-center__error">
                Could not mark them read. Try again.
              </span>
            )}
          </div>
        )}
        <NotificationsPanel
          notifications={recent.data ?? []}
          unreadCount={count}
          isLoading={recent.isLoading}
          isError={recent.isError}
          showHeading={false}
          onRetry={() => void recent.refetch()}
          onMarkRead={async (id) => {
            await markRead(id).unwrap();
          }}
          onDelete={async (id) => {
            await remove(id).unwrap();
          }}
          onView={open}
        />
      </div>
      {selected && (
        <NotificationDetailPanel
          notification={selected}
          onBack={back}
          canRetryDelivery={can(PERMISSIONS.notificationsWrite)}
          showDeliveries={can(PERMISSIONS.notificationsWrite)}
        />
      )}
    </div>
  );
}

export function useOpenNotifications() {
  const { openPanel } = useHeaderPanel();
  const instance = useId();
  const sequence = useRef(0);
  return (notification?: Notification) =>
    openPanel({
      title: "Notifications",
      size: "md",
      content: (
        <ConnectedNotificationsPanel
          key={`${instance}-${++sequence.current}`}
          initialNotification={notification}
        />
      ),
    });
}
