import {
  useSurveillanceRecovery,
  SurveillanceUnavailableNotice,
} from "./surveillance-availability";
import { PageLoading, PageShell, PermissionGuard, PERMISSIONS } from "@moh-sso/framework";
import { InlineLoading } from "@carbon/react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import type { Feature, FeatureCollection, GeoJsonProperties, Geometry } from "geojson";

import { districtKey } from "./surveillance-geography";
import { useCompletedEpiWeeks } from "./surveillance-weeks";

import SurveillanceFilters from "./surveillance-filters.component";
import SurveillanceTiles from "./surveillance-tiles.component";
import SurveillancePanels from "./surveillance-panel.component";
import SurveillanceUgandaMap from "./surveillance-uganda-map.component";
import "./surveillance.scss";

import {
  useGetGeoJsonQuery,
  useListAlertsQuery,
  useListDiseasesQuery,
  useListDistrictsByRegionQuery,
  useListDistrictsQuery,
  useGetFacilityWeeklyMetricsSummaryQuery,
  useListRegionsQuery,
  useListSubcountiesByDistrictQuery,
  useListWeeklyStatusesDetailedQuery,
  useListWeeklyStatusesQuery,
} from "../api";

type FilterOption = {
  value: string;
  label: string;
};

type GenericFeatureCollection = FeatureCollection<Geometry, GeoJsonProperties>;

const EMPTY_LIST: never[] = [];
// The "All" options are constants: a searchable dropdown resets its text when its
// selected option is a new object, which would wipe what the user is typing.
const ALL_REGIONS: FilterOption = { value: "", label: "All regions" };
const ALL_DISTRICTS: FilterOption = { value: "", label: "All districts" };
const ALL_SUBCOUNTIES: FilterOption = { value: "", label: "All sub-counties" };

const EMPTY_FEATURE_COLLECTION: GenericFeatureCollection = {
  type: "FeatureCollection",
  features: [],
};

function slugifyDiseaseName(name: string) {
  return name.trim().toLowerCase().replace(/\s+/g, "-");
}

function normalize(value: unknown): string {
  if (typeof value !== "string") {
    return "";
  }

  return value.trim().toLowerCase();
}

function asFeatureCollection(value: unknown): GenericFeatureCollection {
  if (
    value &&
    typeof value === "object" &&
    "type" in value &&
    (value as { type?: string }).type === "FeatureCollection" &&
    "features" in value &&
    Array.isArray((value as { features?: unknown[] }).features)
  ) {
    return value as GenericFeatureCollection;
  }

  return EMPTY_FEATURE_COLLECTION;
}

function getDistrictFeatureName(properties?: GeoJsonProperties | null): string {
  if (!properties) {
    return "";
  }

  return districtKey(
    properties.District ??
      properties.district ??
      properties.district_name ??
      properties.name ??
      properties.DISTRICT ??
      "",
  );
}

function getSubcountyFeatureName(properties?: GeoJsonProperties | null): string {
  if (!properties) {
    return "";
  }

  return normalize(
    properties.Subcounty ??
      properties.sname2019 ??
      properties.subcounty ??
      properties.sub_county ??
      properties.subcounty_name ??
      properties.name ??
      properties.SCOUNTY ??
      "",
  );
}

function filterFeatureCollection(
  collection: GenericFeatureCollection,
  predicate: (feature: Feature<Geometry, GeoJsonProperties>) => boolean,
): GenericFeatureCollection {
  return {
    ...collection,
    features: collection.features.filter(predicate),
  };
}

