import { API } from "@moh-sso/config";
import { baseApi } from "@moh-sso/api";

import type {
  NotificationActivityPage,
  NotificationActivityParams,
  NotificationChannelStatus,
  NotificationRule,
  UpdateNotificationRuleRequest,
} from "./console.types";

type ApiEnvelope<T> = { success: boolean; data: T };

// The released @moh-sso/config has no constants for these routes yet, so they
// hang off the admin notifications base, taken from a route it does have.
const ADMIN_NOTIFICATIONS = API.admin.notifications.testSms().replace(/\/test-sms$/, "");

export const notificationsConsoleUrls = {
  activity: () => `${ADMIN_NOTIFICATIONS}/activity`,
  channels: () => `${ADMIN_NOTIFICATIONS}/channels`,
  rules: () => `${ADMIN_NOTIFICATIONS}/rules`,
  rule: (type: string) => `${ADMIN_NOTIFICATIONS}/rules/${encodeURIComponent(type)}`,
  resetRules: () => `${ADMIN_NOTIFICATIONS}/rules/reset`,
  testEmail: () => `${ADMIN_NOTIFICATIONS}/test-email`,
};

const CONSOLE_TAGS = [
  { type: "Notification" as const, id: "CONSOLE-ACTIVITY" },
  { type: "Notification" as const, id: "CONSOLE-CHANNELS" },
  { type: "Notification" as const, id: "DELIVERY-LIST" },
  { type: "Notification" as const, id: "DELIVERY-METRICS" },
];

export const notificationsConsoleApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getNotificationActivity: builder.query<NotificationActivityPage, NotificationActivityParams>({
      query: (filters) => {
        const params = new URLSearchParams();
        if (filters.search) params.set("search", filters.search);
        if (filters.channel) params.set("channel", filters.channel);
        if (filters.status) params.set("status", filters.status);
        params.set("group", String(filters.group ?? true));
        params.set("limit", String(filters.limit ?? 50));
        params.set("offset", String(filters.offset ?? 0));
        return {
          url: `${notificationsConsoleUrls.activity()}?${params.toString()}`,
          credentials: "include",
        };
      },
      transformResponse: (res: ApiEnvelope<NotificationActivityPage>) => res.data,
      providesTags: [{ type: "Notification", id: "CONSOLE-ACTIVITY" }],
    }),

    getNotificationChannels: builder.query<NotificationChannelStatus[], void>({
      query: () => ({ url: notificationsConsoleUrls.channels(), credentials: "include" }),
      transformResponse: (res: ApiEnvelope<{ items: NotificationChannelStatus[] }>) =>
        res.data.items ?? [],
      providesTags: [{ type: "Notification", id: "CONSOLE-CHANNELS" }],
    }),

    getNotificationRules: builder.query<NotificationRule[], void>({
      query: () => ({ url: notificationsConsoleUrls.rules(), credentials: "include" }),
      transformResponse: (res: ApiEnvelope<{ items: NotificationRule[] }>) => res.data.items ?? [],
      providesTags: [{ type: "Notification", id: "CONSOLE-RULES" }],
    }),

    updateNotificationRule: builder.mutation<NotificationRule[], UpdateNotificationRuleRequest>({
      query: ({ type, ...body }) => ({
        url: notificationsConsoleUrls.rule(type),
        method: "PUT",
        body,
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<{ items: NotificationRule[] }>) => res.data.items ?? [],
      // The response is the full rule list, so write it straight into the cache.
      async onQueryStarted(_arg, { dispatch, queryFulfilled }) {
        try {
          const { data } = await queryFulfilled;
          dispatch(
            notificationsConsoleApi.util.updateQueryData(
              "getNotificationRules",
              undefined,
              () => data,
            ),
          );
        } catch {
          // The caller shows the error.
        }
      },
    }),

    resetNotificationRules: builder.mutation<NotificationRule[], string[]>({
      query: (types) => ({
        url: notificationsConsoleUrls.resetRules(),
        method: "POST",
        body: { types },
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<{ items: NotificationRule[] }>) => res.data.items ?? [],
      async onQueryStarted(_arg, { dispatch, queryFulfilled }) {
        try {
          const { data } = await queryFulfilled;
          dispatch(
            notificationsConsoleApi.util.updateQueryData(
              "getNotificationRules",
              undefined,
              () => data,
            ),
          );
        } catch {
          // The caller shows the error.
        }
      },
    }),

    sendTestEmail: builder.mutation<{ notification_id: string; status: string }, { to: string }>({
      query: (body) => ({
        url: notificationsConsoleUrls.testEmail(),
        method: "POST",
        body,
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<{ notification_id: string; status: string }>) =>
        res.data,
      invalidatesTags: CONSOLE_TAGS,
    }),
  }),
});

export const {
  useGetNotificationActivityQuery,
  useGetNotificationChannelsQuery,
  useGetNotificationRulesQuery,
  useUpdateNotificationRuleMutation,
  useResetNotificationRulesMutation,
  useSendTestEmailMutation,
} = notificationsConsoleApi;
