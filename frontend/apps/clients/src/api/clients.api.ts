import { API, baseApi } from "@moh-sso/framework";
import type { Client, CreateClientPayload, UpdateClientPayload } from "@moh-sso/framework";

/** A sign-in session that used a client. */
export type ClientSession = {
  id: string;
  userId: string;
  username: string;
  ipAddress: string;
  start: number;
  lastAccess: number;
  /** Client IDs the session signed in to. */
  clients: string[];
};

type ApiEnvelope<T> = {
  success: boolean;
  data: T;
};

type UpdateClientRequest = {
  id: string;
  data: UpdateClientPayload;
};

export const clientsApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    /* --------------------------------
     * List clients
     * -------------------------------- */
    listClients: builder.query<Client[], void>({
      query: () => ({
        url: API.clients.list(),
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<Client[]>) => res.data,
      providesTags: (result) =>
        result
          ? [
              ...result.map((client) => ({
                type: "Client" as const,
                id: client.id,
              })),
              { type: "Client", id: "LIST" },
            ]
          : [{ type: "Client", id: "LIST" }],
    }),

    /* --------------------------------
     * Get single client
     * -------------------------------- */
    getClient: builder.query<Client, string>({
      query: (id) => ({
        url: API.clients.byId(id),
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<Client>) => res.data,
      providesTags: (_r, _e, id) => [{ type: "Client", id }],
    }),

    /* --------------------------------
     * Create client
     * -------------------------------- */
    createClient: builder.mutation<Client, CreateClientPayload>({
      query: (body) => ({
        url: API.clients.create(),
        method: "POST",
        body,
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<Client>) => res.data,
      invalidatesTags: [{ type: "Client", id: "LIST" }],
    }),

    /* --------------------------------
     * Update client (general update)
     * -------------------------------- */
    updateClient: builder.mutation<Client, UpdateClientRequest>({
      query: ({ id, data }) => ({
        url: API.clients.update(id),
        method: "PUT",
        body: data,
        credentials: "include",
      }),
      transformResponse: (res: ApiEnvelope<Client>) => res.data,
      invalidatesTags: (_r, _e, { id }) => [
        { type: "Client", id },
        { type: "Client", id: "LIST" },
      ],
    }),

    /* --------------------------------
     * Enable / Disable client
     * PATCH /clients/:id/toggle
     * -------------------------------- */
    toggleClient: builder.mutation<void, { id: string; enabled: boolean }>({
      query: ({ id, enabled }) => ({
        url: `${API.clients.byId(id)}/toggle`,
        method: "PATCH",
        body: { enabled },
        credentials: "include",
      }),
      transformResponse: () => undefined,
      invalidatesTags: (_r, _e, { id }) => [
        { type: "Client", id },
        { type: "Client", id: "LIST" },
      ],
    }),

    /* --------------------------------
     * Sessions that used the client
     * -------------------------------- */
    listClientSessions: builder.query<ClientSession[], string>({
      query: (id) => ({ url: `${API.clients.byId(id)}/sessions`, credentials: "include" }),
      transformResponse: (res: { data: ClientSession[] }) => res.data ?? [],
      providesTags: (_r, _e, id) => [{ type: "Client", id: `sessions:${id}` }],
    }),
    endClientSessions: builder.mutation<
      { ended: number; failed: number; pending?: number },
      string
    >({
      query: (id) => ({
        url: `${API.clients.byId(id)}/logout`,
        method: "POST",
        credentials: "include",
      }),
      transformResponse: (res: { data: { ended: number; failed: number; pending?: number } }) =>
        res.data,
      invalidatesTags: (_r, _e, id) => [{ type: "Client", id: `sessions:${id}` }],
    }),

    /* --------------------------------
     * Rotate secret (confidential clients)
     * -------------------------------- */
    rotateClientSecret: builder.mutation<{ clientId: string; secret: string }, string>({
      query: (id) => ({
        url: `${API.clients.byId(id)}/secret`,
        method: "POST",
        credentials: "include",
      }),
      transformResponse: (res: { data: { clientId: string; secret: string } }) => res.data,
    }),

    /* --------------------------------
     * Delete client
     * -------------------------------- */
    deleteClient: builder.mutation<void, string>({
      query: (id) => ({
        url: API.clients.delete(id),
        method: "DELETE",
        credentials: "include",
      }),
      transformResponse: () => undefined,
      invalidatesTags: (_r, _e, id) => [
        { type: "Client", id },
        { type: "Client", id: "LIST" },
      ],
    }),
  }),
});

export const {
  useListClientsQuery,
  useGetClientQuery,
  useCreateClientMutation,
  useUpdateClientMutation,
  useToggleClientMutation,
  useDeleteClientMutation,
  useRotateClientSecretMutation,
  useListClientSessionsQuery,
  useEndClientSessionsMutation,
} = clientsApi;