function SurveillanceAccessDenied() {
  return (
    <div className="surveillance-dashboard-page">
      <div className="surveillance-dashboard-page__header">
        <div className="surveillance-dashboard-page__hero">
          <div className="surveillance-dashboard-page__hero-main">
            <div className="surveillance-dashboard-page__hero-copy">
              <h1 className="surveillance-dashboard-page__title">Access denied</h1>
              <p className="surveillance-dashboard-page__subtitle">
                You need surveillance read access to view this workspace.
              </p>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

function SurveillanceDashboardContent() {
  const navigate = useNavigate();

  const [selectedWeekId, setSelectedWeekId] = useState("");
  const [selectedRegionId, setSelectedRegionId] = useState("");
  const [selectedDistrictId, setSelectedDistrictId] = useState("");
  const [selectedSubCountyId, setSelectedSubCountyId] = useState("");

  const {
    weeks,
    defaultWeek,
    isLoading: weeksLoading,
    queries: weekQueries,
  } = useCompletedEpiWeeks();

  const diseasesQuery = useListDiseasesQuery();
  const { data: diseasesResponse, isLoading: diseasesLoading } = diseasesQuery;

  const regionsQuery = useListRegionsQuery();
  const { data: regionsResponse, isLoading: regionsReferenceLoading } = regionsQuery;

  // Every district with its region, so a click on the national map can drill down.
  const allDistrictsQuery = useListDistrictsQuery();
  const { data: allDistrictsResponse } = allDistrictsQuery;

  const districtsQuery = useListDistrictsByRegionQuery(selectedRegionId, {
    skip: !selectedRegionId,
  });
  const { currentData: districtsResponse, isLoading: districtsReferenceLoading } = districtsQuery;

  const subcountiesQuery = useListSubcountiesByDistrictQuery(selectedDistrictId, {
    skip: !selectedDistrictId,
  });
  const { currentData: subcountiesResponse, isLoading: subcountiesReferenceLoading } =
    subcountiesQuery;

  const { data: districtsGeoJsonResponse, isLoading: districtsGeoJsonLoading } =
    useGetGeoJsonQuery("geo_districts");

  // Sub-county boundaries are a large file and only drawn inside a district.
  const { data: subcountiesGeoJsonResponse, isLoading: subcountiesGeoJsonLoading } =
    useGetGeoJsonQuery("geo_subcounties", { skip: !selectedDistrictId });

  const { data: waterGeoJsonResponse, isLoading: waterGeoJsonLoading } =
    useGetGeoJsonQuery("geo_water");

  const diseases = Array.isArray(diseasesResponse) ? diseasesResponse : EMPTY_LIST;

  const regions = Array.isArray(regionsResponse) ? regionsResponse : EMPTY_LIST;

  const districts = Array.isArray(districtsResponse) ? districtsResponse : EMPTY_LIST;

  const allDistricts = Array.isArray(allDistrictsResponse) ? allDistrictsResponse : EMPTY_LIST;

  const subcounties = Array.isArray(subcountiesResponse) ? subcountiesResponse : EMPTY_LIST;

  const districtGeoJson = useMemo(
    () => asFeatureCollection(districtsGeoJsonResponse),
    [districtsGeoJsonResponse],
  );

  const subcountyGeoJson = useMemo(
    () => asFeatureCollection(subcountiesGeoJsonResponse),
    [subcountiesGeoJsonResponse],
  );

  const waterGeoJson = useMemo(
    () => asFeatureCollection(waterGeoJsonResponse),
    [waterGeoJsonResponse],
  );

  const weeklyStatusParams = useMemo(() => {
    if (!selectedWeekId) {
      return undefined;
    }

    return {
      epiWeekID: selectedWeekId,
      regionID: selectedRegionId || undefined,
      districtID: selectedDistrictId || undefined,
      subCountyID: selectedSubCountyId || undefined,
    };
  }, [selectedWeekId, selectedRegionId, selectedDistrictId, selectedSubCountyId]);

  const statusesQuery = useListWeeklyStatusesQuery(weeklyStatusParams, {
    skip: !selectedWeekId,
  });
  const { data: weeklyStatusesResponse, isFetching: weeklyStatusesLoading } = statusesQuery;

  const detailedStatusesQuery = useListWeeklyStatusesDetailedQuery(weeklyStatusParams, {
    skip: !selectedWeekId,
  });
  const { data: weeklyStatusesDetailedResponse, isFetching: weeklyStatusesDetailedLoading } =
    detailedStatusesQuery;

  // Per-area totals and the facility ranking for the selected area, summed by
  // the backend rather than downloading every facility row of the week.
  const metricsSummaryParams = useMemo(
    () =>
      selectedWeekId
        ? {
            epiWeekID: selectedWeekId,
            regionID: selectedRegionId || undefined,
            districtID: selectedDistrictId || undefined,
            subCountyID: selectedSubCountyId || undefined,
          }
        : undefined,
    [selectedWeekId, selectedRegionId, selectedDistrictId, selectedSubCountyId],
  );
  const metricsQuery = useGetFacilityWeeklyMetricsSummaryQuery(
    metricsSummaryParams ?? { epiWeekID: "" },
    { skip: !metricsSummaryParams },
  );
  const {
    currentData: metricsSummary,
    isFetching: facilitiesLoading,
    isError: facilitiesError,
  } = metricsQuery;

  const alertsParams = useMemo(
    () => (selectedWeekId ? { epiWeekID: selectedWeekId } : undefined),
    [selectedWeekId],
  );
  const alertsQuery = useListAlertsQuery(alertsParams, { skip: !selectedWeekId });
  const { data: alertsResponse, isFetching: alertsLoading } = alertsQuery;

  const weeklyStatuses = Array.isArray(weeklyStatusesResponse)
    ? weeklyStatusesResponse
    : EMPTY_LIST;

  const weeklyStatusesDetailed = Array.isArray(weeklyStatusesDetailedResponse)
    ? weeklyStatusesDetailedResponse
    : EMPTY_LIST;

  const alerts = Array.isArray(alertsResponse) ? alertsResponse : EMPTY_LIST;

  useEffect(() => {
    if (!selectedWeekId && defaultWeek) {
      setSelectedWeekId(defaultWeek.id);
    }
  }, [defaultWeek, selectedWeekId]);

  // A narrower selection is cleared together with the wider one it belongs to.
  const handleRegionChange = useCallback((regionId: string) => {
    setSelectedRegionId(regionId);
    setSelectedDistrictId("");
    setSelectedSubCountyId("");
  }, []);

  // Without a region, the district list holds every district: choosing one
  // selects its region too.
  const handleDistrictChange = useCallback(
    (districtId: string) => {
      const regionId = allDistricts.find((item) => item.id === districtId)?.region_id;
      if (districtId && regionId && regionId !== selectedRegionId) {
        setSelectedRegionId(regionId);
      }
      setSelectedDistrictId(districtId);
      setSelectedSubCountyId("");
    },
    [allDistricts, selectedRegionId],
  );

  const loading =
    weeksLoading ||
    diseasesLoading ||
    regionsReferenceLoading ||
    districtsReferenceLoading ||
    subcountiesReferenceLoading ||
    districtsGeoJsonLoading ||
    subcountiesGeoJsonLoading ||
    waterGeoJsonLoading ||
    weeklyStatusesLoading ||
    weeklyStatusesDetailedLoading ||
    facilitiesLoading ||
    alertsLoading;

  const selectedWeek = useMemo(
    () => weeks.find((week) => week.id === selectedWeekId),
    [weeks, selectedWeekId],
  );

  const epiWeekOptions: FilterOption[] = useMemo(
    () =>
      weeks.map((week) => ({
        value: week.id,
        label:
          week.epi_year && week.epi_week
            ? `${week.epi_year} - Week ${week.epi_week}`
            : `Week ${week.epi_week ?? ""}`,
      })),
    [weeks],
  );

  const regionOptions: FilterOption[] = useMemo(
    () => [
      ALL_REGIONS,
      ...regions.map((item) => ({
        value: item.id,
        label: item.name,
      })),
    ],
    [regions],
  );

  const districtOptions: FilterOption[] = useMemo(
    () => [
      ALL_DISTRICTS,
      // From the full list, so a district chosen without a region stays listed
      // while its region's own district list loads.
      ...(allDistricts.length
        ? allDistricts.filter((item) => !selectedRegionId || item.region_id === selectedRegionId)
        : districts
      ).map((item) => ({
        value: item.id,
        label: item.name,
      })),
    ],
    [selectedRegionId, districts, allDistricts],
  );

  const subCountyOptions: FilterOption[] = useMemo(
    () => [
      ALL_SUBCOUNTIES,
      ...subcounties.map((item) => ({
        value: item.id,
        label: item.name,
      })),
    ],
    [subcounties],
  );

  // The tiles show the statuses of the selected area itself. The statuses of the
  // areas inside it (a district's sub-counties, say) colour the map instead.
  const filteredWeeklyStatuses = useMemo(() => {
    return weeklyStatuses.filter((item) => {
      if (selectedWeekId && item.epi_week_id !== selectedWeekId) {
        return false;
      }
      if (selectedSubCountyId) {
        return item.sub_county_id === selectedSubCountyId;
      }
      if (selectedDistrictId) {
        return item.district_id === selectedDistrictId && !item.sub_county_id;
      }
      if (selectedRegionId) {
        return item.region_id === selectedRegionId && !item.district_id;
      }
      return !item.region_id;
    });
  }, [weeklyStatuses, selectedWeekId, selectedRegionId, selectedDistrictId, selectedSubCountyId]);

  const filteredWeeklyStatusesDetailed = useMemo(() => {
    return weeklyStatusesDetailed.filter((item) => {
      const matchesWeek = !selectedWeekId || item.epi_week_id === selectedWeekId;

      const matchesRegion = !selectedRegionId || item.region_id === selectedRegionId;

      const matchesDistrict = !selectedDistrictId || item.district_id === selectedDistrictId;

      const matchesSubCounty = !selectedSubCountyId || item.sub_county_id === selectedSubCountyId;

      return matchesWeek && matchesRegion && matchesDistrict && matchesSubCounty;
    });
  }, [
    weeklyStatusesDetailed,
    selectedWeekId,
    selectedRegionId,
    selectedDistrictId,
    selectedSubCountyId,
  ]);

  const filteredAlerts = useMemo(() => {
    const selectedDistrictName = districts.find(
      (district) => district.id === selectedDistrictId,
    )?.name;

    return alerts.filter((item) => {
      const matchesWeek = !selectedWeekId || item.epi_week_id === selectedWeekId;

      const matchesDistrict =
        !selectedDistrictId ||
        String(item.district_id ?? "") === selectedDistrictId ||
        normalize(item.district_name) === normalize(selectedDistrictName);

      return matchesWeek && matchesDistrict;
    });
  }, [alerts, selectedWeekId, selectedDistrictId, districts]);

  const diseaseNameById = useMemo(() => {
    return new Map(diseases.map((disease) => [disease.id, disease.name]));
  }, [diseases]);

  const handleOpenDisease = useCallback(
    (diseaseSlug: string) => {
      const params = new URLSearchParams();

      if (selectedWeekId) {
        params.set("weekId", selectedWeekId);
      }

      if (selectedRegionId) {
        params.set("regionId", selectedRegionId);
      }

      if (selectedDistrictId) {
        params.set("districtId", selectedDistrictId);
      }

      if (selectedSubCountyId) {
        params.set("subCountyId", selectedSubCountyId);
      }

      navigate({
        pathname: `/${encodeURIComponent(diseaseSlug)}`,
        search: params.toString() ? `?${params.toString()}` : "",
      });
    },
    [navigate, selectedWeekId, selectedRegionId, selectedDistrictId, selectedSubCountyId],
  );

  const createStatusTile = useCallback(
    (title: string, status: "MAROON" | "RED" | "YELLOW" | "GREEN") => {
      const names = Array.from(
        new Set(
          filteredWeeklyStatuses
            .filter((item) => item.status === status && item.disease_id)
            .map((item) => diseaseNameById.get(String(item.disease_id)))
            .filter((name): name is string => Boolean(name?.trim())),
        ),
      );

      return {
        title,
        total: names.length,
        items: names.slice(0, 6).map((name) => ({
          label: name,
          onClick: () => handleOpenDisease(slugifyDiseaseName(name)),
        })),
      };
    },
    [filteredWeeklyStatuses, diseaseNameById, handleOpenDisease],
  );

  const immediateActionTile = useMemo(
    () => createStatusTile("Immediate Action", "MAROON"),
    [createStatusTile],
  );

  const takeActionTile = useMemo(() => createStatusTile("Take Action", "RED"), [createStatusTile]);

  const alertTile = useMemo(() => createStatusTile("Alert", "YELLOW"), [createStatusTile]);

  const watchTile = useMemo(() => createStatusTile("Watch", "GREEN"), [createStatusTile]);

  const regionDistrictNames = useMemo(() => {
    return new Set(districts.map((district) => districtKey(district.name)).filter(Boolean));
  }, [districts]);

  const districtSubcountyNames = useMemo(() => {
    return new Set(subcounties.map((subcounty) => normalize(subcounty.name)).filter(Boolean));
  }, [subcounties]);

  const activeMap = useMemo(() => {
    if (selectedDistrictId && subcountiesGeoJsonLoading) {
      return {
        geoJson: EMPTY_FEATURE_COLLECTION,
        level: "subcounty" as const,
        fallback: false,
        unmapped: false,
        unlinked: false,
      };
    }
    if (selectedDistrictId) {
      const districtName = districtKey(
        (
          districts.find((item) => item.id === selectedDistrictId) ??
          allDistricts.find((item) => item.id === selectedDistrictId)
        )?.name,
      );
      const subcountyBoundaries = filterFeatureCollection(
        subcountyGeoJson,
        (feature) => getDistrictFeatureName(feature.properties) === districtName,
      );
      const linked = subcountyBoundaries.features.filter((feature) =>
        districtSubcountyNames.has(getSubcountyFeatureName(feature.properties)),
      ).length;
      // Sub-county shapes are coloured only where a reporting sub-county has the
      // same name. If none has, the district's own status is the only one to show.
      if (linked > 0) {
        return {
          geoJson: subcountyBoundaries,
          level: "subcounty" as const,
          fallback: false,
          unmapped: false,
          unlinked: linked < subcountyBoundaries.features.length,
        };
      }
      // Wait for the district's reporting sub-counties before concluding none is linked.
      if (subcountyBoundaries.features.length && subcountiesResponse !== undefined) {
        return {
          geoJson: filterFeatureCollection(
            districtGeoJson,
            (feature) => getDistrictFeatureName(feature.properties) === districtName,
          ),
          level: "district" as const,
          fallback: false,
          unmapped: true,
          unlinked: false,
        };
      }
      if (subcountyBoundaries.features.length) {
        return {
          geoJson: subcountyBoundaries,
          level: "subcounty" as const,
          fallback: false,
          unmapped: false,
          unlinked: false,
        };
      }
      return {
        geoJson: filterFeatureCollection(
          districtGeoJson,
          (feature) => getDistrictFeatureName(feature.properties) === districtName,
        ),
        level: "district" as const,
        fallback: true,
        unmapped: false,
        unlinked: false,
      };
    }
    return {
      geoJson: selectedRegionId
        ? filterFeatureCollection(districtGeoJson, (feature) =>
            regionDistrictNames.has(getDistrictFeatureName(feature.properties)),
          )
        : districtGeoJson,
      level: "district" as const,
      fallback: false,
      unmapped: false,
      unlinked: false,
    };
  }, [
    selectedDistrictId,
    subcountiesGeoJsonLoading,
    selectedRegionId,
    districts,
    allDistricts,
    districtGeoJson,
    subcountyGeoJson,
    districtSubcountyNames,
    subcountiesResponse,
    regionDistrictNames,
  ]);

  const activeMapLevel = activeMap.level;

  const activeWaterGeoJson = useMemo<GenericFeatureCollection>(() => {
    if (activeMapLevel === "subcounty") {
      return EMPTY_FEATURE_COLLECTION;
    }

    return waterGeoJson;
  }, [activeMapLevel, waterGeoJson]);

  // Clicking a district opens it, from the national map too: its region is
  // selected with it, and the map switches to the district's sub-counties.
  const handleMapDistrictSelect = useCallback(
    (districtName: string) => {
      const key = districtKey(districtName);
      const match =
        districts.find((item) => districtKey(item.name) === key) ??
        allDistricts.find((item) => districtKey(item.name) === key);

      if (!match) {
        return;
      }
      if (match.region_id && match.region_id !== selectedRegionId) {
        setSelectedRegionId(match.region_id);
      }
      setSelectedDistrictId(match.id);
      setSelectedSubCountyId("");
    },
    [districts, allDistricts, selectedRegionId],
  );

  const handleMapSubcountySelect = useCallback(
    (subcountyName: string) => {
      const match = subcounties.find((item) => normalize(item.name) === normalize(subcountyName));

      if (match) {
        setSelectedSubCountyId(match.id);
      }
    },
    [subcounties],
  );

  const unavailable = useSurveillanceRecovery([
    ...weekQueries,
    diseasesQuery,
    regionsQuery,
    allDistrictsQuery,
    districtsQuery,
    subcountiesQuery,
    statusesQuery,
    detailedStatusesQuery,
    metricsQuery,
    alertsQuery,
  ]);

  if (unavailable) {
    return (
      <PageShell title="Surveillance Dashboard">
        <SurveillanceUnavailableNotice />
      </PageShell>
    );
  }

  if (weeksLoading || diseasesLoading || regionsReferenceLoading) {
    return <PageLoading description="Loading surveillance data..." />;
  }

  return (
    <div className="surveillance-dashboard-page">
      <PageShell
        title="Surveillance Dashboard"
        subtitle="This dashboard presents surveillance suspected cases for Uganda's priority diseases to act as an early warning for alerts requiring action to be taken. The following diseases are being monitored on this dashboard: Viral Hemorrhagic fevers, Anthrax, Plague, Malaria, Chikungunya, Human influenza due to a new subtype, Dengue fever, Yellow fever, Polio, Meningococcal Meningitis, Shigella, Measles, Guinea worm, Leprosy, Lymphatic Filariasis, Schistosomiasis, Trachoma, Rabies, Maternal, Perinatal deaths and Mpox."
        actions={loading ? <InlineLoading description="Loading surveillance data..." /> : undefined}
      >
        <section className="surveillance-dashboard-page__section">
          <SurveillanceFilters
            epiWeek={selectedWeekId}
            region={selectedRegionId}
            district={selectedDistrictId}
            subCounty={selectedSubCountyId}
            epiWeekOptions={epiWeekOptions}
            regionOptions={regionOptions}
            districtOptions={districtOptions}
            subCountyOptions={subCountyOptions}
            onEpiWeekChange={setSelectedWeekId}
            onRegionChange={handleRegionChange}
            onDistrictChange={handleDistrictChange}
            onSubCountyChange={setSelectedSubCountyId}
          />
        </section>

        <section className="surveillance-dashboard-page__section">
          <SurveillanceTiles
            immediateAction={immediateActionTile}
            takeAction={takeActionTile}
            alert={alertTile}
            watch={watchTile}
            loading={weeksLoading || diseasesLoading || weeklyStatusesLoading}
          />
        </section>

        <section className="surveillance-dashboard-page__section">
          <SurveillancePanels
            selectedWeekId={selectedWeek?.id}
            selectedWeek={{
              id: selectedWeek?.id,
              year: selectedWeek?.epi_year,
              week: selectedWeek?.epi_week,
            }}
            regionId={selectedRegionId}
            districtId={selectedDistrictId}
            subCountyId={selectedSubCountyId}
            weeklyStatusesDetailed={filteredWeeklyStatusesDetailed}
            topFacilities={metricsSummary?.top_facilities}
            alerts={filteredAlerts}
            loading={loading}
            facilitiesLoading={facilitiesLoading}
            alertsLoading={alertsLoading}
            mapContent={
              <SurveillanceUgandaMap
                geoJson={activeMap.geoJson}
                boundaryNotice={
                  activeMap.fallback
                    ? "Sub-county boundaries are unavailable for this district. Showing the district boundary instead."
                    : activeMap.unmapped
                      ? "Sub-county flags are not available for this district yet: its facilities are not linked to sub-counties. Showing the district's status instead."
                      : activeMap.unlinked
                        ? "Some geographic sub-counties are not yet linked to reporting locations. Only matched sub-county status records are coloured."
                        : undefined
                }
                waterGeoJson={activeWaterGeoJson}
                mapLevel={activeMapLevel}
                weeklyStatuses={filteredWeeklyStatusesDetailed}
                metricsSummary={metricsSummary}
                boundariesLoading={
                  districtsGeoJsonLoading ||
                  (Boolean(selectedDistrictId) && subcountiesGeoJsonLoading)
                }
                metricsLoading={facilitiesLoading}
                metricsError={facilitiesError}
                selectedWeek={{
                  id: selectedWeek?.id,
                  year: selectedWeek?.epi_year,
                  week: selectedWeek?.epi_week,
                }}
                onDistrictSelect={handleMapDistrictSelect}
                onSubCountySelect={handleMapSubcountySelect}
              />
            }
          />
        </section>
      </PageShell>
    </div>
  );
}

export default function SurveillanceDashboardPage() {
  return (
    <PermissionGuard
      permission={PERMISSIONS.surveillanceRead}
      fallback={<SurveillanceAccessDenied />}
    >
      <SurveillanceDashboardContent />
    </PermissionGuard>
  );
}
