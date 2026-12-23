import {
  Button,
  CodeSnippet,
  DataTable,
  InlineNotification,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  Tag,
  TextInput,
} from "@carbon/react";
import { View } from "@carbon/react/icons";
import { useMemo, useState } from "react";

import { useListRbacAuditEventsQuery } from "../api";
import type { RbacAuditEvent } from "../types";
import { DataTableShell, usePagedRows } from "@moh-sso/framework";
import { getApiErrorMessage } from "./workspace/workspace-helpers";

// A date, or a date and time with a time zone: what the server accepts.
const auditTimePattern = /^\d{4}-\d{2}-\d{2}(T\d{2}:\d{2}(:\d{2}(\.\d+)?)?(Z|[+-]\d{2}:\d{2}))?$/;
const auditTimeHelp = "Use a date (2026-06-01) or a date and time (2026-06-01T00:00:00Z).";

/** A time filter is sent only once it is complete, never half typed. */
function auditTime(value: string): { value: string; invalid: boolean } {
  const trimmed = value.trim();
  if (!trimmed) return { value: "", invalid: false };
  const valid = auditTimePattern.test(trimmed) && !Number.isNaN(Date.parse(trimmed));
  return { value: valid ? trimmed : "", invalid: !valid };
}

function auditErrorMessage(error: unknown): string {
  const message = getApiErrorMessage(error, "");
  if (!message) return "The server did not answer. Check your connection and try again.";
  if (message === "request failed") {
    return "The server could not read the audit trail. Try again; if it keeps failing, ask an administrator to check the backend logs.";
  }
  return `${message.charAt(0).toUpperCase()}${message.slice(1)}.`;
}

const headers = [
  { key: "createdAt", header: "Date" },
  { key: "action", header: "Action" },
  { key: "resource", header: "Resource" },
  { key: "systemClientId", header: "System" },
  { key: "roleName", header: "Role" },
  { key: "permissionKey", header: "Permission" },
  { key: "actorUserId", header: "Actor" },
  { key: "actions", header: "Actions" },
  { key: "raw", header: "Raw" },
];

