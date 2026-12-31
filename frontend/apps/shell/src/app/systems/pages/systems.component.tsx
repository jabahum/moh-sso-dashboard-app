import {
  Button,
  DataTable,
  Dropdown,
  Search,
  Stack,
  Table,
  TableBatchAction,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  TableSelectAll,
  TableSelectRow,
  Tag,
} from "@carbon/react";
import { Add, CheckmarkOutline, Launch, Misuse } from "@carbon/react/icons";
import { useEffect, useMemo, useState } from "react";
import { useDispatch, useSelector } from "react-redux";
import { useNavigate } from "react-router-dom";
import { selectIsAdmin, useAuthorization } from "@moh-sso/auth";
import type { AppDispatch } from "@moh-sso/state";
import { ApplicationManifestPanel } from "../components/application-manifest-panel";

import { rbacApi, useListRbacSystemsQuery, useUpdateRbacSystemMutation } from "@moh-sso/rbac/api";
import type { RbacSystem, UpsertRbacSystemPayload } from "@moh-sso/rbac/types";
import {
  DataTablePagination,
  DataTableShell,
  ErrorState,
  formatCodeLabel,
  RowActionsCell,
  StatTile,
  StatTileGroup,
  TableBulkActions,
  TableStatusTag,
  useHeaderPanel,
  useToast,
} from "@moh-sso/ui";

import "./systems.scss";

const headers = [
  { key: "displayName", header: "System" },
  { key: "category", header: "Category" },
  { key: "systemType", header: "Type" },
  { key: "launchMode", header: "Launch mode" },
  { key: "environment", header: "Environment" },
  { key: "criticality", header: "Criticality" },
  { key: "enabled", header: "Status" },
  { key: "actions", header: "" },
  { key: "raw", header: "" },
];

type StatusFilter = "all" | "enabled" | "disabled";
type TypeFilter = "all" | "platform" | "external";

const STATUS_FILTER_OPTIONS: { id: StatusFilter; label: string }[] = [
  { id: "all", label: "All" },
  { id: "enabled", label: "Enabled" },
  { id: "disabled", label: "Disabled" },
];

const TYPE_FILTER_OPTIONS: { id: TypeFilter; label: string }[] = [
  { id: "all", label: "All" },
  { id: "platform", label: "Platform" },
  { id: "external", label: "External" },
];

// Rail placement is declared here, not taken from @moh-sso/rbac/types, so the
// shell builds against the published package as well as the workspace. The
// bulk actions send it back unchanged with the rest of the settings.
type RailPlacement = "auto" | "main" | "extensions" | "more" | "hidden";

type SystemDraft = UpsertRbacSystemPayload & {
  enabled: boolean;
  railPlacement: RailPlacement;
};

function toDraft(system: RbacSystem): SystemDraft {
  return {
    displayName: system.displayName || system.clientId,
    description: system.description || "",
    icon: system.icon || "",
    launchUrl: system.launchUrl || "",
    authenticatedLaunchUrl: system.authenticatedLaunchUrl || "",
    category: system.category || "",
    ownerTeam: system.ownerTeam || "",
    ownerName: system.ownerName || "",
    ownerEmail: system.ownerEmail || "",
    supportUrl: system.supportUrl || "",
    documentationUrl: system.documentationUrl || "",
    environment: system.environment || "",
    criticality: system.criticality || "",
    navigation: system.navigation || "",
    systemType: system.systemType || "platform",
    displayInLauncher: system.displayInLauncher ?? true,
    displayInSideNav: system.displayInSideNav ?? false,
    launchMode: system.launchMode || "internal",
    railPlacement:
      (system as RbacSystem & { railPlacement?: RailPlacement }).railPlacement || "auto",
    enabled: system.enabled,
    sortOrder: system.sortOrder ?? 0,
  };
}

const SYSTEMS_PAGE_SIZES = [10, 20, 50, 100];

