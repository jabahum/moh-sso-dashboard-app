import {
  Button,
  DataTable,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  TableSelectAll,
  TableSelectRow,
} from "@carbon/react";
import { useEffect, useMemo, useState } from "react";

import { AuditLogPanel, type AuditPanelFilter } from "../components/AuditLogDrawer";
import { AuditLogFilters } from "../components/AuditLogFilters";
import { AuditMetricsPanel } from "../components/AuditMetricsPanel";

import {
  DataTableShell,
  ErrorState,
  formatDateTime,
  PageLoading,
  RowActionsCell,
  TableStatusTag,
  useHeaderPanel,
  useToast,
} from "@moh-sso/framework";

import {
  buildAuditExportUrl,
  useListAuditActionsQuery,
  useListAuditLogsQuery,
  useListAuditSystemsQuery,
} from "../api";
import type { AuditFilters, AuditLog, AuditSource, AuditSystem, Cursor } from "../types";
import { AuditLogBulkActions } from "../components/audit-log-bulk-actions.component";
import { AuditLogActionsMenu } from "../components/audit-log-actions-menu.component";
import "./audit.scss";

type SuccessFilter = "true" | "false";

const headers = [
  { key: "shortId", header: "ID" },
  { key: "time", header: "Time" },
  { key: "actor", header: "Actor" },
  { key: "action", header: "Action" },
  { key: "client", header: "System" },
  { key: "ip", header: "IP Address" },
  { key: "result", header: "Result" },
  { key: "actions", header: "" },
  { key: "raw", header: "" }, // hidden
];

function toRFC3339(d: Date) {
  return d.toISOString();
}

function getAuditLogTime(log: AuditLog) {
  return formatDateTime(log.createdAt);
}

function getAuditSuccess(log: AuditLog): boolean | null {
  const value = log.success ?? log.metadata?.success;

  if (typeof value === "boolean") return value;

  return null;
}

function getAuditResult(log: AuditLog) {
  const success = getAuditSuccess(log);

  if (success === true) return "success";
  if (success === false) return "failure";

  return "—";
}

function getAuditClient(log: AuditLog) {
  return (
    log.clientId || (typeof log.metadata?.client_id === "string" ? log.metadata.client_id : "—")
  );
}

function getAuditModule(log: AuditLog) {
  const metadataModule = log.metadata?.module;
  if (typeof metadataModule === "string" && metadataModule.trim()) {
    return metadataModule.trim();
  }

  const [module] = log.action.split(/[.:_]/);
  return module || "platform";
}

function getAuditIp(log: AuditLog) {
  return log.ip || (typeof log.metadata?.ip === "string" ? log.metadata.ip : "—");
}

function downloadFile(filename: string, content: string, type: string) {
  const blob = new Blob([content], { type });
  const url = URL.createObjectURL(blob);

  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  link.click();

  URL.revokeObjectURL(url);
}

// A spreadsheet runs a cell starting with = + - @ (or a tab or carriage return)
// as a formula, and names can come from connected systems.
function escapeCsvValue(value: unknown) {
  let text = String(value ?? "");
  if (/^[=+\-@\t\r]/.test(text)) text = `'${text}`;
  return `"${text.replaceAll('"', '""')}"`;
}

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Waits until typing pauses before a text filter reaches the server. */
function useDebounced<T>(value: T, delay = 300): T {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return settled;
}

function exportAuditLogsCsv(logs: AuditLog[]) {
  const header = ["id", "created_at", "actor", "user_id", "action", "system", "ip", "success"];

  const rows = logs.map((log) => [
    log.id,
    getAuditLogTime(log),
    log.username ?? "System",
    log.userId ?? "",
    log.action,
    getAuditClient(log),
    getAuditIp(log),
    getAuditResult(log),
  ]);

  const csv = [header, ...rows].map((row) => row.map(escapeCsvValue).join(",")).join("\n");

  downloadFile("audit-logs.csv", csv, "text/csv;charset=utf-8");
}

