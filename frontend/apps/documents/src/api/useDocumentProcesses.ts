import { useEffect, useState } from "react";

import type { DocumentProcess } from "../types/documents.types";
import { useGetDocumentProcessesQuery } from "./document.api";

/** How often a spreadsheet still being processed is checked. */
export const PROCESSING_POLL_MS = 3000;

export function getLatestProcess(processes: DocumentProcess[]): DocumentProcess | undefined {
  if (processes.length === 0) return undefined;
  return [...processes].sort(
    (a, b) => new Date(b.created_at ?? 0).getTime() - new Date(a.created_at ?? 0).getTime(),
  )[0];
}

/** A document's status: its latest process's, else the document's own. */
export function documentStatus(processes: DocumentProcess[], fallback: string | undefined): string {
  return (getLatestProcess(processes)?.status || fallback || "UNKNOWN").toUpperCase();
}

export function isStillProcessing(status: string | undefined): boolean {
  const value = (status ?? "").toUpperCase();
  return value === "PENDING" || value === "PROCESSING";
}

/**
 * A spreadsheet's processes, checked every few seconds only while it is
 * PENDING or PROCESSING. Polling stops once processing finishes; reprocessing
 * refetches (the mutation invalidates the processes), which starts it again.
 */
export function useDocumentProcesses(
  documentId: string | undefined,
  options: { processable: boolean; documentStatus?: string; intervalMs?: number },
) {
  const { processable, documentStatus: fallback, intervalMs = PROCESSING_POLL_MS } = options;
  const [polling, setPolling] = useState(true);
  const query = useGetDocumentProcessesQuery(documentId ?? "", {
    skip: !documentId || !processable,
    pollingInterval: processable && polling ? intervalMs : 0,
  });
  const processes = query.data ?? [];
  const latest = getLatestProcess(processes);
  const status = documentStatus(processes, fallback);
  const processing = isStillProcessing(status);

  useEffect(() => {
    setPolling(processing);
  }, [processing]);

  return { ...query, processes, latest, status, isProcessing: processing };
}
