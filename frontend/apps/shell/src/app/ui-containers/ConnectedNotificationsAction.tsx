import { HeaderGlobalAction } from "@carbon/react";
import { Notification } from "@carbon/react/icons";
import { useEffect } from "react";

import { useGetUnreadNotificationsCountQuery } from "../api";
import { useOpenNotifications } from "./ConnectedNotificationsPanel";

import "./notifications-action.scss";

/**
 * Header bell shared by the admin and user layouts. Everyone signed in has
 * their own notifications, so it shows for everyone.
 */
export function ConnectedNotificationsAction() {
  return <NotificationsAction />;
}

// How often the unread count is refreshed while the portal is in view.
const UNREAD_POLL_MS = 120_000;

function NotificationsAction() {
  const { data: unreadCount = 0, refetch } = useGetUnreadNotificationsCountQuery(undefined, {
    pollingInterval: UNREAD_POLL_MS,
    skipPollingIfUnfocused: true,
    refetchOnFocus: true,
  });
  useRefetchOnFocus(refetch);
  const openNotifications = useOpenNotifications();
  const safeUnreadCount = Number(unreadCount) || 0;

  return (
    <HeaderGlobalAction
      aria-label={
        safeUnreadCount > 0 ? `Notifications, ${safeUnreadCount} unread` : "Notifications"
      }
      tooltipAlignment="end"
      onClick={() => openNotifications()}
    >
      <Notification size={20} />

      {safeUnreadCount > 0 && (
        <span className="moh-header-notification-badge">
          {safeUnreadCount > 99 ? "99+" : safeUnreadCount}
        </span>
      )}
    </HeaderGlobalAction>
  );
}

/**
 * Refetches when the portal tab comes back into view. RTK Query's
 * refetchOnFocus needs setupListeners on the store, which the shared
 * @moh-sso/state store does not call, so the shell listens itself.
 */
function useRefetchOnFocus(refetch: () => unknown) {
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === "visible") void refetch();
    };
    window.addEventListener("focus", onVisible);
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      window.removeEventListener("focus", onVisible);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [refetch]);
}