function exportAuditLogsJson(logs: AuditLog[]) {
  downloadFile("audit-logs.json", JSON.stringify(logs, null, 2), "application/json;charset=utf-8");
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

export default function AuditLogs() {
  const now = new Date();
  const start = new Date(now.getTime() - 7 * 24 * 60 * 60 * 1000);

  const toast = useToast();
  const { openPanel, closePanel } = useHeaderPanel();

  /* -----------------------------
   * Filters
   * ----------------------------- */
  const [from, setFrom] = useState(toRFC3339(start));
  const [to, setTo] = useState(toRFC3339(now));
  // Until someone picks dates the window ends "now", and a retry moves that end
  // forward so newer events appear.
  const [toIsNow, setToIsNow] = useState(true);
  const [action, setAction] = useState<string>();
  const [actor, setActor] = useState<string>();
  const [module, setModule] = useState<string>();
  const [clientId, setClientId] = useState<string>();
  const [source, setSource] = useState<AuditSource>();
  const [success, setSuccess] = useState<SuccessFilter>();
  // "Open audit logs" from a user's activity panel passes ?user_id=.
  const [userId, setUserId] = useState<string | undefined>(
    () => new URLSearchParams(window.location.search).get("user_id") ?? undefined,
  );
  const [ip, setIp] = useState<string>();

  // A partial user ID is not sent: the server rejects it, and the list would
  // turn into an error while someone types.
  const userIdFilter = userId && UUID_PATTERN.test(userId.trim()) ? userId.trim() : undefined;
  const actorFilter = useDebounced(actor?.trim() || undefined);
  const ipFilter = useDebounced(ip?.trim() || undefined);
  const moduleFilter = useDebounced(module?.trim() || undefined);

  /* -----------------------------
   * Cursor pagination
   * ----------------------------- */
  const [activeCursor, setActiveCursor] = useState<Cursor | null>(null);
  const [nextCursor, setNextCursor] = useState<Cursor | null>(null);
  const [hasMore, setHasMore] = useState(true);
  const [items, setItems] = useState<AuditLog[]>([]);

  /* -----------------------------
   * Query
   * ----------------------------- */
  const queryArgs = useMemo<AuditFilters>(() => {
    const q: AuditFilters = {
      from,
      to,
      action,
      client_id: clientId,
      source,
      actor: actorFilter,
      module: moduleFilter,
      user_id: userIdFilter,
      ip: ipFilter,
      success,
      limit: 50,
    };

    if (activeCursor) {
      q.cursor_id = activeCursor.cursor_id;
      q.cursor_created_at = activeCursor.cursor_created_at;
    }

    return q;
  }, [
    from,
    to,
    action,
    clientId,
    source,
    actorFilter,
    moduleFilter,
    userIdFilter,
    ipFilter,
    success,
    activeCursor,
  ]);

  const { data, isLoading, isFetching, isError, error, refetch } = useListAuditLogsQuery(
    queryArgs,
    {
      skip: !from || !to,
    },
  );
  const { data: actionCatalog } = useListAuditActionsQuery({ from, to }, { skip: !from || !to });
  const { data: systemCatalog } = useListAuditSystemsQuery({ from, to }, { skip: !from || !to });

  // A new end time is a new query; with a picked range the same one is fetched again.
  function retry() {
    if (toIsNow) {
      setTo(toRFC3339(new Date()));
    } else {
      void refetch();
    }
  }

  /* -----------------------------
   * Append cursor data
   * ----------------------------- */
  useEffect(() => {
    if (!data) return;

    setItems((prev) => {
      if (!activeCursor) return data.items;

      const existing = new Set(prev.map((item) => item.id));
      const next = data.items.filter((item) => !existing.has(item.id));

      return [...prev, ...next];
    });

    setHasMore(data.has_more);
    setNextCursor(data.next_cursor ?? null);
  }, [data, activeCursor]);

  /* -----------------------------
   * Reset list on filter change
   * ----------------------------- */
  useEffect(() => {
    setActiveCursor(null);
    setNextCursor(null);
    setHasMore(true);
    setItems([]);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [
    from,
    to,
    action,
    clientId,
    source,
    actorFilter,
    moduleFilter,
    userIdFilter,
    ipFilter,
    success,
  ]);

  const actionOptions = useMemo(
    () =>
      Array.from(
        new Set([...(actionCatalog?.actions ?? []), ...items.map((log) => log.action)]),
      ).sort(),
    [actionCatalog?.actions, items],
  );

  // The window's systems from the API, plus any in the loaded rows (an older
  // portal without the systems endpoint still gets options).
  const systemOptions = useMemo<AuditSystem[]>(() => {
    const byId = new Map<string, AuditSystem>();
    for (const system of systemCatalog?.systems ?? []) byId.set(system.id, system);
    for (const log of items) {
      const id = getAuditClient(log);
      if (id !== "—" && !byId.has(id)) {
        byId.set(id, { id, connected: log.metadata?.source === "application" });
      }
    }
    return Array.from(byId.values()).sort((a, b) => a.id.localeCompare(b.id));
  }, [systemCatalog?.systems, items]);

  const moduleOptions = useMemo(
    () =>
      Array.from(new Set(items.map(getAuditModule)))
        .filter(Boolean)
        .sort(),
    [items],
  );

  /* -----------------------------
   * Rows
   * ----------------------------- */
  const rows = useMemo(
    () =>
      items.map((log) => ({
        id: log.id,
        shortId: log.id.slice(0, 8),
        time: getAuditLogTime(log),
        actor: log.username ?? "System",
        action: log.action,
        client: getAuditClient(log),
        ip: getAuditIp(log),
        result: getAuditResult(log),
        actions: "",
        raw: log,
      })),
    [items],
  );

  function clearFilters() {
    setAction(undefined);
    setActor(undefined);
    setModule(undefined);
    setClientId(undefined);
    setSource(undefined);
    setUserId(undefined);
    setIp(undefined);
    setSuccess(undefined);
  }

  /** Narrows the list to the person, event type or IP picked in the event panel. */
  function applyPanelFilter(filter: AuditPanelFilter) {
    clearFilters();
    if (filter.userId) setUserId(filter.userId);
    if (filter.action) setAction(filter.action);
    if (filter.ip) setIp(filter.ip);
    if (filter.clientId) setClientId(filter.clientId);
    closePanel();
  }

  function handleView(log: AuditLog) {
    openPanel({
      title: "Audit event",
      content: <AuditLogPanel log={log} onFilter={applyPanelFilter} />,
      size: "md",
    });
  }

  function handleExportCsv(logs: AuditLog[]) {
    exportAuditLogsCsv(logs);

    toast.success({
      title: "Audit logs exported",
      subtitle: `${logs.length} audit log(s) exported as CSV.`,
    });
  }

  function handleExportJson(logs: AuditLog[]) {
    exportAuditLogsJson(logs);

    toast.success({
      title: "Audit logs exported",
      subtitle: `${logs.length} audit log(s) exported as JSON.`,
    });
  }

  // Fetched rather than opened as a link, so a refusal (too many events, too
  // many exports in a minute) shows its reason instead of saving the error as
  // the file.
  async function handleExportFiltered(format: "csv" | "json") {
    const filename = format === "csv" ? "audit-logs.csv" : "audit-logs.json";
    try {
      const response = await fetch(buildAuditExportUrl(queryArgs, format), {
        credentials: "include",
      });
      if (!response.ok) {
        const body = await response.json().catch(() => undefined);
        toast.error({
          title: "Audit export failed",
          subtitle: getApiErrorMessage(
            { data: body },
            `The export was refused (${response.status}).`,
          ),
        });
        return;
      }
      const blob = await response.blob();
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = filename;
      link.click();
      URL.revokeObjectURL(url);
      toast.success({
        title: "Audit logs exported",
        subtitle: `Filtered audit logs were exported as ${format.toUpperCase()}.`,
      });
    } catch {
      toast.error({ title: "Audit export failed", subtitle: "The portal could not be reached." });
    }
  }

  if (isLoading) return <PageLoading description="Loading audit logs…" />;

  return (
    <DataTableShell
      title="Audit Logs"
      description="Security and administrative activity across the platform. RBAC governance events remain in the RBAC audit tab."
      rows={rows}
      headers={headers}
      getRowId={(row) => row.id}
      isLoading={isLoading}
      loadingDescription="Loading audit logs…"
      emptyTitle="No audit logs found"
      emptyDescription="No audit events match the selected filters."
      emptyActions={
        <Button kind="tertiary" onClick={clearFilters}>
          Clear filters
        </Button>
      }
      tableState={
        isError ? (
          <ErrorState
            title="Failed to load audit logs"
            description={getApiErrorMessage(error, "Failed to load audit logs")}
            primaryAction={{
              label: "Retry",
              onClick: retry,
            }}
          />
        ) : undefined
      }
      topContent={<AuditMetricsPanel from={from} to={to} />}
      filters={
        <AuditLogFilters
          from={from}
          to={to}
          action={action}
          actor={actor}
          module={module}
          clientId={clientId}
          source={source}
          userId={userId}
          ip={ip}
          success={success}
          actionOptions={actionOptions}
          moduleOptions={moduleOptions}
          systemOptions={systemOptions}
          onFromChange={setFrom}
          onToChange={(value) => {
            setToIsNow(false);
            setTo(value);
          }}
          onActionChange={setAction}
          onActorChange={setActor}
          onModuleChange={setModule}
          onClientChange={setClientId}
          onSourceChange={setSource}
          onUserChange={setUserId}
          onIpChange={setIp}
          onSuccessChange={setSuccess}
          onClear={clearFilters}
          onExportLoadedCsv={() => handleExportCsv(items)}
          onExportLoadedJson={() => handleExportJson(items)}
          onExportFilteredCsv={() => void handleExportFiltered("csv")}
          onExportFilteredJson={() => void handleExportFiltered("json")}
        />
      }
    >
      {({ rows, headers }) => (
        <>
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
              const selectedLogs = selectedRows.map(
                (row) => row.cells.find((cell) => cell.info.header === "raw")?.value as AuditLog,
              );

              return (
                <>
                  <AuditLogBulkActions
                    onCancel={getBatchActionProps().onCancel}
                    logs={selectedLogs}
                    onExportCsv={() => handleExportCsv(selectedLogs)}
                    onExportJson={() => handleExportJson(selectedLogs)}
                  />

                  <Table size="lg">
                    <TableHead>
                      <TableRow>
                        <TableSelectAll {...getSelectionProps()} />

                        {headers
                          .filter((header) => header.key !== "raw")
                          .map((header) => {
                            const { key, ...headerProps } = getHeaderProps({ header });

                            return (
                              <TableHeader key={key} {...headerProps}>
                                {header.header}
                              </TableHeader>
                            );
                          })}
                      </TableRow>
                    </TableHead>

                    <TableBody>
                      {rows.map((row) => {
                        const raw = row.cells.find((cell) => cell.info.header === "raw")
                          ?.value as AuditLog;

                        const { key, ...rowProps } = getRowProps({ row });

                        return (
                          <TableRow key={key} {...rowProps}>
                            <TableSelectRow {...getSelectionProps({ row })} />

                            {row.cells.map((cell) => {
                              if (cell.info.header === "raw") return null;

                              if (cell.info.header === "result") {
                                return (
                                  <TableCell key={cell.id}>
                                    <TableStatusTag
                                      status={String(cell.value)}
                                      kind={
                                        cell.value === "success"
                                          ? "green"
                                          : cell.value === "failure"
                                            ? "red"
                                            : "gray"
                                      }
                                    />
                                  </TableCell>
                                );
                              }

                              if (cell.info.header === "actions") {
                                return (
                                  <RowActionsCell key={cell.id}>
                                    <AuditLogActionsMenu log={raw} onView={() => handleView(raw)} />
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
                </>
              );
            }}
          </DataTable>

          {hasMore && (
            <div className="audit-page__load-more">
              <Button
                kind="secondary"
                disabled={isFetching || !nextCursor?.cursor_id || !nextCursor?.cursor_created_at}
                onClick={() => setActiveCursor(nextCursor)}
              >
                {isFetching ? "Loading…" : "Load more"}
              </Button>
            </div>
          )}
        </>
      )}
    </DataTableShell>
  );
}
