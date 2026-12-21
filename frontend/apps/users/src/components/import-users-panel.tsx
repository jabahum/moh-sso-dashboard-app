import {
  Button,
  Checkbox,
  InlineLoading,
  Stack,
  Tag,
  Table,
  TableHead,
  TableBody,
  TableRow,
  TableHeader,
  TableCell,
} from "@carbon/react";
import { useEffect, useRef, useState } from "react";
import { useSelector } from "react-redux";
import {
  DataTablePagination,
  FormInlineAlert,
  formatDateTime,
  selectUser,
  usePanelActions,
} from "@moh-sso/framework";
import {
  useGetUserImportJobQuery,
  useImportUsersMutation,
  useLazyDownloadUserImportResultsQuery,
  useListUserImportJobsQuery,
  usePreviewUserImportMutation,
  useRetryUserImportJobMutation,
} from "../api";
import type { UserImportResult, UserImportRow } from "../types";
import { getApiErrorMessage } from "./api-error";
import "./user-components.scss";

function downloadCSV(name: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: "text/csv;charset=utf-8" }));
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = name;
  anchor.click();
  URL.revokeObjectURL(url);
}
function csvCell(value: string | number) {
  const text = String(value);
  const safe = /^[=+@\t\r-]/.test(text) ? "'" + text : text;
  return '"' + safe.replaceAll('"', '""') + '"';
}
function exportPreview(report: UserImportResult) {
  downloadCSV(
    "user-import-preview.csv",
    [
      "row,username,email,first_name,last_name,status,message",
      ...report.rows.map((row) =>
        [row.row, row.username, row.email, row.first_name, row.last_name, row.status, row.message]
          .map(csvCell)
          .join(","),
      ),
    ].join("\r\n"),
  );
}
function ImportRows({ rows }: { rows: UserImportRow[] }) {
  return (
    <div className="moh-panel-table user-import__table">
      <Table size="sm" aria-label="User import rows">
        <TableHead>
          <TableRow>
            {["CSV line", "Username", "Email", "Name", "Status", "Details"].map((label) => (
              <TableHeader key={label}>{label}</TableHeader>
            ))}
          </TableRow>
        </TableHead>
        <TableBody>
          {rows.map((row) => (
            <TableRow key={row.row}>
              <TableCell>{row.row}</TableCell>
              <TableCell>{row.username || "—"}</TableCell>
              <TableCell>{row.email || "—"}</TableCell>
              <TableCell>
                {row.first_name} {row.last_name}
              </TableCell>
              <TableCell>
                <Tag
                  type={
                    row.status === "created" || row.status === "ready"
                      ? "green"
                      : row.status === "processing"
                        ? "blue"
                        : row.status === "exists"
                          ? "gray"
                          : "red"
                  }
                >
                  {row.status.replaceAll("_", " ")}
                </Tag>
              </TableCell>
              <TableCell>{row.message}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}

type Props = { onClose: () => void };
export function ImportUsersPanel({ onClose }: Props) {
  const user = useSelector(selectUser);
  const storageKey = `user-import-job:${user?.id ?? ""}`;
  const [jobID, setJobID] = useState<string | null>(() => {
    try {
      return localStorage.getItem(storageKey);
    } catch {
      return null;
    }
  });
  const selectJob = (id: string | null) => {
    setJobID(id);
    try {
      if (id) localStorage.setItem(storageKey, id);
      else localStorage.removeItem(storageKey);
    } catch {
      /* storage may be unavailable */
    }
  };
  return jobID ? (
    <UserImportJobPanel key={jobID} id={jobID} onSelect={selectJob} onClose={onClose} />
  ) : (
    <UploadUsersPanel onSelect={selectJob} onClose={onClose} />
  );
}
function UploadUsersPanel({
  onClose,
  onSelect,
}: Props & { onSelect: (id: string | null) => void }) {
  const [csv, setCSV] = useState("");
  const [filename, setFilename] = useState("");
  const [enabled, setEnabled] = useState(true);
  const [verified, setVerified] = useState(false);
  const [reading, setReading] = useState(false);
  const [error, setError] = useState("");
  const [reviewed, setReviewed] = useState(false);
  const [report, setReport] = useState<UserImportResult | null>(null);
  const [requestID, setRequestID] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);
  const [previewImport, { isLoading: previewing }] = usePreviewUserImportMutation();
  const [queueImport, { isLoading: queueing }] = useImportUsersMutation();
  const {
    data: recent = [],
    isError: jobsError,
    refetch: refreshJobs,
  } = useListUserImportJobsQuery();
  const busy = reading || previewing || queueing;
  const clearReview = () => {
    setReport(null);
    setReviewed(false);
    setRequestID("");
    setPage(1);
    setError("");
  };
  const preview = async () => {
    setError("");
    setReviewed(false);
    setPage(1);
    try {
      setReport(await previewImport({ csv, enabled, email_verified: verified }).unwrap());
      setRequestID(crypto.randomUUID());
    } catch (failure) {
      setReport(null);
      setError(
        getApiErrorMessage(failure, "Unable to preview this CSV. Check the file and retry."),
      );
    }
  };
  const queue = async () => {
    if (!reviewed || !report?.review_token || !requestID || busy) return;
    setError("");
    try {
      const job = await queueImport({
        csv,
        enabled,
        email_verified: verified,
        review_token: report.review_token,
        request_id: requestID,
        filename,
      }).unwrap();
      onSelect(job.id);
    } catch (failure) {
      setError(
        getApiErrorMessage(
          failure,
          "Unable to confirm submission. Check recent imports or retry; the same request ID prevents duplicate jobs.",
        ),
      );
    }
  };
  usePanelActions(
    <>
      {error && <FormInlineAlert title="User import needs attention" subtitle={error} />}
      {busy && (
        <InlineLoading
          description={
            reading ? "Reading CSV…" : previewing ? "Checking accounts…" : "Queuing import…"
          }
        />
      )}
      <div className="moh-panel-actions__buttons">
        <Button kind="secondary" disabled={busy} onClick={onClose}>
          Cancel
        </Button>
        {report && (
          <Button kind="secondary" disabled={busy} onClick={() => exportPreview(report)}>
            Download preview
          </Button>
        )}
        {report ? (
          <Button disabled={busy || !reviewed || report.ready === 0} onClick={() => void queue()}>
            Start background import
          </Button>
        ) : (
          <Button disabled={busy || !csv} onClick={() => void preview()}>
            Validate and preview
          </Button>
        )}
      </div>
    </>,
  );
  return (
    <Stack gap={5} className="moh-panel-content user-import">
      <div className="moh-panel-intro">
        <strong>Import up to 2,000 users</strong>
        <p>
          Upload a UTF-8 CSV of at most 2 MiB. Review new accounts, then let the background worker
          create them. You can close the panel or leave the page while it runs.
        </p>
        <p>
          Existing accounts are skipped. New accounts receive the standard user role and an
          onboarding email is requested through the normal creation flow. Manage additional roles
          afterward.
        </p>
      </div>
      <Button
        kind="tertiary"
        size="sm"
        disabled={busy}
        onClick={() =>
          downloadCSV(
            "users-template.csv",
            "username,email,first_name,last_name\r\njane.doe,jane.doe@example.org,Jane,Doe\r\n",
          )
        }
      >
        Download CSV template
      </Button>
      <label htmlFor="users-import-file">CSV file</label>
      <input
        id="users-import-file"
        type="file"
        accept=".csv,text/csv"
        disabled={busy}
        onChange={async (event) => {
          clearReview();
          setCSV("");
          setFilename("");
          const file = event.target.files?.[0];
          if (!file) return;
          if (!file.name.toLowerCase().endsWith(".csv") || file.size > 2 * 1024 * 1024) {
            setError("Choose a .csv file of at most 2 MiB.");
            return;
          }
          setReading(true);
          try {
            const data = await file.arrayBuffer();
            setCSV(new TextDecoder("utf-8", { fatal: true }).decode(data));
            setFilename(file.name);
          } catch {
            setError("Unable to read this file. Save it as UTF-8 CSV and select it again.");
          } finally {
            setReading(false);
          }
        }}
      />
      {filename && <p>Selected: {filename}</p>}
      <p>
        Required columns: <code>username,email,first_name,last_name</code>. Password and role
        columns are rejected.
      </p>
      <Checkbox
        id="import-users-enabled"
        labelText="Enable new accounts"
        checked={enabled}
        disabled={busy}
        onChange={(_, { checked }) => {
          clearReview();
          setEnabled(checked);
        }}
      />
      <Checkbox
        id="import-users-verified"
        labelText="Mark email addresses as already verified"
        checked={verified}
        disabled={busy}
        onChange={(_, { checked }) => {
          clearReview();
          setVerified(checked);
        }}
      />
      {report && (
        <>
          <h3>Review import</h3>
          <p role="status">
            {report.ready} ready to create · {report.skipped} skipped
          </p>
          <ImportRows rows={report.rows.slice((page - 1) * pageSize, page * pageSize)} />
          <DataTablePagination
            page={page}
            pageSize={pageSize}
            totalItems={report.rows.length}
            onChange={({ page, pageSize }) => {
              setPage(page);
              setPageSize(pageSize);
            }}
          />
          {report.ready > 0 && (
            <Checkbox
              id="import-users-reviewed"
              disabled={busy}
              checked={reviewed}
              labelText={`I reviewed ${report.ready} new ${report.ready === 1 ? "account" : "accounts"} and understand onboarding emails will be requested.`}
              onChange={(_, { checked }) => setReviewed(checked)}
            />
          )}
        </>
      )}
      <details>
        <summary>Recent imports ({recent.length})</summary>
        {jobsError ? (
          <>
            <p>Recent imports could not be loaded.</p>
            <Button kind="tertiary" onClick={() => void refreshJobs()}>
              Refresh imports
            </Button>
          </>
        ) : recent.length === 0 ? (
          <p>No imports yet.</p>
        ) : (
          <ul className="user-import__recent">
            {recent.map((job) => (
              <li key={job.id}>
                <Button kind="tertiary" onClick={() => onSelect(job.id)}>
                  {job.filename} · {job.status} · {formatDateTime(job.created_at)}
                </Button>
              </li>
            ))}
          </ul>
        )}
      </details>
    </Stack>
  );
}
function UserImportJobPanel({
  id,
  onClose,
  onSelect,
}: Props & { id: string; onSelect: (id: string | null) => void }) {
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);
  const [poll, setPoll] = useState(true);
  const [error, setError] = useState("");
  const retryID = useRef(crypto.randomUUID());
  const {
    data: job,
    isLoading,
    isError,
    isFetching,
    refetch,
  } = useGetUserImportJobQuery(
    { id, offset: (page - 1) * pageSize, limit: pageSize },
    {
      pollingInterval: poll ? 2000 : 0,
      skipPollingIfUnfocused: true,
      refetchOnMountOrArgChange: true,
    },
  );
  const [download, { isFetching: exporting }] = useLazyDownloadUserImportResultsQuery();
  const [retry, { isLoading: retrying }] = useRetryUserImportJobMutation();
  const active = job?.status === "queued" || job?.status === "running";
  useEffect(() => {
    if (job) setPoll(job.status === "queued" || job.status === "running");
  }, [job]);
  const exportResults = async () => {
    setError("");
    try {
      downloadCSV("user-import-results.csv", await download(id).unwrap());
    } catch (failure) {
      setError(getApiErrorMessage(failure, "Unable to download results. Retry the download."));
    }
  };
  const retryFailed = async () => {
    setError("");
    try {
      const next = await retry({ id, request_id: retryID.current }).unwrap();
      onSelect(next.id);
    } catch (failure) {
      setError(
        getApiErrorMessage(
          failure,
          "Unable to confirm retry. Check recent imports or retry this request.",
        ),
      );
    }
  };
  usePanelActions(
    <>
      {error && <FormInlineAlert title="Import action failed" subtitle={error} />}
      <div className="moh-panel-actions__buttons">
        <Button kind="secondary" onClick={onClose}>
          {active ? "Continue in background" : "Done"}
        </Button>
        {job && (
          <Button kind="secondary" disabled={exporting} onClick={() => void exportResults()}>
            {exporting ? "Downloading…" : "Download results"}
          </Button>
        )}
        {job && !active && job.failed > 0 && (
          <Button disabled={retrying} onClick={() => void retryFailed()}>
            {retrying ? "Queuing retry…" : "Retry failed rows"}
          </Button>
        )}
        <Button kind="ghost" disabled={retrying} onClick={() => onSelect(null)}>
          Start another import
        </Button>
      </div>
    </>,
  );
  if (isLoading) return <InlineLoading description="Loading import progress…" />;
  if (!job || isError)
    return (
      <Stack gap={4}>
        <FormInlineAlert
          title="Import progress unavailable"
          subtitle="The worker continues independently. Retry loading progress, or find the job in recent imports."
        />
        <Button kind="tertiary" disabled={isFetching} onClick={() => void refetch()}>
          Retry progress
        </Button>
      </Stack>
    );
  return (
    <Stack gap={5} className="moh-panel-content user-import">
      <div className="moh-panel-intro">
        <strong>{job.filename}</strong>
        <Tag type={active ? "blue" : job.status === "failed" ? "red" : "green"}>
          {job.status === "completed" && job.failed > 0 ? "Completed with errors" : job.status}
        </Tag>
        <p>
          {active
            ? "The backend worker is processing this import. You can close the panel and return to check progress."
            : "Results are saved. Download them or retry failed rows; existing accounts are checked again before retrying."}
        </p>
      </div>
      <progress
        className="user-import__progress"
        aria-label="User import progress"
        max={job.total || 1}
        value={job.processed}
      />
      <p role="status">
        {job.processed} of {job.total} processed · {job.created} created · {job.skipped} skipped ·{" "}
        {job.failed} failed
      </p>
      {job.error && <FormInlineAlert title="Import stopped" subtitle={job.error} />}
      {isFetching && <small>Refreshing progress…</small>}
      <ImportRows rows={job.rows} />
      <DataTablePagination
        page={page}
        pageSize={pageSize}
        totalItems={job.total}
        onChange={({ page, pageSize }) => {
          setPage(page);
          setPageSize(pageSize);
        }}
      />
    </Stack>
  );
}
