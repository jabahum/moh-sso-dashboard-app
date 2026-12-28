import { baseApi } from "@moh-sso/api";

type ApiEnvelope<T> = {
  success: boolean;
  data: T;
};

/** What a connected application last reported about itself. */
export type ApplicationStatus = {
  applicationId: string;
  /** "unknown" when the last report is older than 15 minutes. */
  status: "operational" | "degraded" | "down" | "unknown";
  message?: string;
  reportedAt: string;
};

export const applicationStatusApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getApplicationStatuses: builder.query<Record<string, ApplicationStatus>, void>({
      query: () => ({ url: "/application-statuses" }),
      transformResponse: (res: ApiEnvelope<{ items: ApplicationStatus[] }>) =>
        Object.fromEntries((res.data?.items ?? []).map((item) => [item.applicationId, item])),
    }),
  }),
});

export const { useGetApplicationStatusesQuery } = applicationStatusApi;
