import { Accordion, AccordionItem, Button, CodeSnippet, CopyButton, Tag } from "@carbon/react";
import { Filter } from "@carbon/react/icons";
import { formatDateTime, formatRelativeTime } from "@moh-sso/framework";
import type { ReactNode } from "react";

import type { AuditLog } from "../types";

import "./AuditLogDrawer.scss";

type JsonRecord = Record<string, unknown>;

/** A filter the panel can ask the audit list to apply. */
export type AuditPanelFilter = {
  userId?: string;
  action?: string;
  ip?: string;
  clientId?: string;
};

const SENSITIVE_KEY_PATTERN =
  /(authorization|cookie|password|secret|token|verifier|credential|session|refresh|access_token|id_token)/i;

const REQUEST_ID_KEYS = ["request_id", "requestId", "trace_id", "traceId"];
const CORRELATION_ID_KEYS = ["correlation_id", "correlationId"];
const PATH_KEYS = ["path", "url", "request_path", "requestPath", "route"];
const METHOD_KEYS = ["method", "request_method", "requestMethod"];
const STATUS_KEYS = ["status", "status_code", "statusCode"];
const LATENCY_KEYS = ["latency_ms", "latencyMs", "duration_ms", "durationMs"];
const BEFORE_KEYS = ["before", "before_state", "previous", "old", "old_value", "oldValue"];
const AFTER_KEYS = ["after", "after_state", "current", "new", "new_value", "newValue"];
const PEOPLE_KEYS = ["ip", "user_agent", "client_id", "country", "city", "success"];
/** Keys of events a connected system sent through the platform API. */
const APPLICATION_KEYS = [
  "source",
  "oauth_client_id",
  "event_id",
  "occurred_at",
  "received_at",
  "outcome",
  "actor_user_id",
  "username",
  "resource_type",
  "resource_id",
  "details",
];

/** Keys the panel already shows as fields, so "Other details" leaves them out. */
const SHOWN_KEYS = new Set([
  ...REQUEST_ID_KEYS,
  ...CORRELATION_ID_KEYS,
  ...PATH_KEYS,
  ...METHOD_KEYS,
  ...STATUS_KEYS,
  ...LATENCY_KEYS,
  ...BEFORE_KEYS,
  ...AFTER_KEYS,
  ...PEOPLE_KEYS,
  ...APPLICATION_KEYS,
]);

const API_CALL_PREFIX = "API_CALL:";

const STATUS_TEXT: Record<number, string> = {
  200: "OK",
  201: "Created",
  202: "Accepted",
  204: "No content",
  301: "Moved",
  302: "Redirect",
  304: "Not modified",
  400: "Bad request",
  401: "Not signed in",
  403: "Forbidden",
  404: "Not found",
  405: "Method not allowed",
  409: "Conflict",
  413: "Too large",
  422: "Invalid",
  429: "Too many requests",
  500: "Server error",
  502: "Bad gateway",
  503: "Unavailable",
  504: "Timed out",
};

