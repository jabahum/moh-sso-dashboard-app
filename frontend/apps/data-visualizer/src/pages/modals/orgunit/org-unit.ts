import { API, baseApi } from "@moh-sso/framework";

export const hierarchyApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    /* --------------------------------
     * List Visualizer Themes
     * GET /visualizer/themes
     * -------------------------------- */
    getHierarchy: builder.query<any, void>({
      query: () => ({
        url: API.visualizer.hierarchy(),
        method: "GET",
        credentials: "include",
      }),
      transformResponse: (response: any) => response?.data,
    }),
  }),
});

export const { useGetHierarchyQuery } = hierarchyApi;
