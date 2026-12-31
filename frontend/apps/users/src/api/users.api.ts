import { API, baseApi } from "@moh-sso/framework";
import type { ClientRole, UserClientRoleAssignment } from "@moh-sso/clients/types";
import type {
  AccountRequest,
  AccountRequestFormChoices,
  AccountRequestStatus,
  ApproveAccountRequestPayload,
  ApproveAccountRequestResult,
  CreatedUser,
  CreateUserPayload,
  ToggleUserResult,
  User,
  UserSession,
  UserImportRequest,
  UserImportResult,
  UserImportJob,
  UserApplications,
  UserDirectoryPage,
  UserDirectoryQuery,
  UserWorkArea,
} from "../types";

type ApiEnvelope<T> = {
  success: boolean;
  data: T;
};

type UpdateUserPayload = {
  id: string;
  data: Partial<CreateUserPayload>;
};

type CreateUserRequest = {
  username: string;
  email: string;
  first_name?: string;
  last_name?: string;
  enabled?: boolean;
  email_verified?: boolean;
  phone_number?: string;
  job_title?: string;
  organisation?: string;
  send_invite?: boolean;
};

type UpdateUserRequest = Partial<Omit<CreateUserRequest, "username">> & {
  username?: string;
};

const normalizeUser = (user: User): User => {
  const enabled = user.enabled ?? user.isActive ?? false;

  return {
    ...user,
    enabled,
    isActive: user.isActive ?? enabled,
    realmRoles: user.realmRoles ?? [],
    clientRoles: user.clientRoles ?? {},
  };
};

const toCreateUserRequest = (payload: CreateUserPayload): CreateUserRequest => ({
  username: payload.username,
  email: payload.email,
  first_name: payload.firstName,
  last_name: payload.lastName,
  enabled: payload.enabled,
  email_verified: payload.emailVerified,
  phone_number: payload.phoneNumber,
  job_title: payload.jobTitle,
  organisation: payload.organisation,
  send_invite: payload.sendInvite,
});

const toUpdateUserRequest = (payload: Partial<CreateUserPayload>): UpdateUserRequest => ({
  email: payload.email,
  first_name: payload.firstName,
  last_name: payload.lastName,
  enabled: payload.enabled,
  email_verified: payload.emailVerified,
  phone_number: payload.phoneNumber,
  job_title: payload.jobTitle,
  organisation: payload.organisation,
});

/** Cache tag of the whole-realm user list (listUsers). */
const DIRECTORY = "DIRECTORY";