export default function SystemsPage() {
  const isAdmin = useSelector(selectIsAdmin);
  const { canAll } = useAuthorization();
  const { data: systems = [], isLoading, isError, error, refetch } = useListRbacSystemsQuery();
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all");
  const [typeFilter, setTypeFilter] = useState<TypeFilter>("all");
  const { openPanel } = useHeaderPanel();
  const navigate = useNavigate();
  const toast = useToast();
  const dispatch = useDispatch<AppDispatch>();
  const [updateSystem] = useUpdateRbacSystemMutation();
  const [bulkAction, setBulkAction] = useState<"enable" | "disable" | null>(null);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(SYSTEMS_PAGE_SIZES[0]);

  useEffect(() => {
    setPage(1);
  }, [search, statusFilter, typeFilter]);

  // Saves load each system's full detail first, like the edit panel, so
  // changing `enabled` never blanks fields the list response leaves out.
  const setSystemsEnabled = async (
    selected: RbacSystem[],
    enabled: boolean,
    onDone: () => void,
  ) => {
    const targets = selected.filter((system) => system.enabled !== enabled);
    if (targets.length === 0) return;
    setBulkAction(enabled ? "enable" : "disable");
    const results = await Promise.allSettled(
      targets.map(async (system) => {
        const request = dispatch(
          rbacApi.endpoints.getRbacSystem.initiate(system.clientId, { forceRefetch: true }),
        );
        try {
          const detail = await request.unwrap();
          const saved = await updateSystem({
            clientId: system.clientId,
            data: { ...toDraft(detail), enabled },
          }).unwrap();
          return saved.enabled === enabled;
        } finally {
          request.unsubscribe();
        }
      }),
    );
    setBulkAction(null);
    const failed = results.filter((result) => result.status === "rejected").length;
    // An application under review stays off until it is activated, whatever is saved.
    const stayedOff = results.filter(
      (result) => result.status === "fulfilled" && !result.value,
    ).length;
    const done = targets.length - failed - stayedOff;
    if (stayedOff > 0 && failed === 0) {
      toast.warning(
        "Some systems stay off",
        `${done} system(s) enabled. ${stayedOff} are not active yet and stay off until they are activated on Admin → RBAC.`,
      );
    } else if (failed > 0) {
      toast.error(
        enabled ? "Enable failed" : "Disable failed",
        `${done} of ${targets.length} system(s) updated; ${failed} could not be saved.`,
      );
    } else if (enabled) {
      toast.success("Systems enabled", `${done} system(s) enabled.`);
    } else {
      toast.warning("Systems disabled", `${done} system(s) disabled.`);
    }
    onDone();
  };

  const rows = useMemo(
    () =>
      systems
        .filter((system) => {
          if (statusFilter === "enabled" && !system.enabled) return false;
          if (statusFilter === "disabled" && system.enabled) return false;
          if (typeFilter !== "all" && (system.systemType || "platform") !== typeFilter)
            return false;
          const query = search.trim().toLowerCase();
          if (!query) return true;

          return [
            system.displayName,
            system.clientId,
            system.category,
            system.environment,
            system.criticality,
            system.ownerTeam,
          ]
            .filter(Boolean)
            .some((value) => String(value).toLowerCase().includes(query));
        })
        .map((system) => ({
          id: system.clientId,
          displayName: system.displayName || system.clientId,
          category: system.category || "—",
          systemType: formatCodeLabel(system.systemType || "platform"),
          launchMode: formatCodeLabel(system.launchMode || "internal"),
          environment: system.environment || "—",
          criticality: system.criticality || "—",
          enabled: system.enabled ? "Enabled" : "Disabled",
          actions: "",
          raw: system,
        })),
    [search, statusFilter, systems, typeFilter],
  );

  const matchingCount = rows.length;
  const pageCount = Math.max(1, Math.ceil(matchingCount / pageSize));
  const currentPage = Math.min(page, pageCount);
  const pageRows = rows.slice((currentPage - 1) * pageSize, currentPage * pageSize);

  const enabledCount = systems.filter((system) => system.enabled).length;
  const hasActiveFilters = search.trim() !== "" || statusFilter !== "all" || typeFilter !== "all";
  const clearFilters = () => {
    setSearch("");
    setStatusFilter("all");
    setTypeFilter("all");
  };

  // Systems are registered and edited in one place: the Admin → RBAC workspace.
  const openAddSystemPanel = () => navigate("/admin/rbac?register=1");

  return (
    <DataTableShell
      title="Systems"
      description="Connected Keycloak clients registered as portal systems."
      rows={pageRows}
      headers={headers}
      getRowId={(row) => row.id}
      isLoading={isLoading}
      loadingDescription="Loading systems..."
      emptyTitle={systems.length === 0 ? "No systems yet" : "No matching systems"}
      resultsDescription={
        !isLoading && systems.length > 0
          ? `${matchingCount} of ${systems.length} systems`
          : undefined
      }
      emptyDescription={
        systems.length === 0
          ? "Register a Keycloak client as a portal system to manage its launch and access settings here."
          : "No connected systems match your search or filters."
      }
      emptyActions={
        systems.length === 0 ? (
          <Button renderIcon={Add} onClick={openAddSystemPanel}>
            Add system
          </Button>
        ) : hasActiveFilters ? (
          <Button kind="ghost" onClick={clearFilters}>
            Clear filters
          </Button>
        ) : undefined
      }
      tableState={
        isError ? (
          <ErrorState
            title="Failed to load systems"
            description={getApiErrorMessage(error, "Unable to fetch system registry.")}
            primaryAction={{ label: "Retry", onClick: refetch }}
          />
        ) : undefined
      }
      toolbarActions={
        <>
          {isAdmin && canAll(["rbac:read", "rbac:write", "rbac:roles:write"]) && (
            <Button
              kind="secondary"
              onClick={() =>
                openPanel({
                  title: "Import application manifest",
                  size: "md",
                  content: <ApplicationManifestPanel />,
                })
              }
            >
              Import manifest
            </Button>
          )}
          <Button renderIcon={Add} onClick={openAddSystemPanel}>
            Add system
          </Button>
        </>
      }
      topContent={
        systems.length > 0 ? (
          <StatTileGroup label="System totals">
            <StatTile label="Registered" value={systems.length} />
            <StatTile label="Enabled" value={enabledCount} />
            <StatTile label="Disabled" value={systems.length - enabledCount} />
          </StatTileGroup>
        ) : undefined
      }
      filters={
        <>
          <Search
            id="systems-search"
            labelText="Search systems"
            placeholder="Search by system, client ID, category..."
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
          <Stack orientation="horizontal" gap={5} className="systems-filters">
            <Dropdown
              id="systems-status-filter"
              titleText="Status"
              label="Status"
              items={STATUS_FILTER_OPTIONS}
              selectedItem={STATUS_FILTER_OPTIONS.find((option) => option.id === statusFilter)}
              itemToString={(item) => item?.label ?? ""}
              onChange={({ selectedItem }) => setStatusFilter(selectedItem?.id ?? "all")}
            />
            <Dropdown
              id="systems-type-filter"
              titleText="Type"
              label="Type"
              items={TYPE_FILTER_OPTIONS}
              selectedItem={TYPE_FILTER_OPTIONS.find((option) => option.id === typeFilter)}
              itemToString={(item) => item?.label ?? ""}
              onChange={({ selectedItem }) => setTypeFilter(selectedItem?.id ?? "all")}
            />
            <Button kind="ghost" size="md" disabled={!hasActiveFilters} onClick={clearFilters}>
              Clear filters
            </Button>
          </Stack>
        </>
      }
    >
      {({ rows, headers }) => (
        <DataTable rows={rows} headers={headers}>
          {({
            rows,
            headers,
            getHeaderProps,
            getRowProps,
            getSelectionProps,
            getBatchActionProps,
            selectedRows,
          }) => {
            const selectedSystems = selectedRows
              .map((row) => row.cells.find((cell) => cell.info.header === "raw")?.value)
              .filter(Boolean) as RbacSystem[];
            const { onCancel } = getBatchActionProps();
            const busy = bulkAction !== null;

            return (
              <>
                <TableBulkActions
                  label="System bulk actions"
                  totalSelected={selectedSystems.length}
                  onCancel={onCancel}
                  busy={busy}
                  busyLabel={bulkAction === "disable" ? "Disabling…" : "Enabling…"}
                >
                  <TableBatchAction
                    renderIcon={CheckmarkOutline}
                    iconDescription="Enable"
                    disabled={busy || selectedSystems.every((system) => system.enabled)}
                    onClick={() => setSystemsEnabled(selectedSystems, true, onCancel)}
                  >
                    Enable
                  </TableBatchAction>
                  <TableBatchAction
                    renderIcon={Misuse}
                    iconDescription="Disable"
                    disabled={busy || selectedSystems.every((system) => !system.enabled)}
                    onClick={() => setSystemsEnabled(selectedSystems, false, onCancel)}
                  >
                    Disable
                  </TableBatchAction>
                </TableBulkActions>
                <Table size="lg">
                  <TableHead>
                    <TableRow>
                      <TableSelectAll {...getSelectionProps()} />
                      {headers
                        .filter((header) => header.key !== "raw")
                        .map((header) => (
                          <TableHeader {...getHeaderProps({ header })}>{header.header}</TableHeader>
                        ))}
                    </TableRow>
                  </TableHead>

                  <TableBody>
                    {rows.map((row) => {
                      const system = row.cells.find((cell) => cell.info.header === "raw")
                        ?.value as RbacSystem;

                      return (
                        <TableRow {...getRowProps({ row })}>
                          <TableSelectRow {...getSelectionProps({ row })} />
                          {row.cells.map((cell) => {
                            if (cell.info.header === "raw") return null;

                            if (cell.info.header === "displayName") {
                              return (
                                <TableCell key={cell.id}>
                                  <div className="systems-table__stacked">
                                    <span>{String(cell.value)}</span>
                                    <span className="systems-table__secondary">
                                      {system.clientId}
                                    </span>
                                  </div>
                                </TableCell>
                              );
                            }

                            if (cell.info.header === "launchMode") {
                              return (
                                <TableCell key={cell.id}>
                                  <div className="systems-table__stacked">
                                    <span>{String(cell.value)}</span>
                                    {system.launchUrl && (
                                      <span
                                        className="systems-table__secondary systems-table__url"
                                        title={system.launchUrl}
                                      >
                                        {system.launchUrl}
                                      </span>
                                    )}
                                  </div>
                                </TableCell>
                              );
                            }

                            if (cell.info.header === "enabled") {
                              return (
                                <TableCell key={cell.id}>
                                  <TableStatusTag
                                    status={String(cell.value)}
                                    kind={system.enabled ? "green" : "red"}
                                  />
                                </TableCell>
                              );
                            }

                            if (cell.info.header === "criticality") {
                              return (
                                <TableCell key={cell.id}>
                                  <Tag size="sm" type={getCriticalityTag(system.criticality)}>
                                    {system.criticality || "Unclassified"}
                                  </Tag>
                                </TableCell>
                              );
                            }

                            if (cell.info.header === "actions") {
                              return (
                                <RowActionsCell key={cell.id}>
                                  <Button
                                    size="sm"
                                    kind="ghost"
                                    renderIcon={Launch}
                                    onClick={() =>
                                      navigate(
                                        `/admin/rbac?app=${encodeURIComponent(system.clientId)}`,
                                      )
                                    }
                                  >
                                    Manage
                                  </Button>
                                </RowActionsCell>
                              );
                            }

                            return <TableCell key={cell.id}>{cell.value || "—"}</TableCell>;
                          })}
                        </TableRow>
                      );
                    })}
                  </TableBody>
                </Table>
                <DataTablePagination
                  page={currentPage}
                  pageSize={pageSize}
                  pageSizes={SYSTEMS_PAGE_SIZES}
                  totalItems={matchingCount}
                  onChange={({ page: nextPage, pageSize: nextSize }) => {
                    setPage(nextSize === pageSize ? nextPage : 1);
                    setPageSize(nextSize);
                  }}
                />
              </>
            );
          }}
        </DataTable>
      )}
    </DataTableShell>
  );
}

function getCriticalityTag(criticality?: string) {
  const value = criticality?.toLowerCase();
  if (value === "critical" || value === "high") return "red";
  if (value === "medium") return "purple";
  if (value === "low") return "green";
  return "gray";
}

function getApiErrorMessage(error: unknown, fallback: string) {
  if (!error || typeof error !== "object") {
    return fallback;
  }

  const maybeError = error as {
    data?: {
      message?: unknown;
      error?: {
        message?: unknown;
      };
    };
    error?: unknown;
  };

  if (typeof maybeError.data?.message === "string") return maybeError.data.message;
  if (typeof maybeError.data?.error?.message === "string") return maybeError.data.error.message;
  if (typeof maybeError.error === "string") return maybeError.error;
  return fallback;
}
