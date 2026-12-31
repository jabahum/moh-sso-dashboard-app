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
    /** confirmEmail: the person must open the link emailed to them first. */
    submitAccountRequest: builder.mutation<
      { confirmEmail: boolean },
      AccountRequestAnswers & { website: string }
    >({
      query: (body) => ({ url: "/account-requests", method: "POST", body }),
      transformResponse: (res: ApiEnvelope<{ confirmEmail?: boolean }>) => ({
        confirmEmail: Boolean(res?.data?.confirmEmail),
      }),
    }),
    /** The emailed link was opened: the request goes to reviewers. */
    confirmAccountRequest: builder.mutation<void, string>({
      query: (token) => ({ url: "/account-requests/confirm", method: "POST", body: { token } }),
      transformResponse: () => undefined,
    }),
  }),
});

export const {
  useGetAccountRequestChoicesQuery,
  useSubmitAccountRequestMutation,
  useConfirmAccountRequestMutation,
} = accountRequestsApi;