export function AuditLogPanel({
  log,
  onFilter,
}: {
  log: AuditLog | null;
  onFilter?: (filter: AuditPanelFilter) => void;
}) {
  if (!log) return null;

  const metadata = toRecord(log.metadata);
  const isApiCall = log.action.startsWith(API_CALL_PREFIX);
  const route =
    firstString(metadata, PATH_KEYS) || (isApiCall ? log.action.slice(API_CALL_PREFIX.length) : "");
  const method = firstString(metadata, METHOD_KEYS).toUpperCase();
  const status = Number(firstString(metadata, STATUS_KEYS)) || null;
  const latency = firstString(metadata, LATENCY_KEYS);
  const requestId = firstString(metadata, REQUEST_ID_KEYS);
  const correlationId = firstString(metadata, CORRELATION_ID_KEYS);
  const success = typeof log.success === "boolean" ? log.success : booleanValue(metadata.success);
  const ip = log.ip || stringValue(metadata.ip);
  const clientId = log.clientId || stringValue(metadata.client_id);
  const userAgent = stringValue(metadata.user_agent);
  const fromSystem = metadata.source === "application";
  const resource = [stringValue(metadata.resource_type), stringValue(metadata.resource_id)]
    .filter(Boolean)
    .join(" ");
  const location = [stringValue(metadata.city), stringValue(metadata.country)]
    .filter(Boolean)
    .join(", ");

  const before = firstPresent(metadata, BEFORE_KEYS);
  const after = firstPresent(metadata, AFTER_KEYS);
  const changes = diffRecords(before, after);
  const redacted = toRecord(redactSensitive(metadata));
  const otherDetails = Object.entries(redacted).filter(([key]) => !SHOWN_KEYS.has(key));
  const systemDetails = fromSystem ? Object.entries(toRecord(redacted.details)) : [];
  const rawMetadata = omitKeys(redacted, [...BEFORE_KEYS, ...AFTER_KEYS]);

  const title = isApiCall
    ? [method, route].filter(Boolean).join(" ") || log.action
    : humanize(log.action);

  return (
    <div className="audit-log-panel">
      <header className="audit-log-panel__header">
        <p className="audit-log-panel__eyebrow">
          {isApiCall ? "API call" : eventCategory(log.action)}
        </p>
        <h3
          className={
            isApiCall
              ? "audit-log-panel__title audit-log-panel__title--code"
              : "audit-log-panel__title"
          }
        >
          {title}
        </h3>
        <p className="audit-log-panel__time">
          <time dateTime={log.createdAt}>{formatDateTime(log.createdAt)}</time>
          <span aria-hidden="true"> · </span>
          <span>{formatRelativeTime(log.createdAt)}</span>
        </p>

        <div className="audit-log-panel__tags" aria-label="Outcome">
          {status !== null ? (
            <Tag type={statusTagType(status)} size="md">
              {status} {statusText(status)}
            </Tag>
          ) : (
            success !== null && (
              <Tag type={success ? "green" : "red"} size="md">
                {success ? "Succeeded" : "Failed"}
              </Tag>
            )
          )}
          {latency && (
            <Tag type="gray" size="md">
              {latency} ms
            </Tag>
          )}
          {clientId && (
            <Tag type="cyan" size="md">
              {clientId}
            </Tag>
          )}
        </div>
      </header>

      <Section title="Who">
        <Field label="Actor" value={log.username || (log.userId ? "" : "System")} />
        <Field label="User ID" value={log.userId} copy />
        <Field label="IP address" value={ip} copy />
        <Field
          label="Browser"
          value={userAgent && <span title={userAgent}>{describeUserAgent(userAgent)}</span>}
        />
        <Field label="System" value={clientId} />
        <Field label="Location" value={location} />
      </Section>

      {fromSystem && (
        <Section title="Sent by a connected system">
          <Field label="System" value={clientId} />
          <Field label="System's event ID" value={stringValue(metadata.event_id)} copy />
          <Field label="Done to" value={resource} />
          <Field
            label="Happened"
            value={
              stringValue(metadata.occurred_at) && formatDateTime(stringValue(metadata.occurred_at))
            }
          />
          <Field
            label="Received"
            value={
              stringValue(metadata.received_at) && formatDateTime(stringValue(metadata.received_at))
            }
          />
          <Field label="Service client" value={stringValue(metadata.oauth_client_id)} />
        </Section>
      )}

      {systemDetails.length > 0 && (
        <Section title="Details">
          {systemDetails.map(([key, value]) => (
            <Field key={key} label={humanize(key)} value={stringifyCompact(value)} />
          ))}
        </Section>
      )}

      {(isApiCall || method || route || requestId) && (
        <Section title="Request">
          <Field label="Method" value={method} />
          <Field label="Route" value={route && <code>{route}</code>} />
          <Field label="Status" value={status !== null ? `${status} ${statusText(status)}` : ""} />
          <Field label="Latency" value={latency && `${latency} ms`} />
          <Field label="Request ID" value={requestId} copy />
          <Field
            label="Correlation ID"
            value={correlationId !== requestId ? correlationId : ""}
            copy
          />
        </Section>
      )}

      {(before !== undefined || after !== undefined) && (
        <Section title="Changes" grid={false}>
          {changes.length > 0 && (
            <div className="audit-log-panel__changes" role="table" aria-label="Changed values">
              <div className="audit-log-panel__change audit-log-panel__change--head" role="row">
                <span role="columnheader">Field</span>
                <span role="columnheader">Before</span>
                <span role="columnheader">After</span>
              </div>
              {changes.map((change) => (
                <div className="audit-log-panel__change" role="row" key={change.path}>
                  <strong role="cell">{change.path}</strong>
                  <span role="cell">{stringifyCompact(change.before)}</span>
                  <span role="cell">{stringifyCompact(change.after)}</span>
                </div>
              ))}
            </div>
          )}
          <div className="audit-log-panel__diff">
            <DiffBlock title="Before" value={before} />
            <DiffBlock title="After" value={after} />
          </div>
        </Section>
      )}

      {otherDetails.length > 0 && (
        <Section title="Other details">
          {otherDetails.map(([key, value]) => (
            <Field key={key} label={humanize(key)} value={stringifyCompact(value)} />
          ))}
        </Section>
      )}

      <Section title="Event">
        <Field label="Event ID" value={log.id} copy />
        <Field label="Action" value={<code>{log.action}</code>} />
      </Section>

      {onFilter && (
        <div className="audit-log-panel__actions">
          {log.userId && (
            <Button
              kind="tertiary"
              size="sm"
              renderIcon={Filter}
              onClick={() => onFilter({ userId: log.userId })}
            >
              Events by this person
            </Button>
          )}
          <Button
            kind="tertiary"
            size="sm"
            renderIcon={Filter}
            onClick={() => onFilter({ action: log.action })}
          >
            Events of this type
          </Button>
          {ip && (
            <Button kind="tertiary" size="sm" renderIcon={Filter} onClick={() => onFilter({ ip })}>
              Events from this IP
            </Button>
          )}
          {clientId && (
            <Button
              kind="tertiary"
              size="sm"
              renderIcon={Filter}
              onClick={() => onFilter({ clientId })}
            >
              Events from this system
            </Button>
          )}
        </div>
      )}

      <Accordion align="start" size="sm" className="audit-log-panel__raw">
        <AccordionItem title="Raw metadata">
          <p className="audit-log-panel__secondary">
            Passwords, tokens, cookies and other secrets are shown as [redacted].
          </p>
          <CodeSnippet type="multi" wrapText feedback="Copied">
            {JSON.stringify(rawMetadata, null, 2)}
          </CodeSnippet>
        </AccordionItem>
      </Accordion>
    </div>
  );
}

