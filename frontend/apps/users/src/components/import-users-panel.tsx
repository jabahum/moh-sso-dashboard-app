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
import { FormInlineAlert, usePanelActions } from "@moh-sso/framework";
import { useImportUsersMutation, usePreviewUserImportMutation } from "../api";
import type { UserImportResult } from "../types";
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

export function ImportUsersPanel({ onClose }: { onClose: () => void }) {
  const active = useRef(true);
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
    };
  }, []);
  const [csv, setCSV] = useState("");
  const [filename, setFilename] = useState("");
  const [enabled, setEnabled] = useState(true);
  const [emailVerified, setEmailVerified] = useState(false);
  const [reading, setReading] = useState(false);
  const [error, setError] = useState("");
  const [reviewed, setReviewed] = useState(false);
  const [report, setReport] = useState<UserImportResult | null>(null);
  const [completed, setCompleted] = useState(false);
  const [previewImport, { isLoading: previewing }] = usePreviewUserImportMutation();
  const [importUsers, { isLoading: importing }] = useImportUsersMutation();
  const [running, setRunning] = useState(false);
  const busy = reading || previewing || importing || running;
  const clearReview = () => {
    setReport(null);
    setReviewed(false);
    setCompleted(false);
    setError("");
  };
  const preview = async () => {
    setError("");
    setReviewed(false);
    setReport(null);
    setCompleted(false);
    try {
      setReport(await previewImport({ csv, enabled, email_verified: emailVerified }).unwrap());
    } catch (failure) {
      setError(
        getApiErrorMessage(failure, "Unable to preview this file. Check the CSV and retry."),
      );
    }
  };
  const execute = async () => {
    if (!reviewed || !report?.review_token || busy) return;
    setError("");
    setRunning(true);
    const token = report.review_token;
    let offset = 0;
    let progress: UserImportResult = {
      ...report,
      created: 0,
      failed: 0,
      skipped: 0,
      ready: report.ready,
    };
    try {
      while (active.current && offset < report.rows.length) {
        const batch = await importUsers({
          csv,
          enabled,
          email_verified: emailVerified,
          review_token: token,
          offset,
        }).unwrap();
        if (!active.current) return;
        const updates = new Map(batch.rows.map((row) => [row.row, row]));
        progress = {
          ...progress,
          rows: progress.rows.map((row) => updates.get(row.row) ?? row),
          created: progress.created + batch.created,
          failed: progress.failed + batch.failed,
          skipped: progress.skipped + batch.skipped,
          next_offset: batch.next_offset,
          done: batch.done,
        };
        setReport(progress);
        if (batch.done) break;
        if (batch.next_offset <= offset)
          throw new Error("Import made no progress. Preview again before retrying.");
        offset = batch.next_offset;
      }
      setReport({ ...progress, ready: 0 });
      setCompleted(true);
      setReviewed(false);
    } catch (failure) {
      if (!active.current) return;
      const rows = progress.rows.map((row) =>
        row.status === "ready"
          ? {
              ...row,
              status: "not_processed" as const,
              message:
                "Creation not confirmed. Preview again to check whether this account exists.",
            }
          : row,
      );
      setReport({
        ...progress,
        rows,
        ready: 0,
        failed: rows.filter((row) => row.status === "failed" || row.status === "not_processed")
          .length,
        skipped: rows.filter((row) => ["invalid", "duplicate", "exists"].includes(row.status))
          .length,
      });
      setCompleted(true);
      setReviewed(false);
      setError(
        getApiErrorMessage(
          failure,
          "The import could not be confirmed. Preview again to check which accounts exist before retrying.",
        ),
      );
    } finally {
      setRunning(false);
    }
  };
  const exportResults = () => {
    if (!report) return;
    const rows = report.rows.map((row) =>
      [
        row.row,
        row.username,
        row.email,
        row.first_name,
        row.last_name,
        row.status,
        row.message,
        row.user_id ?? "",
      ]
        .map(csvCell)
        .join(","),
    );
    downloadCSV(
      "user-import-results.csv",
      ["row,username,email,first_name,last_name,status,message,user_id", ...rows].join("\r\n"),
    );
  };
  usePanelActions(
    <>
      {error && <FormInlineAlert title="User import needs attention" subtitle={error} />}
      {busy && (
        <InlineLoading
          description={
            reading ? "Reading CSV…" : previewing ? "Checking users…" : "Creating accounts…"
          }
        />
      )}
      <div className="moh-panel-actions__buttons">
        <Button kind="secondary" disabled={busy} onClick={onClose}>
          {completed ? "Done" : "Cancel"}
        </Button>
        {report && (
          <Button kind="secondary" disabled={busy} onClick={exportResults}>
            Download results
          </Button>
        )}
        {!report || completed ? (
          <Button disabled={busy || !csv} onClick={() => void preview()}>
            {completed ? "Preview file again" : "Validate and preview"}
          </Button>
        ) : (
          <Button disabled={busy || !reviewed || report.ready === 0} onClick={() => void execute()}>
            Import {report.ready} {report.ready === 1 ? "user" : "users"}
          </Button>
        )}
      </div>
    </>,
  );

  return (
    <Stack gap={5} className="moh-panel-content user-import">
      <div className="moh-panel-intro">
        <strong>Upload, review, and create accounts</strong>
        <p>
          Import up to 100 users from a UTF-8 CSV, at most 512 KiB. Existing accounts will be
          skipped. New accounts receive the standard user role; manage additional roles afterward.
        </p>
        <p>
          Account creation requests an onboarding email through the existing delivery flow. Delivery
          failures can be retried from the user’s row menu.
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
          if (!file.name.toLowerCase().endsWith(".csv") || file.size > 512 * 1024) {
            setError("Choose a .csv file of at most 512 KiB.");
            return;
          }
          setReading(true);
          try {
            setCSV(await file.text());
            setFilename(file.name);
          } catch {
            setError("Unable to read this file. Select it again.");
          } finally {
            setReading(false);
          }
        }}
      />
      {filename && <p>Selected: {filename}</p>}
      <p>
        Closing this panel stops subsequent batches. An account already being created may still
        finish; preview the file again before retrying.
      </p>
      <p>
        Required columns: <code>username,email,first_name,last_name</code>. Extra columns, including
        passwords and roles, are rejected.
      </p>
      <Checkbox
        id="import-users-enabled"
        labelText="Enable new accounts"
        disabled={busy || completed}
        checked={enabled}
        onChange={(_, { checked }) => {
          clearReview();
          setEnabled(checked);
        }}
      />
      <Checkbox
        id="import-users-email-verified"
        labelText="Mark email addresses as already verified"
        disabled={busy || completed}
        checked={emailVerified}
        onChange={(_, { checked }) => {
          clearReview();
          setEmailVerified(checked);
        }}
      />
      {report && (
        <>
          <h3>{completed ? "Import results" : running ? "Import progress" : "Review import"}</h3>
          <p role="status">
            {completed
              ? `${report.created} created · ${report.skipped} skipped · ${report.failed} failed or interrupted`
              : running
                ? `${report.created} created so far · ${report.failed} failed`
                : `${report.ready} ready to create · ${report.skipped} skipped`}
          </p>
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
                {report.rows.map((row) => (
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
          {!completed && !running && report.ready > 0 && (
            <Checkbox
              id="import-users-reviewed"
              disabled={busy}
              checked={reviewed}
              labelText={`I reviewed ${report.ready} new ${report.ready === 1 ? "account" : "accounts"} and understand onboarding emails will be requested.`}
              onChange={(_, { checked }) => setReviewed(checked)}
            />
          )}
          {completed && report.failed > 0 && (
            <p>
              Preview the file again before retrying. Accounts created during this attempt will be
              skipped.
            </p>
          )}
        </>
      )}
    </Stack>
  );
}
