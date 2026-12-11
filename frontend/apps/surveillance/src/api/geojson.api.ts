import { baseApi } from "@moh-sso/framework";

type ApiEnvelope<T> = {
  success: boolean;
  data: T;
};

type GeoJsonObject = GeoJSON.FeatureCollection | GeoJSON.Feature;

export const geojsonApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getGeoJson: builder.query<GeoJsonObject, "geo_water" | "geo_districts" | "geo_subcounties">({
      query: (name) => ({
        url: `/geojson/${name}`,
        method: "GET",
        params: name === "geo_subcounties" ? { version: "ubos-nphc-2024-v1" } : undefined,
      }),
      transformResponse: (response: ApiEnvelope<GeoJsonObject> | GeoJsonObject) =>
        "data" in response ? response.data : response,
      providesTags: (_result, _error, name) => [{ type: "GeoJson", id: name }],
    }),
  }),
  overrideExisting: false,
});

export const { useGetGeoJsonQuery, useLazyGetGeoJsonQuery } = geojsonApi;
