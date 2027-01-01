import { API } from "@moh-sso/config";
import type {
  GetNotificationsParams,
  Notification,
  NotificationDeliveryList,
  NotificationDeliveryListParams,
  NotificationDeliveryMetrics,
  NotificationPreferences,
  TestSMSRequest,
  TestSMSResponse,
  UpdateNotificationPreferencesRequest,
} from "@moh-sso/types";

import { baseApi } from "@moh-sso/api";

/** A verification code just sent to the person's saved phone number. */
export type PhoneVerificationSent = {
  sent_to: string;
  expires_at: string;
  resend_after: string;
};

type ApiEnvelope<T> = {
  success: boolean;
  data: T;
};

// The signed-in person's own notifications. The pinned @moh-sso/config does not
// list these yet, so the URLs are built from the preferences URL beside them.
const myNotificationsBase = API.notifications
  .preferences()
  .replace(/\/notifications\/preferences$/, "/me/notifications");
const MY_NOTIFICATIONS = {
  list: () => myNotificationsBase,
  byId: (id: string) => `${myNotificationsBase}/${encodeURIComponent(id)}`,
  markAsRead: (id: string) => `${myNotificationsBase}/${encodeURIComponent(id)}/read`,
  markAllRead: () => `${myNotificationsBase}/read-all`,
  countUnread: () => `${myNotificationsBase}/count/unread`,
};

/** How many of one notification's deliveries the detail panel shows. */
export const NOTIFICATION_DELIVERIES_PAGE = 50;

// A retry or cancel changes the delivery log, its totals and the console's
// activity and channel views.
const DELIVERY_ACTION_TAGS = [
  { type: "Notification" as const, id: "DELIVERY-LIST" },
  { type: "Notification" as const, id: "DELIVERY-METRICS" },
  { type: "Notification" as const, id: "CONSOLE-ACTIVITY" },
  { type: "Notification" as const, id: "CONSOLE-CHANNELS" },
];

