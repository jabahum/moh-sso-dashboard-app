import { API, baseApi } from "@moh-sso/framework";
import type { AuditMetricsFilters, AuditOverview } from "../types";

type ApiEnvelope<T> = {
  success: boolean;
  data: T;
};

export const metricsApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    auditOverview: builder.query<AuditOverview, AuditMetricsFilters>({
      query: ({ from, to }) => ({
        url: API.admin.audit.metrics.overview(),
        params: { from, to },
        credentials: "include",
      }),

      transformResponse: (res: ApiEnvelope<AuditOverview>) => res.data,

      providesTags: ["Audit"],
    }),
  }),
});

export const { useAuditOverviewQuery } = metricsApi;