function Section({
  title,
  grid = true,
  children,
}: {
  title: string;
  grid?: boolean;
  children: ReactNode;
}) {
  return (
    <section className="audit-log-panel__section" aria-label={title}>
      <h4>{title}</h4>
      {grid ? <dl className="audit-log-panel__list">{children}</dl> : children}
    </section>
  );
}

/** One label and value. Renders nothing when there is no value, so empty fields take no space. */
function Field({
  label,
  value,
  copy = false,
}: {
  label: string;
  value: ReactNode;
  copy?: boolean;
}) {
  if (value === null || value === undefined || value === false || value === "") return null;

  return (
    <div className="audit-log-panel__field">
      <dt>{label}</dt>
      <dd>
        <span
          className={
            copy ? "audit-log-panel__value audit-log-panel__mono" : "audit-log-panel__value"
          }
        >
          {value}
        </span>
        {copy && typeof value === "string" && (
          <CopyButton
            className="audit-log-panel__copy"
            iconDescription={`Copy ${label.toLowerCase()}`}
            feedback="Copied"
            onClick={() => void navigator.clipboard?.writeText(value)}
          />
        )}
      </dd>
    </div>
  );
}

function DiffBlock({ title, value }: { title: string; value: unknown }) {
  return (
    <div className="audit-log-panel__diff-block">
      <span>{title}</span>
      <CodeSnippet type="multi" wrapText>
        {JSON.stringify(redactSensitive(value), null, 2)}
      </CodeSnippet>
    </div>
  );
}

function statusText(status: number) {
  if (STATUS_TEXT[status]) return STATUS_TEXT[status];
  if (status >= 500) return "Server error";
  if (status >= 400) return "Client error";
  if (status >= 300) return "Redirect";
  return "OK";
}

