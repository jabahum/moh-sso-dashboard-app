import { baseApi } from "@moh-sso/api";

import type {
  AccountRequestAnswers,
  AccountRequestChoices,
} from "../request-account/request-account-model";

type ApiEnvelope<T> = {
  success: boolean;
  data: T;
};

/** The public account request form: no sign-in needed. */
export const accountRequestsApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getAccountRequestChoices: builder.query<AccountRequestChoices, void>({
      query: () => ({ url: "/account-requests/form" }),
      transformResponse: (res: ApiEnvelope<AccountRequestChoices>) => res.data,
    }),
    submitAccountRequest: builder.mutation<void, AccountRequestAnswers & { website: string }>({
      query: (body) => ({ url: "/account-requests", method: "POST", body }),
      transformResponse: () => undefined,
    }),
  }),
});

export const { useGetAccountRequestChoicesQuery, useSubmitAccountRequestMutation } =
  accountRequestsApi;