export function AuditTrailPanel() {
  const [actor, setActor] = useState("");
  const [systemClientId, setSystemClientId] = useState("");
  const [roleName, setRoleName] = useState("");
  const [permissionKey, setPermissionKey] = useState("");
  const [action, setAction] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [selectedEvent, setSelectedEvent] = useState<RbacAuditEvent | null>(null);

  const fromTime = auditTime(from);
  const toTime = auditTime(to);

  const { data, isFetching, isError, error, refetch } = useListRbacAuditEventsQuery({
    actor,
    systemClientId,
    roleName,
    permissionKey,
    action,
    from: fromTime.value,
    to: toTime.value,
    limit: 100,
  });

  const auditEvents = useMemo(() => data ?? [], [data]);
  const rows = useMemo(
    () =>
      auditEvents.map((event) => ({
        ...event,
        resource: [event.resourceType, event.resourceId].filter(Boolean).join(": "),
        actions: "View",
        raw: event,
      })),
    [auditEvents],
  );
  const { pageRows, pagination } = usePagedRows(rows, {
    resetKey: [actor, systemClientId, roleName, permissionKey, action, from, to].join("|"),
  });

  const clearFilters = () => {
    setActor("");
    setSystemClientId("");
    setRoleName("");
    setPermissionKey("");
    setAction("");
    setFrom("");
    setTo("");
  };

  return (
    <section>
      <DataTableShell
        title="Audit Trail"
        description="Review RBAC governance changes, sync activity, role mappings, and permission changes."
        rows={pageRows}
        headers={headers}
        getRowId={(row) => row.id}
        isLoading={isFetching}
        loadingDescription="Loading RBAC audit events..."
        emptyTitle={isError ? "Audit events did not load" : "No RBAC audit events found"}
        emptyDescription={
          isError
            ? "Nothing is shown because the audit trail could not be read."
            : "Try changing the filters or perform an RBAC governance action."
        }
        filters={
          <div className="rbac-audit-filters">
            <TextInput
              id="rbac-audit-actor"
              labelText="Actor user ID"
              value={actor}
              onChange={(event) => setActor(event.target.value)}
            />
            <TextInput
              id="rbac-audit-system"
              labelText="System client ID"
              value={systemClientId}
              onChange={(event) => setSystemClientId(event.target.value)}
            />
            <TextInput
              id="rbac-audit-role"
              labelText="Role"
              value={roleName}
              onChange={(event) => setRoleName(event.target.value)}
            />
            <TextInput
              id="rbac-audit-permission"
              labelText="Permission"
              value={permissionKey}
              onChange={(event) => setPermissionKey(event.target.value)}
            />
            <TextInput
              id="rbac-audit-action"
              labelText="Action"
              value={action}
              onChange={(event) => setAction(event.target.value)}
            />
            <TextInput
              id="rbac-audit-from"
              labelText="From"
              placeholder="2026-06-01T00:00:00Z"
              value={from}
              invalid={fromTime.invalid}
              invalidText={auditTimeHelp}
              onChange={(event) => setFrom(event.target.value)}
            />
            <TextInput
              id="rbac-audit-to"
              labelText="To"
              placeholder="2026-06-30T23:59:59Z"
              value={to}
              invalid={toTime.invalid}
              invalidText={auditTimeHelp}
              onChange={(event) => setTo(event.target.value)}
            />
            <div className="rbac-audit-actions">
              <Button kind="secondary" size="sm" onClick={clearFilters}>
                Clear
              </Button>
              <Button kind="ghost" size="sm" onClick={() => refetch()}>
                Refresh
              </Button>
            </div>
          </div>
        }
        topContent={
          <>
            {isError && (
              <InlineNotification
                kind="error"
                lowContrast
                title="Unable to load RBAC audit trail"
                subtitle={auditErrorMessage(error)}
              />
            )}
            {selectedEvent && (
              <AuditEventDetail event={selectedEvent} onClose={() => setSelectedEvent(null)} />
            )}
          </>
        }
      >
        {({ rows, headers }) => (
          <DataTable rows={rows} headers={headers}>
            {({ rows, headers, getHeaderProps, getRowProps }) => (
              <Table size="lg">
                <TableHead>
                  <TableRow>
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
                      ?.value as RbacAuditEvent;
                    const { key, ...rowProps } = getRowProps({ row });

                    return (
                      <TableRow key={key} {...rowProps}>
                        {row.cells.map((cell) => {
                          if (cell.info.header === "raw") return null;
                          if (cell.info.header === "action") {
                            return (
                              <TableCell key={cell.id}>
                                <Tag type={tagForAction(String(cell.value))}>
                                  {cell.value || "unknown"}
                                </Tag>
                              </TableCell>
                            );
                          }
                          if (cell.info.header === "actions") {
                            return (
                              <TableCell key={cell.id}>
                                <Button
                                  kind="ghost"
                                  renderIcon={View}
                                  size="sm"
                                  aria-label="View RBAC audit event"
                                  onClick={() => setSelectedEvent(raw)}
                                >
                                  View
                                </Button>
                              </TableCell>
                            );
                          }
                          return <TableCell key={cell.id}>{formatCellValue(cell.value)}</TableCell>;
                        })}
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            )}
          </DataTable>
        )}
      </DataTableShell>
      {pagination}
    </section>
  );
}

function AuditEventDetail({ event, onClose }: { event: RbacAuditEvent; onClose: () => void }) {
  return (
    <div className="rbac-audit-detail">
      <div className="rbac-audit-detail__header">
        <div>
          <h4>{event.action}</h4>
          <small>{event.createdAt}</small>
        </div>
        <Button kind="ghost" size="sm" onClick={onClose}>
          Close
        </Button>
      </div>
      <dl className="rbac-audit-detail__meta">
        <div>
          <dt>Resource</dt>
          <dd>{[event.resourceType, event.resourceId].filter(Boolean).join(": ") || "—"}</dd>
        </div>
        <div>
          <dt>System</dt>
          <dd>{event.systemClientId || "—"}</dd>
        </div>
        <div>
          <dt>Role</dt>
          <dd>{event.roleName || "—"}</dd>
        </div>
        <div>
          <dt>Permission</dt>
          <dd>{event.permissionKey || "—"}</dd>
        </div>
        <div>
          <dt>Actor</dt>
          <dd>{event.actorUserId || "system"}</dd>
        </div>
      </dl>
      <CodeSnippet type="multi" feedback="Copied audit details">
        {JSON.stringify(event.details ?? {}, null, 2)}
      </CodeSnippet>
    </div>
  );
}

function formatCellValue(value: unknown) {
  if (typeof value !== "string") return "—";
  return value.trim() || "—";
}

function tagForAction(action: string) {
  if (action.includes("removed") || action.includes("deleted")) return "red";
  if (action.includes("assigned") || action.includes("created") || action.includes("added"))
    return "green";
  if (action.includes("updated") || action.includes("sync")) return "blue";
  return "gray";
}