function statusTagType(status: number) {
  if (status >= 500) return "red" as const;
  if (status >= 400) return "magenta" as const;
  if (status >= 300) return "blue" as const;
  return "green" as const;
}

/** Turns a user agent string into "Chrome 158 on macOS". Unknown agents come back as their first word. */
export function describeUserAgent(agent: string): string {
  const browser =
    match(agent, /Edg(?:e|A|iOS)?\/(\d+)/, "Edge") ||
    match(agent, /OPR\/(\d+)/, "Opera") ||
    match(agent, /Firefox\/(\d+)/, "Firefox") ||
    match(agent, /(?:Chrome|CriOS)\/(\d+)/, "Chrome") ||
    match(agent, /Version\/(\d+)[\d.]* .*Safari\//, "Safari");

  const os = /iPhone|iPad|iPod/.test(agent)
    ? "iOS"
    : /Android/.test(agent)
      ? "Android"
      : /Windows/.test(agent)
        ? "Windows"
        : /Mac OS X|Macintosh/.test(agent)
          ? "macOS"
          : /CrOS/.test(agent)
            ? "ChromeOS"
            : /Linux/.test(agent)
              ? "Linux"
              : "";

  if (!browser) return agent.split(/[\s(]/)[0] || agent;
  return os ? `${browser} on ${os}` : browser;
}

function match(agent: string, pattern: RegExp, name: string) {
  const found = agent.match(pattern);
  return found ? `${name} ${found[1]}` : "";
}

function eventCategory(action: string) {
  const [first] = action.split(/[.:]/);
  return humanize(first || "Event");
}

/** USER_LOGIN → "User login", report_manager → "Report manager". */
function humanize(value: string) {
  const words = value
    .replace(/[_.:-]+/g, " ")
    .trim()
    .toLowerCase();
  return words ? words[0].toUpperCase() + words.slice(1) : value;
}

function toRecord(value: unknown): JsonRecord {
  if (!value || typeof value !== "object" || Array.isArray(value)) {
    return {};
  }

  return value as JsonRecord;
}

function stringValue(value: unknown): string {
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") return String(value);
  return "";
}

function booleanValue(value: unknown): boolean | null {
  if (typeof value === "boolean") return value;
  if (value === "true") return true;
  if (value === "false") return false;
  return null;
}

function firstString(record: JsonRecord, keys: string[]) {
  for (const key of keys) {
    const value = stringValue(record[key]);
    if (value) return value;
  }

  return "";
}

function firstPresent(record: JsonRecord, keys: string[]) {
  for (const key of keys) {
    if (record[key] !== undefined && record[key] !== null) {
      return record[key];
    }
  }

  return undefined;
}

function omitKeys(record: unknown, keys: string[]) {
  const source = toRecord(record);
  const blocked = new Set(keys);

  return Object.fromEntries(Object.entries(source).filter(([key]) => !blocked.has(key)));
}

function redactSensitive(value: unknown): unknown {
  if (Array.isArray(value)) {
    return value.map(redactSensitive);
  }

  if (!value || typeof value !== "object") {
    return value;
  }

  return Object.fromEntries(
    Object.entries(value as JsonRecord).map(([key, current]) => [
      key,
      SENSITIVE_KEY_PATTERN.test(key) ? "[redacted]" : redactSensitive(current),
    ]),
  );
}

type Change = {
  path: string;
  before: unknown;
  after: unknown;
};

function diffRecords(before: unknown, after: unknown): Change[] {
  const previous = toRecord(before);
  const current = toRecord(after);
  const keys = Array.from(new Set([...Object.keys(previous), ...Object.keys(current)])).sort();

  return keys
    .filter((key) => JSON.stringify(previous[key]) !== JSON.stringify(current[key]))
    .slice(0, 12)
    .map((key) => ({
      path: key,
      before: redactSensitive(previous[key]),
      after: redactSensitive(current[key]),
    }));
}

function stringifyCompact(value: unknown) {
  if (value === undefined) return "—";
  if (value === null) return "null";
  if (typeof value === "string") return value || "—";
  if (typeof value === "number" || typeof value === "boolean") return String(value);

  return JSON.stringify(value);
}
