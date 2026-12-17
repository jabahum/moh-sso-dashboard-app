import { baseApi } from "@moh-sso/api";
import { API } from "@moh-sso/config";

import type { AssignedIssue } from "./homeModel";

type ApiEnvelope<T> = { success: boolean; data: T };

export const homeApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    /** Issues assigned to the signed-in person, for Home's "Needs your action". */
    getMyAssignedIssues: builder.query<AssignedIssue[], { email: string }>({
      query: ({ email }) => ({
        url: `${API.issue.list()}?${new URLSearchParams({ assigned_to: email, limit: "20" })}`,
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<AssignedIssue[]>) => res.data ?? [],
    }),
  }),
});

export const { useGetMyAssignedIssuesQuery } = homeApi;
