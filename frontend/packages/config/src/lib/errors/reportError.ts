import { mapErrorToMessage } from "./errorMessages";
import type { BackendErrorCode } from "./errorTypes";

/**
 * Error reporting for the portal and its modules, as in OpenMRS's
 * esm-error-handling: a module reports an error once, and the portal shell shows
 * it to the user (a toast) and logs it.
 *
 *   try { await save(); } catch (error) { reportError(error, { source: "reports" }); }
 *   promise.catch(createErrorHandler("reports"));
 *
 * Reports travel as a window event, so every copy of this package on a page, and
 * shells of any version, see the same stream.
 */
export const PORTAL_ERROR_EVENT = "moh-sso:error";

export type ReportedError = {
  /** The original value that was thrown or rejected. */
  error: unknown;
  /** A message to show the user. */
  message: string;
  /** A short heading for the notification. */
  title: string;
  /** The backend error code, when the error came from the portal API. */
  code?: string;
  /** The backend request id, to quote to support. */
  requestId?: string;
  /** The module or feature that reported it. */
  source?: string;
  /** False when the error is only logged, with no notification. */
  notify: boolean;
};

export type ReportErrorOptions = {
  source?: string;
  title?: string;
  /** Set false to log without showing the user anything. Default true. */
  notify?: boolean;
};

type ApiErrorBody = { error?: { code?: string; message?: string }; meta?: { requestId?: string } };

/** The user-facing message, backend code and request id in any thrown value. */
export function describeError(
  error: unknown,
): Pick<ReportedError, "message" | "code" | "requestId"> {
  if (typeof error === "string" && error.trim()) return { message: error };
  if (error && typeof error === "object") {
    // RTK Query errors: { status, data } where data is the portal's error envelope.
    const status = (error as { status?: unknown }).status;
    if (status === "FETCH_ERROR") return { message: "The server could not be reached" };
    if (status === "TIMEOUT_ERROR") return { message: "The server took too long to respond" };
    const data = (error as { data?: unknown }).data;
    if (status !== undefined && data && typeof data === "object") {
      const body = data as ApiErrorBody;
      const code = body.error?.code;
      return {
        message: mapErrorToMessage(code as BackendErrorCode | undefined, body.error?.message),
        ...(code ? { code } : {}),
        ...(body.meta?.requestId ? { requestId: body.meta.requestId } : {}),
      };
    }
    if (typeof status === "number") return { message: `The request failed (HTTP ${status})` };
    const message = (error as { message?: unknown }).message;
    if (typeof message === "string" && message.trim()) return { message };
  }
  return { message: "Something went wrong" };
}

/** Logs an error and, unless `notify` is false, asks the portal to show it. */
export function reportError(error: unknown, options: ReportErrorOptions = {}): ReportedError {
  const report: ReportedError = {
    error,
    ...describeError(error),
    title: options.title ?? "Something went wrong",
    notify: options.notify ?? true,
    ...(options.source ? { source: options.source } : {}),
  };
  console.error(options.source ? `[${options.source}]` : "[portal]", report.message, error);
  if (typeof window !== "undefined" && typeof window.dispatchEvent === "function") {
    window.dispatchEvent(new CustomEvent<ReportedError>(PORTAL_ERROR_EVENT, { detail: report }));
  }
  return report;
}

/** A catch handler that reports what it receives: `promise.catch(createErrorHandler("reports"))`. */
export function createErrorHandler(
  source: string,
  options: Omit<ReportErrorOptions, "source"> = {},
) {
  return (error: unknown): void => {
    reportError(error, { ...options, source });
  };
}

/** Calls `listener` for every reported error on the page. Returns an unsubscribe function. */
export function onReportedError(listener: (report: ReportedError) => void): () => void {
  if (typeof window === "undefined") return () => {};
  const handle = (event: Event) => listener((event as CustomEvent<ReportedError>).detail);
  window.addEventListener(PORTAL_ERROR_EVENT, handle);
  return () => window.removeEventListener(PORTAL_ERROR_EVENT, handle);
}
