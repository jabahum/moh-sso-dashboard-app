import {
  useSurveillanceRecovery,
  SurveillanceUnavailableNotice,
} from "../surveillance-availability";
import { Content, Tile, Link, InlineLoading } from "@carbon/react";
import { SearchDropdown } from "../surveillance-search-dropdown";
import { PermissionGuard, PERMISSIONS } from "@moh-sso/framework";
import { useMemo, useState } from "react";
import { useParams, useSearchParams, useHref } from "react-router-dom";

import { DiseaseAlertsTable } from "./surveillance-disease-alerts.component";
import { FacilitiesActionTable } from "./surveillance-facilities-actions.component";
import { FacilityTrendModal } from "./surveillance-facility-trend-modal.component";
import {
  useListAlertsQuery,
  useListDiseasesQuery,
  useListDiseaseWeeklyTrendAggregatedQuery,
  useListFacilityDiseaseMetricsByWeekAndDiseaseQuery,
  useListFacilityDiseaseMetricsTrendQuery,
  useListFacilityIndicatorMetricsTrendQuery,
  useListRegionsQuery,
  useListWeeklyStatusesDetailedQuery,
} from "../../api";
import { useListDocumentsQuery } from "@moh-sso/documents/api";
import type { DocumentResponse } from "@moh-sso/documents/types";
import type { EpiWeek } from "../../types";
import WeeklyCasesChart from "./surveillance-weekly-cases.component";
import { useCompletedEpiWeeks } from "../surveillance-weeks";
import { DiseasePanelExtensions } from "./surveillance-disease-panels.component";
import "./surveillance-details.scss";

function formatDiseaseName(value?: string) {
  if (!value) return "Disease";

  return value
    .split("-")
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(" ");
}

function normalize(value?: string) {
  return String(value ?? "")
    .trim()
    .toLowerCase();
}

type RelevantDocument = {
  id?: string;
  label: string;
  href: string;
  uploaded?: boolean;
  status?: string;
};

type FacilityTrendSelection = {
  facilityId?: string;
  facilityName: string;
  regionId?: string;
  districtId?: string;
  subCountyId?: string;
  diseaseId?: string;
  indicatorId?: string;
  diseaseName?: string;
  indicatorName?: string;
};

const EMPTY_LIST: never[] = [];

function getDocumentSearchBlob(document: DocumentResponse) {
  return [document.original_filename, document.content_type, document.object_key, document.status]
    .filter(Boolean)
    .join(" ")
    .toLowerCase();
}

function DiseaseDetailsAccessDenied() {
  return (
    <Content className="disease-details-page">
      <div className="disease-details-page__header">
        <h1>Access denied</h1>
        <p>You need surveillance read access to view disease details.</p>
      </div>
    </Content>
  );
}