export const usersApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    /* Account requests from the public request form. */
    listAccountRequests: builder.query<AccountRequest[], AccountRequestStatus | "">({
      query: (status) => ({
        url: `${API.admin.base}/account-requests`,
        params: status ? { status } : undefined,
      }),
      transformResponse: (res: ApiEnvelope<AccountRequest[]>) => res.data ?? [],
      providesTags: [{ type: "User", id: "ACCOUNT-REQUESTS" }],
    }),
    // The public form's choices: which applications a new account can be given.
    getAccountRequestChoices: builder.query<AccountRequestFormChoices, void>({
      query: () => `${API.base}/account-requests/form`,
      transformResponse: (res: ApiEnvelope<AccountRequestFormChoices>) => res.data,
    }),
    approveAccountRequest: builder.mutation<
      ApproveAccountRequestResult,
      { id: string; data: ApproveAccountRequestPayload }
    >({
      query: ({ id, data }) => ({
        url: `${API.admin.base}/account-requests/${encodeURIComponent(id)}/approve`,
        method: "POST",
        body: data,
      }),
      transformResponse: (res: ApiEnvelope<ApproveAccountRequestResult>) => res.data,
      invalidatesTags: [
        { type: "User", id: "ACCOUNT-REQUESTS" },
        { type: "User", id: "LIST" },
        { type: "User", id: DIRECTORY },
      ],
    }),
    rejectAccountRequest: builder.mutation<
      AccountRequest,
      {
        id: string;
        note: string;
        /** Left out or true emails the decision to the address on the request. */
        emailApplicant?: boolean;
      }
    >({
      query: ({ id, note, emailApplicant }) => ({
        url: `${API.admin.base}/account-requests/${encodeURIComponent(id)}/reject`,
        method: "POST",
        body: { note, email_applicant: emailApplicant },
      }),
      transformResponse: (res: ApiEnvelope<AccountRequest>) => res.data,
      invalidatesTags: [{ type: "User", id: "ACCOUNT-REQUESTS" }],
    }),

    previewUserImport: builder.mutation<UserImportResult, UserImportRequest>({
      query: (body) => ({ url: API.admin.users.import.preview(), method: "POST", body }),
      transformResponse: (res: ApiEnvelope<UserImportResult>) => res.data,
    }),
    importUsers: builder.mutation<UserImportJob, UserImportRequest>({
      query: (body) => ({ url: API.admin.users.create() + "/import/jobs", method: "POST", body }),
      transformResponse: (res: ApiEnvelope<UserImportJob>) => res.data,
      invalidatesTags: [{ type: "User", id: "IMPORT-JOBS" }],
    }),
    listUserImportJobs: builder.query<UserImportJob[], void>({
      query: () => API.admin.users.create() + "/import/jobs",
      transformResponse: (res: ApiEnvelope<UserImportJob[]>) => res.data,
      providesTags: [{ type: "User", id: "IMPORT-JOBS" }],
    }),
    getUserImportJob: builder.query<UserImportJob, { id: string; offset: number; limit: number }>({
      query: ({ id, offset, limit }) => ({
        url: API.admin.users.import.job(id),
        params: { offset, limit },
      }),
      transformResponse: (res: ApiEnvelope<UserImportJob>) => res.data,
    }),
    retryUserImportJob: builder.mutation<UserImportJob, { id: string; request_id: string }>({
      query: ({ id, request_id }) => ({
        url: API.admin.users.import.job(id) + "/retry",
        method: "POST",
        body: { request_id },
      }),
      transformResponse: (res: ApiEnvelope<UserImportJob>) => res.data,
      invalidatesTags: [{ type: "User", id: "IMPORT-JOBS" }],
    }),
    downloadUserImportResults: builder.query<string, string>({
      query: (id) => ({
        url: API.admin.users.import.job(id) + "/results.csv",
        responseHandler: (response) => response.text(),
      }),
      keepUnusedDataFor: 0,
    }),
    /* --------------------------------
     * List users
     * -------------------------------- */
    /** Applications given to each person, directly or through a portal group. */
    listUserApplications: builder.query<UserApplications, void>({
      query: () => ({
        url: `${API.base}/admin/rbac/user-access/applications`,
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<UserApplications>) => ({
        applications: res.data.applications ?? [],
        users: res.data.users ?? {},
      }),
      // Access changes invalidate the user list; refresh with it.
      providesTags: [{ type: "User", id: "LIST" }],
    }),
    /** Everyone's work areas, default first, for the Users table. */
    listUserWorkAreas: builder.query<UserWorkArea[], void>({
      query: () => ({
        url: `${API.healthContexts.admin()}/user-work-areas`,
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<UserWorkArea[]>) => res.data ?? [],
      providesTags: (result = []) => [
        { type: "User" as const, id: "LIST" },
        ...[...new Set(result.map((area) => area.userId))].map((userId) => ({
          type: "HealthContext" as const,
          id: `user:${userId}`,
        })),
      ],
    }),
    /** Ids of the people whose work area is this health context or within it. */
    listWorkAreaUserIds: builder.query<string[], string>({
      query: (contextId) => ({
        url: `${API.healthContexts.admin()}/${encodeURIComponent(contextId)}/users`,
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<{ userIds: string[] }>) => res.data.userIds ?? [],
      providesTags: (result = []) =>
        result.map((userId) => ({ type: "HealthContext" as const, id: `user:${userId}` })),
      keepUnusedDataFor: 0,
    }),
    /**
     * One page of the Users table, searched, filtered and sorted on the
     * server, with each row's applications and work areas.
     */
    listUserDirectory: builder.query<UserDirectoryPage, UserDirectoryQuery>({
      query: ({ q, neverLoggedIn, workArea, pageSize, ...rest }) => ({
        url: `${API.admin.users.list()}/directory`,
        params: {
          ...rest,
          q: q?.trim() || undefined,
          never_logged_in: neverLoggedIn || undefined,
          work_area: workArea || undefined,
          page_size: pageSize,
        },
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<UserDirectoryPage>) => ({
        ...res.data,
        users: (res.data.users ?? []).map((user) => ({
          ...normalizeUser(user),
          applications: user.applications,
          workAreas: user.workAreas?.map((area) => ({ ...area, userId: user.id })),
        })),
        organisations: res.data.organisations ?? [],
      }),
      // A change to anyone on the page, any access change (LIST) and any
      // change to the realm (DIRECTORY) refetches the page, a small request.
      providesTags: (result) => [
        { type: "User" as const, id: "LIST" },
        { type: "User" as const, id: DIRECTORY },
        ...(result?.users ?? []).flatMap((user) => [
          { type: "User" as const, id: user.id },
          { type: "HealthContext" as const, id: `user:${user.id}` },
        ]),
      ],
    }),
    listUsers: builder.query<User[], void>({
      query: () => ({
        url: API.admin.users.list(),
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<User[]>) => res.data.map(normalizeUser),
      // The whole realm, so it is refetched only when a change can't be applied
      // in place: one user's edit, enable, disable or delete updates its row.
      providesTags: [{ type: "User", id: DIRECTORY }],
    }),

    /* --------------------------------
     * Get single user
     * -------------------------------- */
    getUser: builder.query<User, string>({
      query: (id) => ({
        url: API.admin.users.byId(id),
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<User>) => normalizeUser(res.data),
      providesTags: (_r, _e, id) => [{ type: "User", id }],
    }),

    /* --------------------------------
     * Create user
     * -------------------------------- */
    createUser: builder.mutation<CreatedUser, CreateUserPayload>({
      query: (body) => ({
        url: API.admin.users.create(),
        method: "POST",
        body: toCreateUserRequest(body),
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<CreatedUser>) => ({
        ...normalizeUser(res.data),
        onboardingEmail: res.data.onboardingEmail,
      }),
      async onQueryStarted(_payload, { dispatch, queryFulfilled }) {
        const { data } = await queryFulfilled.catch(() => ({ data: null }));
        if (!data) return;
        const { onboardingEmail: _email, ...created } = data;
        dispatch(
          usersApi.util.updateQueryData("listUsers", undefined, (draft) => {
            if (!draft.some((user) => user.id === created.id)) draft.push(created);
          }),
        );
      },
      invalidatesTags: [{ type: "User", id: "LIST" }],
    }),

    /* --------------------------------
     * Update user
     * -------------------------------- */
    updateUser: builder.mutation<CreatedUser, UpdateUserPayload>({
      query: ({ id, data }) => ({
        url: API.admin.users.update(id),
        method: "PUT",
        body: toUpdateUserRequest(data),
        credentials: "include",
      }),
      // Enabling someone who never set a password emails them the link.
      transformResponse: (res: ApiEnvelope<CreatedUser>) => ({
        ...normalizeUser(res.data),
        onboardingEmail: res.data.onboardingEmail,
      }),
      async onQueryStarted({ id }, { dispatch, queryFulfilled }) {
        const { data } = await queryFulfilled.catch(() => ({ data: null }));
        if (!data) return;
        const { onboardingEmail: _email, ...saved } = data;
        dispatch(patchListedUser(id, (user) => Object.assign(user, saved, { id })));
      },
      invalidatesTags: (_r, _e, { id }) => [{ type: "User", id }],
    }),

    /* --------------------------------
     * Reset password
     * -------------------------------- */
    resetUserPassword: builder.mutation<void, string>({
      query: (id) => ({
        url: API.admin.users.passwordResetEmail(id),
        method: "POST",
        credentials: "include",
      }),
      transformResponse: () => undefined,
      invalidatesTags: (_r, _e, id) => [{ type: "User", id }],
    }),

    /* --------------------------------
     * Onboarding and verification emails
     * -------------------------------- */
    sendUserEmail: builder.mutation<void, { id: string; kind: "onboarding" | "verification" }>({
      query: ({ id, kind }) => ({
        url: `${API.admin.users.byId(id)}/${kind}-email`,
        method: "POST",
        credentials: "include",
      }),
      transformResponse: () => undefined,
    }),

    /* --------------------------------
     * Sessions
     * -------------------------------- */
    listUserSessions: builder.query<UserSession[], string>({
      query: (id) => ({ url: `${API.admin.users.byId(id)}/sessions`, credentials: "include" }),
      transformResponse: (res: ApiEnvelope<UserSession[]>) => res.data ?? [],
      providesTags: (_r, _e, id) => [{ type: "User", id: `sessions:${id}` }],
    }),
    endUserSession: builder.mutation<void, { id: string; sessionId: string }>({
      query: ({ id, sessionId }) => ({
        url: `${API.admin.users.byId(id)}/sessions/${encodeURIComponent(sessionId)}`,
        method: "DELETE",
        credentials: "include",
      }),
      transformResponse: () => undefined,
      invalidatesTags: (_r, _e, { id }) => [{ type: "User", id: `sessions:${id}` }],
    }),
    signOutUser: builder.mutation<void, string>({
      query: (id) => ({
        url: `${API.admin.users.byId(id)}/logout`,
        method: "POST",
        credentials: "include",
      }),
      transformResponse: () => undefined,
      invalidatesTags: (_r, _e, id) => [{ type: "User", id: `sessions:${id}` }],
    }),

    /* --------------------------------
     * Delete user
     * -------------------------------- */
    deleteUser: builder.mutation<void, string>({
      query: (id) => ({
        url: API.admin.users.delete(id),
        method: "DELETE",
        credentials: "include",
      }),
      transformResponse: () => undefined,
      async onQueryStarted(id, { dispatch, queryFulfilled }) {
        if (await queryFulfilled.then(() => true).catch(() => false))
          dispatch(
            usersApi.util.updateQueryData("listUsers", undefined, (draft) =>
              draft.filter((user) => user.id !== id),
            ),
          );
      },
      invalidatesTags: (_r, _e, id) => [{ type: "User", id }],
    }),

    /* --------------------------------
     * Enable / Disable user
     * -------------------------------- */
    toggleUser: builder.mutation<ToggleUserResult, { id: string; enabled: boolean }>({
      query: ({ id, enabled }) => ({
        url: API.admin.users.toggle(id),
        method: "PATCH",
        body: { enabled },
        credentials: "include",
      }),
      // Enabling someone who never set a password emails them the link.
      transformResponse: (
        res: ApiEnvelope<ToggleUserResult> | null | undefined,
        _meta,
        { enabled },
      ): ToggleUserResult => ({
        enabled: res?.data?.enabled ?? enabled,
        onboardingEmail: res?.data?.onboardingEmail,
      }),
      async onQueryStarted({ id }, { dispatch, queryFulfilled }) {
        const { data } = await queryFulfilled.catch(() => ({ data: null }));
        if (!data) return;
        dispatch(
          patchListedUser(id, (user) => {
            user.enabled = data.enabled;
            user.isActive = data.enabled;
          }),
        );
      },
      invalidatesTags: (_r, _e, { id }) => [{ type: "User", id }],
    }),

    /* --------------------------------
     * Get user client roles (ADMIN)
     * GET /admin/users/:id/client-roles
     * -------------------------------- */
    getUserClientRoles: builder.query<UserClientRoleAssignment[], string>({
      query: (userId) => ({
        url: `${API.admin.base}/users/${userId}/client-roles`,
        credentials: "include",
      }),

      transformResponse: (res: ApiEnvelope<UserClientRoleAssignment[]>) => res.data,

      providesTags: (result, _, userId) =>
        result
          ? [
              ...result.map((r) => ({
                type: "UserClientRole" as const,
                id: `${userId}-${r.id}`,
              })),
              { type: "UserClientRole", id: `LIST-${userId}` },
            ]
          : [{ type: "UserClientRole", id: `LIST-${userId}` }],
    }),

    /* --------------------------------
     * Get user client roles for a client (ADMIN)
     * -------------------------------- */
    getUserClientRolesForClient: builder.query<ClientRole[], { userId: string; clientId: string }>({
      query: ({ userId, clientId }) => ({
        url: API.admin.users.clientRoles.list(userId, clientId),
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<ClientRole[]>) => res.data,
      providesTags: (_r, _e, { userId, clientId }) => [
        { type: "UserClientRole", id: `${userId}-${clientId}` },
      ],
    }),

    /* --------------------------------
     * Update user client roles (ADMIN – bulk)
     * -------------------------------- */
    updateUserClientRoles: builder.mutation<
      void,
      { userId: string; clientId: string; clientUuid: string; roles: string[] }
    >({
      query: ({ userId, clientId, clientUuid, roles }) => ({
        url: API.admin.users.clientRoles.update(userId),
        method: "PUT",
        body: {
          clientId,
          clientUuid,
          roles,
        },
        credentials: "include",
      }),

      invalidatesTags: (_r, _e, { userId, clientUuid }) => [
        {
          type: "UserClientRole",
          id: `${userId}-${clientUuid}`,
        },
        { type: "UserClientRole", id: `LIST-${userId}` },
        { type: "User", id: userId },
        // The applications column; the user list itself carries no roles.
        { type: "User", id: "LIST" },
      ],
    }),
  }),
});

/** Changes one row of the cached user list, if the list is loaded. */
function patchListedUser(id: string, change: (user: User) => void) {
  return usersApi.util.updateQueryData("listUsers", undefined, (draft) => {
    const user = draft.find((item) => item.id === id);
    if (user) change(user);
  });
}

export const {
  useListUserDirectoryQuery,
  useListAccountRequestsQuery,
  useGetAccountRequestChoicesQuery,
  useApproveAccountRequestMutation,
  useRejectAccountRequestMutation,
  usePreviewUserImportMutation,
  useListUserImportJobsQuery,
  useGetUserImportJobQuery,
  useRetryUserImportJobMutation,
  useLazyDownloadUserImportResultsQuery,
  useImportUsersMutation,
  useListUsersQuery,
  useListWorkAreaUserIdsQuery,
  useListUserApplicationsQuery,
  useListUserWorkAreasQuery,
  useGetUserQuery,
  useCreateUserMutation,
  useUpdateUserMutation,
  useResetUserPasswordMutation,
  useDeleteUserMutation,
  useSendUserEmailMutation,
  useListUserSessionsQuery,
  useEndUserSessionMutation,
  useSignOutUserMutation,
  useToggleUserMutation,
} = usersApi;

// Nothing in the portal calls these: roles are read and given through the
// user access API in @moh-sso/rbac (useGetUserAccessProfileQuery,
// useUpdateUserAccessMutation). Kept until the next major version.
/** @deprecated Use the user access API in @moh-sso/rbac. */
export const useGetUserClientRolesQuery = usersApi.useGetUserClientRolesQuery;
/** @deprecated Use the user access API in @moh-sso/rbac. */
export const useGetUserClientRolesForClientQuery = usersApi.useGetUserClientRolesForClientQuery;
/** @deprecated Use the user access API in @moh-sso/rbac. */
export const useUpdateUserClientRolesMutation = usersApi.useUpdateUserClientRolesMutation;