export const notificationsApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    /* --------------------------------
     * List notifications
     * -------------------------------- */
    getNotifications: builder.query<Notification[], GetNotificationsParams>({
      query: ({ unread, limit = 20, offset = 0 }) => {
        const params = new URLSearchParams();

        if (unread !== undefined) {
          params.set("unread", String(unread));
        }

        params.set("limit", String(limit));
        params.set("offset", String(offset));

        return {
          url: `${MY_NOTIFICATIONS.list()}?${params.toString()}`,
          credentials: "include",
        };
      },

      transformResponse: (res: ApiEnvelope<Notification[]>) => res.data,

      providesTags: (result) =>
        result
          ? [
              ...result.map(({ id }) => ({
                type: "Notification" as const,
                id,
              })),
              { type: "Notification", id: "LIST" },
            ]
          : [{ type: "Notification", id: "LIST" }],
    }),

    /* --------------------------------
     * Mark all of mine as read
     * -------------------------------- */
    markAllNotificationsAsRead: builder.mutation<number, void>({
      query: () => ({
        url: MY_NOTIFICATIONS.markAllRead(),
        method: "POST",
        credentials: "include",
      }),

      transformResponse: (res: ApiEnvelope<{ marked: number }>) => res.data.marked,

      invalidatesTags: ["Notification"],
    }),

    /* --------------------------------
     * Mark as read
     * -------------------------------- */
    markNotificationAsRead: builder.mutation<void, string>({
      query: (id) => ({
        url: MY_NOTIFICATIONS.markAsRead(id),
        method: "PATCH",
        credentials: "include",
      }),

      transformResponse: () => undefined,

      invalidatesTags: (_r, _e, id) => [
        { type: "Notification", id },
        { type: "Notification", id: "LIST" },
        { type: "Notification", id: "COUNT" },
      ],
    }),

    /* --------------------------------
     * Remove from my notifications (others still see it)
     * -------------------------------- */
    deleteNotification: builder.mutation<void, string>({
      query: (id) => ({
        url: MY_NOTIFICATIONS.byId(id),
        credentials: "include",
        method: "DELETE",
      }),

      transformResponse: () => undefined,

      invalidatesTags: ["Notification"],
    }),

    /* --------------------------------
     * Get single notification
     * -------------------------------- */
    getNotification: builder.query<Notification, string>({
      query: (id) => ({
        url: MY_NOTIFICATIONS.byId(id),
        credentials: "include",
      }),

      transformResponse: (res: ApiEnvelope<Notification>) => res.data,

      providesTags: (_r, _e, id) => [{ type: "Notification", id }],
    }),

    /* --------------------------------
     * Count unread notifications
     * -------------------------------- */
    getUnreadNotificationsCount: builder.query<number, void>({
      query: () => ({
        url: MY_NOTIFICATIONS.countUnread(),
        credentials: "include",
      }),

      transformResponse: (res: ApiEnvelope<{ count: number }>) => res.data.count,

      providesTags: [{ type: "Notification", id: "COUNT" }],
    }),

    /** One page of a notification's deliveries, oldest first, with the total. */
    getNotificationDeliveries: builder.query<
      NotificationDeliveryList,
      { notificationId: string; limit?: number; offset?: number }
    >({
      query: ({ notificationId, limit = NOTIFICATION_DELIVERIES_PAGE, offset = 0 }) => ({
        url: `${API.admin.notifications.deliveries(notificationId)}?limit=${limit}&offset=${offset}`,
        credentials: "include",
      }),

      transformResponse: (res: ApiEnvelope<NotificationDeliveryList>) => res.data,

      providesTags: (_result, _error, { notificationId }) => [
        { type: "Notification", id: `DELIVERIES-${notificationId}` },
      ],
    }),

    getAllNotificationDeliveries: builder.query<
      NotificationDeliveryList,
      NotificationDeliveryListParams | void
    >({
      query: (filters) => {
        const params = new URLSearchParams();
        if (filters?.channel) {
          params.set("channel", filters.channel);
        }
        if (filters?.status) {
          params.set("status", filters.status);
        }
        if (filters?.search) {
          params.set("search", filters.search);
        }
        params.set("limit", String(filters?.limit ?? 20));
        params.set("offset", String(filters?.offset ?? 0));

        return {
          url: `${API.admin.notifications.deliveryList()}?${params.toString()}`,
          credentials: "include",
        };
      },

      transformResponse: (res: ApiEnvelope<NotificationDeliveryList>) => res.data,

      providesTags: [{ type: "Notification", id: "DELIVERY-LIST" }],
    }),

    getNotificationDeliveryMetrics: builder.query<NotificationDeliveryMetrics, void>({
      query: () => ({
        url: API.admin.notifications.deliveryMetrics(),
        credentials: "include",
      }),

      transformResponse: (res: ApiEnvelope<NotificationDeliveryMetrics>) => res.data,

      providesTags: [{ type: "Notification", id: "DELIVERY-METRICS" }],
    }),

    retryNotificationDelivery: builder.mutation<
      void,
      { deliveryId: string; notificationId: string }
    >({
      query: ({ deliveryId }) => ({
        url: API.admin.notifications.retryDelivery(deliveryId),
        method: "POST",
        credentials: "include",
      }),

      transformResponse: () => undefined,

      invalidatesTags: (_result, _error, { notificationId }) => [
        { type: "Notification", id: `DELIVERIES-${notificationId}` },
        ...DELIVERY_ACTION_TAGS,
        { type: "Notification", id: "LIST" },
      ],
    }),

    cancelNotificationDelivery: builder.mutation<
      void,
      { deliveryId: string; notificationId?: string }
    >({
      query: ({ deliveryId }) => ({
        url: API.admin.notifications.cancelDelivery(deliveryId),
        method: "POST",
        credentials: "include",
      }),

      transformResponse: () => undefined,

      invalidatesTags: (_result, _error, { notificationId }) => [
        ...DELIVERY_ACTION_TAGS,
        ...(notificationId
          ? [{ type: "Notification" as const, id: `DELIVERIES-${notificationId}` }]
          : []),
      ],
    }),

    sendTestSMS: builder.mutation<TestSMSResponse, TestSMSRequest>({
      query: (body) => ({
        url: API.admin.notifications.testSms(),
        method: "POST",
        body,
        credentials: "include",
      }),

      transformResponse: (res: ApiEnvelope<TestSMSResponse>) => res.data,

      invalidatesTags: [
        { type: "Notification", id: "DELIVERY-LIST" },
        { type: "Notification", id: "DELIVERY-METRICS" },
        { type: "Notification", id: "LIST" },
      ],
    }),

    getNotificationPreferences: builder.query<NotificationPreferences, void>({
      query: () => ({
        url: API.notifications.preferences(),
        credentials: "include",
      }),

      transformResponse: (res: ApiEnvelope<NotificationPreferences>) => res.data,

      providesTags: [{ type: "Notification", id: "PREFERENCES" }],
    }),

    updateNotificationPreferences: builder.mutation<
      NotificationPreferences,
      UpdateNotificationPreferencesRequest
    >({
      query: (body) => ({
        url: API.notifications.preferences(),
        method: "PUT",
        body,
        credentials: "include",
      }),

      transformResponse: (res: ApiEnvelope<NotificationPreferences>) => res.data,

      // The saved preferences come back in the response: put them in the
      // cache at once, so the settings form never shows the old ones.
      async onQueryStarted(_body, { dispatch, queryFulfilled }) {
        try {
          const { data } = await queryFulfilled;
          dispatch(
            notificationsApi.util.updateQueryData(
              "getNotificationPreferences",
              undefined,
              () => data,
            ),
          );
        } catch {
          // The caller shows the error.
        }
      },

      invalidatesTags: [{ type: "Notification", id: "PREFERENCES" }],
    }),

    sendPhoneVerificationCode: builder.mutation<PhoneVerificationSent, void>({
      query: () => ({
        url: `${API.notifications.preferences()}/phone/verification`,
        method: "POST",
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<PhoneVerificationSent>) => res.data,
    }),

    confirmPhoneVerificationCode: builder.mutation<NotificationPreferences, { code: string }>({
      query: (body) => ({
        url: `${API.notifications.preferences()}/phone/verify`,
        method: "POST",
        body,
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<NotificationPreferences>) => res.data,
      invalidatesTags: [{ type: "Notification", id: "PREFERENCES" }],
    }),
  }),
});

export const {
  useGetNotificationsQuery,
  useMarkNotificationAsReadMutation,
  useMarkAllNotificationsAsReadMutation,
  useDeleteNotificationMutation,
  useGetNotificationQuery,
  useGetUnreadNotificationsCountQuery,
  useGetNotificationDeliveriesQuery,
  useGetAllNotificationDeliveriesQuery,
  useGetNotificationDeliveryMetricsQuery,
  useRetryNotificationDeliveryMutation,
  useCancelNotificationDeliveryMutation,
  useSendTestSMSMutation,
  useGetNotificationPreferencesQuery,
  useUpdateNotificationPreferencesMutation,
  useSendPhoneVerificationCodeMutation,
  useConfirmPhoneVerificationCodeMutation,
} = notificationsApi;