function DiseaseDetailsContent() {
  const { diseaseName } = useParams<{ diseaseName: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  // Cross-application links belong to the portal, outside this router's basename.
  const surveillanceHome = useHref("/");
  const portalBase = surveillanceHome.replace(/\/apps\/dwh\/surveillance\/?$/, "");

  const requestedWeekId = searchParams.get("weekId") ?? "";
  const selectedRegionId = searchParams.get("regionId") ?? "";
  const selectedDistrictId = searchParams.get("districtId") ?? "";
  const selectedSubCountyId = searchParams.get("subCountyId") ?? "";

  const [selectedFacilityTrend, setSelectedFacilityTrend] = useState<FacilityTrendSelection | null>(
    null,
  );
  const [isTrendModalOpen, setIsTrendModalOpen] = useState(false);

  const normalizedDiseaseSlug = normalize(diseaseName).replace(/-/g, " ");
  const title = formatDiseaseName(diseaseName);
  const currentYear = new Date().getFullYear();

  const {
    weeks,
    defaultWeek,
    isLoading: weeksLoading,
    queries: weekQueries,
  } = useCompletedEpiWeeks();
  const diseasesQuery = useListDiseasesQuery();
  const { data: diseasesResponse, isLoading: diseasesLoading } = diseasesQuery;
  const regionsQuery = useListRegionsQuery();
  const { data: regionsResponse, isLoading: regionsLoading } = regionsQuery;
  const { data: documentsResponse, isLoading: documentsLoading } = useListDocumentsQuery();

  const diseases = Array.isArray(diseasesResponse) ? diseasesResponse : EMPTY_LIST;
  const regions = Array.isArray(regionsResponse) ? regionsResponse : EMPTY_LIST;
  const uploadedDocuments = Array.isArray(documentsResponse) ? documentsResponse : EMPTY_LIST;

  const selectedWeek = useMemo(() => {
    if (!weeks.length) return undefined;

    if (requestedWeekId) {
      const requestedWeek = weeks.find((week) => week.id === requestedWeekId);
      if (requestedWeek) {
        return requestedWeek;
      }
    }

    return defaultWeek;
  }, [weeks, defaultWeek, requestedWeekId]);

  const matchedDisease = useMemo(() => {
    return diseases.find((item) => normalize(item.name) === normalizedDiseaseSlug);
  }, [diseases, normalizedDiseaseSlug]);

  const selectedWeekId = selectedWeek?.id ?? "";
  const matchedDiseaseId = matchedDisease?.id ?? "";
  const panelDisease = useMemo(
    () =>
      matchedDisease
        ? { id: String(matchedDisease.id), name: title, slug: diseaseName ?? "" }
        : null,
    [matchedDisease, title, diseaseName],
  );
  const panelWeek = useMemo(
    () =>
      selectedWeek
        ? {
            id: selectedWeek.id,
            year: Number(selectedWeek.epi_year),
            week: Number(selectedWeek.epi_week),
          }
        : null,
    [selectedWeek],
  );

  const baseParams = useMemo(() => {
    if (!selectedWeekId) return undefined;

    return {
      epiWeekID: selectedWeekId,
      diseaseID: matchedDiseaseId || undefined,
    };
  }, [selectedWeekId, matchedDiseaseId]);

  const alertsQuery = useListAlertsQuery(baseParams, {
    skip: !selectedWeekId,
  });
  const { data: alertsResponse, isFetching: alertsLoading, isError: alertsError } = alertsQuery;

  const statusesQuery = useListWeeklyStatusesDetailedQuery(baseParams, {
    skip: !selectedWeekId,
  });
  const { data: weeklyStatusesDetailedResponse, isFetching: weeklyStatusesDetailedLoading } =
    statusesQuery;

  const metricsQuery = useListFacilityDiseaseMetricsByWeekAndDiseaseQuery(
    {
      epiWeekID: selectedWeekId,
      diseaseID: matchedDiseaseId,
    },
    {
      skip: !selectedWeekId || !matchedDiseaseId,
    },
  );
  const {
    data: selectedWeekFacilityMetricsResponse,
    isFetching: facilityMetricsLoading,
    isError: facilityMetricsError,
  } = metricsQuery;

  const weeklyTrendQuery = useListDiseaseWeeklyTrendAggregatedQuery(
    {
      epiYear: Number(selectedWeek?.epi_year ?? currentYear),
      diseaseID: matchedDiseaseId,
      regionID: selectedRegionId || undefined,
      districtID: selectedDistrictId || undefined,
    },
    {
      skip: !matchedDiseaseId || !selectedWeek?.epi_year,
    },
  );
  const {
    data: weeklyTrendResponse,
    isFetching: weeklyTrendLoading,
    isError: weeklyTrendError,
  } = weeklyTrendQuery;

  const alerts = Array.isArray(alertsResponse) ? alertsResponse : EMPTY_LIST;
  const weeklyStatusesDetailed = Array.isArray(weeklyStatusesDetailedResponse)
    ? weeklyStatusesDetailedResponse
    : EMPTY_LIST;
  const facilityMetrics = Array.isArray(selectedWeekFacilityMetricsResponse)
    ? selectedWeekFacilityMetricsResponse
    : EMPTY_LIST;
  const weeklyTrend = Array.isArray(weeklyTrendResponse) ? weeklyTrendResponse : EMPTY_LIST;

  const diseaseNameById = useMemo<Record<string, string>>(() => {
    return Object.fromEntries(diseases.map((item) => [item.id, item.name]));
  }, [diseases]);

  const regionNameById = useMemo<Record<string, string>>(() => {
    const map = new Map<string, string>();

    regions.forEach((item) => {
      map.set(item.id, item.name);
    });

    weeklyStatusesDetailed.forEach((item) => {
      const regionId = item.region_id ? String(item.region_id) : "";
      const regionName = item.region_name ?? "";
      if (regionId && regionName) {
        map.set(regionId, regionName);
      }
    });

    facilityMetrics.forEach((item) => {
      const regionId = String(item.region_id ?? "");
      const regionName = item.region_name ?? "";
      if (regionId && regionName) {
        map.set(regionId, regionName);
      }
    });

    return Object.fromEntries(map.entries());
  }, [regions, weeklyStatusesDetailed, facilityMetrics]);

  const districtNameById = useMemo<Record<string, string>>(() => {
    const map = new Map<string, string>();

    weeklyStatusesDetailed.forEach((item) => {
      const districtId = item.district_id ? String(item.district_id) : "";
      const districtName = item.district_name ?? "";

      if (districtId && districtName) {
        map.set(districtId, districtName);
      }
    });

    facilityMetrics.forEach((item) => {
      const districtId = String(item.district_id ?? "");
      const districtName = item.district_name ?? "";

      if (districtId && districtName) {
        map.set(districtId, districtName);
      }
    });

    alerts.forEach((item) => {
      const districtId = String(item.district_id ?? "");
      const districtName = item.district_name ?? "";

      if (districtId && districtName) {
        map.set(districtId, districtName);
      }
    });

    return Object.fromEntries(map.entries());
  }, [weeklyStatusesDetailed, facilityMetrics, alerts]);

  const districtRegionByDistrictId = useMemo<Record<string, string>>(() => {
    const map = new Map<string, string>();

    weeklyStatusesDetailed.forEach((item) => {
      const districtId = item.district_id ? String(item.district_id) : "";
      const regionId = item.region_id ? String(item.region_id) : "";

      if (districtId && regionId) {
        map.set(districtId, regionId);
      }
    });

    return Object.fromEntries(map.entries());
  }, [weeklyStatusesDetailed]);

  const subCountyNameById = useMemo<Record<string, string>>(() => {
    const map = new Map<string, string>();

    weeklyStatusesDetailed.forEach((item) => {
      const subCountyId = item.sub_county_id ? String(item.sub_county_id) : "";
      const subCountyName = item.sub_county_name ?? "";

      if (subCountyId && subCountyName) {
        map.set(subCountyId, subCountyName);
      }
    });

    facilityMetrics.forEach((item) => {
      const subCountyId = String(item.sub_county_id ?? "");
      const subCountyName = item.sub_county_name ?? "";

      if (subCountyId && subCountyName) {
        map.set(subCountyId, subCountyName);
      }
    });

    return Object.fromEntries(map.entries());
  }, [weeklyStatusesDetailed, facilityMetrics]);

  const loading =
    weeksLoading ||
    diseasesLoading ||
    regionsLoading ||
    documentsLoading ||
    alertsLoading ||
    weeklyStatusesDetailedLoading ||
    facilityMetricsLoading ||
    weeklyTrendLoading;

  const filteredAlerts = useMemo(() => {
    return alerts.filter((item) => {
      if (matchedDiseaseId) {
        return String(item.disease_id ?? "") === matchedDiseaseId;
      }

      const diseaseLabel = normalize(item.disease_name ?? "").replace(/-/g, " ");
      return diseaseLabel.includes(normalizedDiseaseSlug);
    });
  }, [alerts, matchedDiseaseId, normalizedDiseaseSlug]);

  const filteredFacilityMetrics = useMemo(() => {
    return facilityMetrics.filter((item) => {
      const matchesRegion = !selectedRegionId || String(item.region_id ?? "") === selectedRegionId;
      const matchesDistrict =
        !selectedDistrictId || String(item.district_id ?? "") === selectedDistrictId;
      const matchesSubCounty =
        !selectedSubCountyId || String(item.sub_county_id ?? "") === selectedSubCountyId;

      return matchesRegion && matchesDistrict && matchesSubCounty;
    });
  }, [facilityMetrics, selectedRegionId, selectedDistrictId, selectedSubCountyId]);

  const relevantDocuments = useMemo<RelevantDocument[]>(() => {
    const diseaseTerms = Array.from(
      new Set(
        [normalizedDiseaseSlug, title, matchedDisease?.name, diseaseName?.replace(/-/g, " ")]
          .filter(Boolean)
          .map((value) => normalize(String(value))),
      ),
    );

    const matchedUploadedDocs = uploadedDocuments
      .filter((doc) => {
        const haystack = getDocumentSearchBlob(doc);
        return diseaseTerms.some((term) => term && haystack.includes(term));
      })
      .map((doc) => ({
        id: doc.id,
        label: doc.original_filename,
        href: `/apps/utilities/self-service/eservice/document-upload/${doc.id}`,
        uploaded: true,
        status: doc.status,
      }));

    if (matchedUploadedDocs.length > 0) {
      return matchedUploadedDocs;
    }

    return [
      {
        label: `${title} Surveillance Guidelines`,
        href: "/apps/utilities/self-service/eservice/document-upload",
      },
      {
        label: `${title} Data Collection Tools`,
        href: "/apps/utilities/self-service/eservice/document-upload",
      },
    ];
  }, [uploadedDocuments, normalizedDiseaseSlug, title, matchedDisease?.name, diseaseName]);

  const totalCases = useMemo(() => {
    return filteredFacilityMetrics.reduce((sum, item) => sum + Number(item.metric_value ?? 0), 0);
  }, [filteredFacilityMetrics]);

  const facilitiesCount = useMemo(() => {
    const uniqueFacilities = new Set(
      filteredFacilityMetrics
        .map((item) => item.facility_name)
        .filter((value): value is string => Boolean(value?.trim())),
    );

    return uniqueFacilities.size;
  }, [filteredFacilityMetrics]);

  const weeklyChartData = useMemo(() => {
    return weeklyTrend
      .map((item) => ({
        week: Number(item.epi_week ?? 0),
        label:
          item.epi_year && item.epi_week
            ? `${item.epi_year} - Week ${item.epi_week}`
            : `Week ${item.epi_week ?? "--"}`,
        value: Number(item.total_cases ?? 0),
      }))
      .filter((item) => Number(item.week) > 0)
      .sort((a, b) => Number(a.week) - Number(b.week));
  }, [weeklyTrend]);

  const shouldLoadDiseaseTrend =
    isTrendModalOpen &&
    Boolean(selectedFacilityTrend?.facilityId) &&
    Boolean(selectedFacilityTrend?.diseaseId);

  const shouldLoadIndicatorTrend =
    isTrendModalOpen &&
    Boolean(selectedFacilityTrend?.facilityId) &&
    Boolean(selectedFacilityTrend?.indicatorId);

  const diseaseTrendQuery = useListFacilityDiseaseMetricsTrendQuery(
    {
      facilityID: selectedFacilityTrend?.facilityId ?? "",
      diseaseID: selectedFacilityTrend?.diseaseId ?? "",
    },
    {
      skip: !shouldLoadDiseaseTrend,
    },
  );
  const { data: facilityDiseaseTrendResponse, isFetching: facilityDiseaseTrendLoading } =
    diseaseTrendQuery;

  const indicatorTrendQuery = useListFacilityIndicatorMetricsTrendQuery(
    {
      facilityID: selectedFacilityTrend?.facilityId ?? "",
      indicatorID: selectedFacilityTrend?.indicatorId ?? "",
    },
    {
      skip: !shouldLoadIndicatorTrend,
    },
  );
  const { data: facilityIndicatorTrendResponse, isFetching: facilityIndicatorTrendLoading } =
    indicatorTrendQuery;

  const selectedFacilityTrendRows = useMemo(() => {
    if (selectedFacilityTrend?.diseaseId) {
      return Array.isArray(facilityDiseaseTrendResponse) ? facilityDiseaseTrendResponse : [];
    }

    if (selectedFacilityTrend?.indicatorId) {
      return Array.isArray(facilityIndicatorTrendResponse) ? facilityIndicatorTrendResponse : [];
    }

    return [];
  }, [selectedFacilityTrend, facilityDiseaseTrendResponse, facilityIndicatorTrendResponse]);

  const selectedFacilityTrendData = useMemo(() => {
    return selectedFacilityTrendRows
      .map((item) => ({
        week: item.epi_week ?? 0,
        label:
          item.epi_year && item.epi_week
            ? `${item.epi_year} - Week ${item.epi_week}`
            : `Week ${item.epi_week ?? "--"}`,
        value: Number(item.metric_value ?? 0),
      }))
      .filter((item) => Number(item.week) > 0)
      .sort((a, b) => Number(a.week) - Number(b.week));
  }, [selectedFacilityTrendRows]);

  const selectedFacilityTotalCases = useMemo(() => {
    return selectedFacilityTrendRows.reduce((sum, item) => {
      return sum + Number(item.metric_value ?? 0);
    }, 0);
  }, [selectedFacilityTrendRows]);

  const selectedFacilityPeakWeek = useMemo(() => {
    if (!selectedFacilityTrendRows.length) return "--";

    const peak = [...selectedFacilityTrendRows].sort(
      (a, b) => Number(b.metric_value ?? 0) - Number(a.metric_value ?? 0),
    )[0];

    return peak?.epi_week ? `Week ${peak.epi_week}` : "--";
  }, [selectedFacilityTrendRows]);

  const selectedFacilityTrendLoading = facilityDiseaseTrendLoading || facilityIndicatorTrendLoading;

  const trendSubjectLabel =
    selectedFacilityTrend?.diseaseName ?? selectedFacilityTrend?.indicatorName ?? title;

  const handleCloseTrendModal = () => {
    setIsTrendModalOpen(false);
    setSelectedFacilityTrend(null);
  };

  const unavailable = useSurveillanceRecovery([
    ...weekQueries,
    diseasesQuery,
    regionsQuery,
    alertsQuery,
    statusesQuery,
    metricsQuery,
    weeklyTrendQuery,
    diseaseTrendQuery,
    indicatorTrendQuery,
  ]);

  if (unavailable) {
    return (
      <Content className="disease-details-page">
        <h1>{title}</h1>
        <SurveillanceUnavailableNotice />
      </Content>
    );
  }

  return (
    <Content className="disease-details-page">
      <header className="disease-details-page__header">
        <div>
          <p className="disease-details-page__eyebrow">Disease surveillance</p>
          <h1>{title}</h1>
          <p>Monitor weekly reports, review alerts, and follow up with reporting facilities.</p>
        </div>
        <SearchDropdown<EpiWeek>
          id="disease-reporting-week"
          label="Reporting week"
          placeholder={weeks.length ? "Search weeks" : "No reporting weeks"}
          size="sm"
          items={weeks}
          selectedItem={selectedWeek}
          itemToString={(week) => (week ? `Week ${week.epi_week}, ${week.epi_year}` : "")}
          disabled={weeksLoading || !weeks.length}
          onChange={(week) => {
            if (!week) return;
            const next = new URLSearchParams(searchParams);
            next.set("weekId", week.id);
            setSearchParams(next);
          }}
        />
      </header>
      {loading ? <InlineLoading description="Loading disease details..." /> : null}

      <dl className="disease-details-page__stats">
        <div>
          <dt>Reported cases this week</dt>
          <dd>
            {loading || facilityMetricsError
              ? "—"
              : filteredFacilityMetrics.length
                ? totalCases.toLocaleString()
                : "—"}
          </dd>
        </div>
        <div>
          <dt>Reporting facilities</dt>
          <dd>{loading || facilityMetricsError ? "—" : facilitiesCount.toLocaleString()}</dd>
        </div>
        <div>
          <dt>Disease alerts this week</dt>
          <dd>{loading || alertsError ? "—" : filteredAlerts.length.toLocaleString()}</dd>
        </div>
      </dl>
      {facilityMetricsError ? (
        <p role="alert" className="disease-details-page__notice">
          Facility reports could not be loaded. Please try again.
        </p>
      ) : !loading && !filteredFacilityMetrics.length ? (
        <p className="disease-details-page__notice">
          No facility reports for the selected week and location. Select another reporting week to
          review available reports.
        </p>
      ) : null}

      <div className="disease-details-page__grid">
        <Tile className="disease-details-page__tile">
          <h2>Weekly case trend</h2>
          <p className="disease-details-page__context">
            {selectedWeek?.epi_year ?? currentYear} · Reported cases by epidemiological week
          </p>
          {weeklyTrendError ? (
            <p role="alert">The weekly trend could not be loaded. Please try again.</p>
          ) : weeklyChartData.length ? (
            <WeeklyCasesChart diseaseName={title} data={weeklyChartData} showTitle={false} />
          ) : !weeklyTrendLoading ? (
            <p className="disease-details-page__placeholder">
              No weekly reports available for this year and location.
            </p>
          ) : null}
        </Tile>
        <aside className="disease-details-page__aside" aria-label="Disease resources and alerts">
          <Tile className="disease-details-page__tile">
            <h2>Disease alerts</h2>
            {alertsError ? (
              <p role="alert">Disease alerts could not be loaded. Please try again.</p>
            ) : (
              <DiseaseAlertsTable
                alerts={filteredAlerts}
                diseaseName={title}
                loading={loading}
                districtNameById={districtNameById}
                regionNameById={regionNameById}
                diseaseNameById={diseaseNameById}
                districtRegionByDistrictId={districtRegionByDistrictId}
              />
            )}
          </Tile>
          <Tile className="disease-details-page__tile">
            <h2>Relevant documents</h2>
            <ul className="disease-details-page__links">
              {relevantDocuments.map((doc) => (
                <li key={doc.id ?? doc.label}>
                  <Link href={`${portalBase}${doc.href}`}>{doc.label}</Link>
                  {doc.uploaded && doc.status ? (
                    <span className="disease-details-page__link-status">({doc.status})</span>
                  ) : null}
                </li>
              ))}
            </ul>
          </Tile>
          <DiseasePanelExtensions
            disease={panelDisease}
            epiWeek={panelWeek}
            regionId={selectedRegionId}
            districtId={selectedDistrictId}
            subCountyId={selectedSubCountyId}
          />
        </aside>
      </div>

      <div className="disease-details-page__bottom">
        <Tile className="disease-details-page__tile">
          <div className="disease-details-page__section">
            <h2>Facility follow-up</h2>
            {facilityMetricsError ? (
              <p>Unable to display facility follow-up.</p>
            ) : (
              <FacilitiesActionTable
                loading={facilityMetricsLoading}
                facilityMetrics={filteredFacilityMetrics}
                regionId={selectedRegionId}
                districtId={selectedDistrictId}
                subCountyId={selectedSubCountyId}
                regionNameById={regionNameById}
                districtNameById={districtNameById}
                subCountyNameById={subCountyNameById}
                onViewFacilityTrend={(payload) => {
                  setSelectedFacilityTrend(payload);
                  setIsTrendModalOpen(true);
                }}
              />
            )}
          </div>
        </Tile>
      </div>

      <FacilityTrendModal
        open={isTrendModalOpen}
        selectedFacilityTrend={selectedFacilityTrend}
        trendSubjectLabel={trendSubjectLabel}
        selectedFacilityTotalCases={selectedFacilityTotalCases}
        selectedFacilityPeakWeek={selectedFacilityPeakWeek}
        selectedFacilityTrendData={selectedFacilityTrendData}
        loading={selectedFacilityTrendLoading}
        onClose={handleCloseTrendModal}
      />
    </Content>
  );
}

export default function DiseaseDetailsPage() {
  return (
    <PermissionGuard
      permission={PERMISSIONS.surveillanceRead}
      fallback={<DiseaseDetailsAccessDenied />}
    >
      <DiseaseDetailsContent />
    </PermissionGuard>
  );
}
