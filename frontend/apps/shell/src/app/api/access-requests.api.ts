import { baseApi } from "@moh-sso/api";

import type {
  MyAccessRequest,
  RequestableSystem,
} from "../settings/pages/access-requests/access-requests-model";

type ApiEnvelope<T> = {
  success: boolean;
  data: T;
};

/** The signed-in person's own access requests, filed in their name by the server. */
export const accessRequestsApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getMyAccessRequests: builder.query<MyAccessRequest[], void>({
      query: () => ({ url: "/access-requests/mine" }),
      transformResponse: (res: ApiEnvelope<MyAccessRequest[]>) => res.data ?? [],
      providesTags: [{ type: "RbacAccessRequest", id: "MINE" }],
    }),
    getAccessRequestOptions: builder.query<RequestableSystem[], void>({
      query: () => ({ url: "/access-requests/options" }),
      transformResponse: (res: ApiEnvelope<RequestableSystem[]>) => res.data ?? [],
      providesTags: [{ type: "RbacAccessRequest", id: "OPTIONS" }],
    }),
    requestAccess: builder.mutation<
      MyAccessRequest,
      { systemClientId: string; requestedRole: string; reason: string }
    >({
      query: (body) => ({ url: "/access-requests", method: "POST", body }),
      transformResponse: (res: ApiEnvelope<MyAccessRequest>) => res.data,
      invalidatesTags: [
        { type: "RbacAccessRequest", id: "MINE" },
        { type: "RbacAccessRequest", id: "LIST" },
      ],
    }),
    cancelMyAccessRequest: builder.mutation<MyAccessRequest, string>({
      query: (id) => ({
        url: `/access-requests/${encodeURIComponent(id)}/cancel`,
        method: "POST",
      }),
      transformResponse: (res: ApiEnvelope<MyAccessRequest>) => res.data,
      invalidatesTags: [
        { type: "RbacAccessRequest", id: "MINE" },
        { type: "RbacAccessRequest", id: "LIST" },
      ],
    }),
  }),
});

export const {
  useGetMyAccessRequestsQuery,
  useGetAccessRequestOptionsQuery,
  useRequestAccessMutation,
  useCancelMyAccessRequestMutation,
} = accessRequestsApi;
