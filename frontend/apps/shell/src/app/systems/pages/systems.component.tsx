import {
  Button,
  ContentSwitcher,
  DataTable,
  Dropdown,
  Form,
  FormGroup,
  InlineLoading,
  Search,
  Select,
  SelectItem,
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
  TextArea,
  TextInput,
  Toggle,
  Switch,
} from "@carbon/react";
import { Add, CheckmarkOutline, Launch, Misuse } from "@carbon/react/icons";
import { useEffect, useMemo, useState } from "react";
import { useDispatch, useSelector } from "react-redux";
import { selectIsAdmin, useAuthorization } from "@moh-sso/auth";
import type { AppDispatch } from "@moh-sso/state";
import { ApplicationManifestPanel } from "../components/application-manifest-panel";

import {
  rbacApi,
  useGetRbacSystemQuery,
  useListRbacSystemsQuery,
  useRegisterRbacSystemMutation,
  useUpdateRbacSystemMutation,
} from "@moh-sso/rbac/api";
import type { RbacSystem, UpsertRbacSystemPayload } from "@moh-sso/rbac/types";
import {
  DataTablePagination,
  DataTableShell,
  ErrorState,
  usePanelActions,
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
// shell builds against the published package as well as the workspace.
type RailPlacement = "auto" | "main" | "extensions" | "more" | "hidden";

const RAIL_PLACEMENTS: Array<{ value: RailPlacement; text: string }> = [
  { value: "auto", text: "Automatic" },
  { value: "main", text: "Main applications" },
  { value: "extensions", text: "Extensions section" },
  { value: "more", text: "Under More apps" },
  { value: "hidden", text: "Hidden from the rail" },
];

const RAIL_PLACEMENT_HELP =
  "Automatic: portal applications with pages and external systems go with the main applications, manifest imports in the extensions section.";

type SystemDraft = UpsertRbacSystemPayload & {
  enabled: boolean;
  railPlacement: RailPlacement;
};

function RailPlacementSelect({
  id,
  value,
  onChange,
}: {
  id: string;
  value: RailPlacement;
  onChange: (value: RailPlacement) => void;
}) {
  return (
    <Select
      id={id}
      labelText="Application rail"
      helperText={RAIL_PLACEMENT_HELP}
      value={value}
      onChange={(event) => onChange(event.target.value as RailPlacement)}
    >
      {RAIL_PLACEMENTS.map((placement) => (
        <SelectItem key={placement.value} value={placement.value} text={placement.text} />
      ))}
    </Select>
  );
}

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
  const { openPanel, closePanel } = useHeaderPanel();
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

  const openAddSystemPanel = () =>
    openPanel({
      title: "Add system",
      size: "md",
      content: <CreateSystemPanel onClose={closePanel} />,
    });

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
                                    onClick={() => {
                                      openPanel({
                                        title: `System: ${system.displayName || system.clientId}`,
                                        size: "md",
                                        content: (
                                          <SystemPanel
                                            clientId={system.clientId}
                                            onClose={closePanel}
                                          />
                                        ),
                                      });
                                    }}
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

function SystemPanel({ clientId, onClose }: { clientId: string; onClose: () => void }) {
  const toast = useToast();
  const { data: system, isLoading, isError, error } = useGetRbacSystemQuery(clientId);
  const [updateSystem, { isLoading: saving }] = useUpdateRbacSystemMutation();
  const [draft, setDraft] = useState<SystemDraft | null>(null);
  const [validationError, setValidationError] = useState("");

  const currentDraft = draft ?? (system ? toDraft(system) : null);

  const updateField = <K extends keyof SystemDraft>(key: K, value: SystemDraft[K]) => {
    if (currentDraft) setDraft({ ...currentDraft, [key]: value });
  };

  const handleSave = async () => {
    if (!currentDraft) return;
    const validation = validateSystemDraft(currentDraft);
    if (validation) {
      setValidationError(validation);
      return;
    }
    setValidationError("");
    try {
      const saved = await updateSystem({ clientId, data: currentDraft }).unwrap();
      if (system?.enabled && !saved.enabled) {
        toast.warning(
          "System saved; switched off",
          `${saved.displayName} is back in "${saved.lifecycleStatus}" and stays off until it is validated, approved and activated again on Admin → RBAC.`,
        );
      } else {
        toast.success("System updated", `${currentDraft.displayName} was saved.`);
      }
      onClose();
    } catch (err) {
      const message = getApiErrorMessage(err, "Unable to update system.");
      setValidationError(message);
      toast.error("Save failed", message);
    }
  };

  usePanelActions(
    <>
      {validationError && (
        <p role="alert" className="system-panel__validation-error">
          {validationError}
        </p>
      )}
      <div className="moh-panel-actions__buttons">
        <Button kind="secondary" disabled={saving} onClick={onClose}>
          Cancel
        </Button>
        <Button type="submit" form="edit-system-form" disabled={saving}>
          {saving ? "Saving..." : "Save system"}
        </Button>
      </div>
    </>,
    { active: !isLoading && !isError && !!system && !!currentDraft },
  );

  if (isLoading) {
    return <InlineLoading description="Loading system..." />;
  }

  if (isError || !system || !currentDraft) {
    return (
      <ErrorState
        title="Unable to load system"
        description={getApiErrorMessage(error, "Check RBAC sync and try again.")}
      />
    );
  }

  return (
    <Form
      id="edit-system-form"
      className="system-panel moh-panel-form"
      onSubmit={(event) => {
        event.preventDefault();
        if (!saving) void handleSave();
      }}
    >
      <Stack gap={6}>
        <FormGroup legendText="System">
          <Stack gap={5}>
            <TextInput
              id="system-client-id"
              labelText="Client ID"
              value={system.clientId}
              disabled
            />
            <TextInput
              id="system-display-name"
              labelText="Display name"
              value={currentDraft.displayName}
              onChange={(event) => updateField("displayName", event.target.value)}
            />
            <TextArea
              id="system-description"
              labelText="Description"
              value={currentDraft.description}
              onChange={(event) => updateField("description", event.target.value)}
            />
            <div className="moh-panel-choice">
              <span className="cds--label">Type</span>
              <ContentSwitcher
                aria-label="System type"
                selectedIndex={currentDraft.systemType === "external" ? 1 : 0}
                onChange={({ index }) => {
                  const external = index === 1;
                  setDraft({
                    ...currentDraft,
                    systemType: external ? "external" : "platform",
                    launchMode: external ? "new_tab" : "internal",
                    displayInSideNav: external ? false : currentDraft.displayInSideNav,
                    navigation: external ? "" : currentDraft.navigation,
                  });
                }}
              >
                <Switch name="platform" text="Platform" />
                <Switch name="external" text="External" />
              </ContentSwitcher>
              <p className="moh-panel-section__description">
                Platform: a page inside the portal, under /apps. External: a separate site the
                portal links to.
              </p>
            </div>
            <Toggle
              id="system-enabled"
              labelText="Enabled"
              toggled={currentDraft.enabled}
              onToggle={(enabled) => updateField("enabled", enabled)}
            />
          </Stack>
        </FormGroup>

        <FormGroup legendText="Launch">
          <Stack gap={5}>
            <TextInput
              id="system-launch-url"
              labelText="Launch URL"
              value={currentDraft.launchUrl}
              onChange={(event) => updateField("launchUrl", event.target.value)}
            />
            <TextInput
              id="system-authenticated-launch-url"
              labelText="Authenticated launch URL"
              helperText="Optional backend login URL used when another application launches this system."
              value={currentDraft.authenticatedLaunchUrl ?? ""}
              onChange={(event) => updateField("authenticatedLaunchUrl", event.target.value)}
            />
            {currentDraft.systemType === "external" && (
              <Select
                id="system-launch-mode"
                labelText="Launch mode"
                value={currentDraft.launchMode}
                onChange={(event) =>
                  updateField("launchMode", event.target.value as "new_tab" | "same_tab")
                }
              >
                <SelectItem value="new_tab" text="Open in a new tab" />
                <SelectItem value="same_tab" text="Open in the current tab" />
              </Select>
            )}
          </Stack>
        </FormGroup>

        <FormGroup legendText="Where it appears">
          <Stack gap={5}>
            <RailPlacementSelect
              id="system-rail-placement"
              value={currentDraft.railPlacement}
              onChange={(value) => updateField("railPlacement", value)}
            />
            <Toggle
              id="system-display-launcher"
              labelText="Display in application launcher"
              toggled={currentDraft.displayInLauncher}
              onToggle={(value) => updateField("displayInLauncher", value)}
            />
            {currentDraft.systemType === "platform" && (
              <>
                <Toggle
                  id="system-display-sidenav"
                  labelText="Display in side navigation"
                  toggled={currentDraft.displayInSideNav}
                  onToggle={(value) => updateField("displayInSideNav", value)}
                />
                {currentDraft.displayInSideNav && (
                  <TextArea
                    id="system-navigation"
                    labelText="Navigation JSON"
                    value={currentDraft.navigation}
                    onChange={(event) => updateField("navigation", event.target.value)}
                  />
                )}
              </>
            )}
            <div className="moh-panel-field-pair">
              <TextInput
                id="system-category"
                labelText="Category"
                value={currentDraft.category}
                onChange={(event) => updateField("category", event.target.value)}
              />
              <TextInput
                id="system-icon"
                labelText="Icon"
                value={currentDraft.icon}
                onChange={(event) => updateField("icon", event.target.value)}
              />
            </div>
          </Stack>
        </FormGroup>

        <FormGroup legendText="Operations">
          <Stack gap={5}>
            <div className="moh-panel-field-pair">
              <TextInput
                id="system-environment"
                labelText="Environment"
                value={currentDraft.environment}
                onChange={(event) => updateField("environment", event.target.value)}
              />
              <TextInput
                id="system-criticality"
                labelText="Criticality"
                value={currentDraft.criticality}
                onChange={(event) => updateField("criticality", event.target.value)}
              />
            </div>
          </Stack>
        </FormGroup>

        <FormGroup legendText="Ownership">
          <Stack gap={4}>
            <TextInput
              id="system-owner-team"
              labelText="Owner team"
              value={currentDraft.ownerTeam}
              onChange={(event) => updateField("ownerTeam", event.target.value)}
            />
            <div className="moh-panel-field-pair">
              <TextInput
                id="system-owner-name"
                labelText="Owner name"
                value={currentDraft.ownerName}
                onChange={(event) => updateField("ownerName", event.target.value)}
              />
              <TextInput
                id="system-owner-email"
                labelText="Owner email"
                value={currentDraft.ownerEmail}
                onChange={(event) => updateField("ownerEmail", event.target.value)}
              />
            </div>
            <TextInput
              id="system-support-url"
              labelText="Support URL"
              value={currentDraft.supportUrl}
              onChange={(event) => updateField("supportUrl", event.target.value)}
            />
            <TextInput
              id="system-documentation-url"
              labelText="Documentation URL"
              value={currentDraft.documentationUrl}
              onChange={(event) => updateField("documentationUrl", event.target.value)}
            />
          </Stack>
        </FormGroup>

        <FormGroup legendText="Access roles">
          <StatTileGroup label="RBAC mapping totals">
            <StatTile label="System roles" value={system.roles.length} />
            <StatTile label="Access roles" value={system.accessRoles.length} />
          </StatTileGroup>

          <div className="system-panel__tags">
            {system.accessRoles.map((role) => (
              <Tag key={role} type="cyan">
                {role}
              </Tag>
            ))}
            {system.accessRoles.length === 0 && <span>No access roles configured.</span>}
          </div>
        </FormGroup>
      </Stack>
    </Form>
  );
}

function CreateSystemPanel({ onClose }: { onClose: () => void }) {
  const toast = useToast();
  // Register, never update: a client ID that is already taken is refused
  // instead of overwriting that application's settings.
  const [registerSystem, { isLoading: saving }] = useRegisterRbacSystemMutation();
  const [clientId, setClientId] = useState("");
  const [draft, setDraft] = useState<SystemDraft>({
    displayName: "",
    description: "",
    icon: "application",
    launchUrl: "/",
    authenticatedLaunchUrl: "",
    category: "platform",
    ownerTeam: "",
    ownerName: "",
    ownerEmail: "",
    supportUrl: "",
    documentationUrl: "",
    environment: "",
    criticality: "",
    navigation: "",
    systemType: "platform",
    displayInLauncher: true,
    displayInSideNav: false,
    launchMode: "internal",
    railPlacement: "auto",
    enabled: true,
    sortOrder: 0,
  });
  const [validationError, setValidationError] = useState("");

  const setSystemType = (external: boolean) => {
    setDraft((current) => ({
      ...current,
      systemType: external ? "external" : "platform",
      launchMode: external ? "new_tab" : "internal",
      displayInSideNav: false,
      navigation: "",
      launchUrl: external ? "https://" : "/",
    }));
  };

  const handleCreate = async () => {
    const normalizedClientID = clientId.trim();
    if (!normalizedClientID || !/^[a-z0-9][a-z0-9-]*$/.test(normalizedClientID)) {
      setValidationError("Client ID must use lowercase letters, numbers, and hyphens.");
      return;
    }
    if (!draft.displayName.trim()) {
      setValidationError("Display name is required.");
      return;
    }
    const validation = validateSystemDraft(draft);
    if (validation) {
      setValidationError(validation);
      return;
    }
    setValidationError("");
    try {
      await registerSystem({ ...draft, clientId: normalizedClientID }).unwrap();
      toast.success(
        "System registered",
        `${draft.displayName} is registered. Finish its setup and activate it on Admin → RBAC.`,
      );
      onClose();
    } catch (error) {
      const message = getApiErrorMessage(error, "Unable to add system.");
      setValidationError(message);
      toast.error("Create failed", message);
    }
  };

  usePanelActions(
    <>
      {validationError && (
        <p role="alert" className="system-panel__validation-error">
          {validationError}
        </p>
      )}
      <div className="moh-panel-actions__buttons">
        <Button kind="secondary" disabled={saving} onClick={onClose}>
          Cancel
        </Button>
        <Button type="submit" form="create-system-form" disabled={saving}>
          {saving ? "Adding..." : "Add system"}
        </Button>
      </div>
    </>,
  );

  return (
    <Form
      id="create-system-form"
      className="system-panel moh-panel-form"
      onSubmit={(event) => {
        event.preventDefault();
        if (!saving) void handleCreate();
      }}
    >
      <Stack gap={6}>
        <p className="moh-panel-intro">
          Register a Keycloak client as a portal system, then choose how it opens and where people
          find it.
        </p>

        <FormGroup legendText="System">
          <Stack gap={5}>
            <TextInput
              id="new-system-client-id"
              labelText="Client ID"
              helperText="The Keycloak client this system signs in with."
              value={clientId}
              onChange={(event) => setClientId(event.target.value)}
            />
            <TextInput
              id="new-system-display-name"
              labelText="Display name"
              value={draft.displayName}
              onChange={(event) => setDraft({ ...draft, displayName: event.target.value })}
            />
            <div className="moh-panel-choice">
              <span className="cds--label">Type</span>
              <ContentSwitcher
                aria-label="System type"
                selectedIndex={draft.systemType === "external" ? 1 : 0}
                onChange={({ index }) => setSystemType(index === 1)}
              >
                <Switch name="platform" text="Platform" />
                <Switch name="external" text="External" />
              </ContentSwitcher>
              <p className="moh-panel-section__description">
                Platform: a page inside the portal, under /apps. External: a separate site the
                portal links to.
              </p>
            </div>
          </Stack>
        </FormGroup>

        <FormGroup legendText="Launch">
          <Stack gap={5}>
            <TextInput
              id="new-system-launch-url"
              labelText="Launch URL"
              value={draft.launchUrl}
              onChange={(event) => setDraft({ ...draft, launchUrl: event.target.value })}
            />
            <TextInput
              id="new-system-authenticated-launch-url"
              labelText="Authenticated launch URL"
              helperText="Optional backend login URL used for cross-application SSO."
              value={draft.authenticatedLaunchUrl ?? ""}
              onChange={(event) =>
                setDraft({ ...draft, authenticatedLaunchUrl: event.target.value })
              }
            />
            {draft.systemType === "external" && (
              <Select
                id="new-system-launch-mode"
                labelText="Launch mode"
                value={draft.launchMode}
                onChange={(event) =>
                  setDraft({ ...draft, launchMode: event.target.value as "new_tab" | "same_tab" })
                }
              >
                <SelectItem value="new_tab" text="Open in a new tab" />
                <SelectItem value="same_tab" text="Open in the current tab" />
              </Select>
            )}
          </Stack>
        </FormGroup>

        <FormGroup legendText="Where it appears">
          <Stack gap={5}>
            <RailPlacementSelect
              id="new-system-rail-placement"
              value={draft.railPlacement}
              onChange={(value) => setDraft({ ...draft, railPlacement: value })}
            />
            <Toggle
              id="new-system-display-launcher"
              labelText="Display in application launcher"
              toggled={draft.displayInLauncher}
              onToggle={(value) => setDraft({ ...draft, displayInLauncher: value })}
            />
            {draft.systemType === "platform" && (
              <>
                <Toggle
                  id="new-system-display-sidenav"
                  labelText="Display in side navigation"
                  toggled={draft.displayInSideNav}
                  onToggle={(value) => setDraft({ ...draft, displayInSideNav: value })}
                />
                {draft.displayInSideNav && (
                  <TextArea
                    id="new-system-navigation"
                    labelText="Navigation JSON"
                    value={draft.navigation}
                    onChange={(event) => setDraft({ ...draft, navigation: event.target.value })}
                  />
                )}
              </>
            )}
          </Stack>
        </FormGroup>
      </Stack>
    </Form>
  );
}

function validateSystemDraft(draft: SystemDraft): string {
  const authenticatedLaunchUrl = draft.authenticatedLaunchUrl?.trim();
  if (
    authenticatedLaunchUrl &&
    !authenticatedLaunchUrl.startsWith("/api/v1/auth/launch") &&
    !isSafeAbsoluteURL(authenticatedLaunchUrl)
  ) {
    return "Authenticated launch URL must use /api/v1/auth/launch or a safe absolute HTTP or HTTPS URL.";
  }

  if (draft.systemType === "platform") {
    if (draft.launchMode !== "internal") return "Platform systems must use internal launch mode.";
    // "/" is the portal itself; legacy /portal paths are still accepted.
    if (draft.launchUrl && !/^\/(?:$|(?:apps|portal)(?:\/|$))/.test(draft.launchUrl)) {
      return "Platform launch URLs must be / or begin with /apps.";
    }
    if (draft.displayInSideNav) {
      try {
        const items = JSON.parse(draft.navigation || "[]");
        if (!Array.isArray(items) || items.length === 0) throw new Error("empty");
      } catch {
        return "Side navigation requires a non-empty navigation JSON array.";
      }
    }
    return "";
  }

  if (draft.displayInSideNav || (draft.navigation ?? "").trim()) {
    return "External systems cannot define portal side navigation.";
  }
  if (!isSafeAbsoluteURL(draft.launchUrl ?? "")) {
    return "External launch URLs must be safe absolute HTTP or HTTPS URLs.";
  }
  return "";
}

function isSafeAbsoluteURL(value: string): boolean {
  try {
    const url = new URL(value);
    return ["http:", "https:"].includes(url.protocol) && !url.username && !url.password;
  } catch {
    return false;
  }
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
