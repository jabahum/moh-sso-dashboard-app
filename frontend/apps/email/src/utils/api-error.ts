type ErrorBody = {
  error?: { code?: unknown; message?: unknown };
  message?: unknown;
};

/**
 * The message the backend sent with a failed request. The backend answers
 * errors with `{ error: { code, message } }`; `fallback` is used when there is
 * no readable message, as for a network failure.
 */
export function apiErrorMessage(error: unknown, fallback: string): string {
  if (typeof error === "object" && error !== null && "data" in error) {
    const data = (error as { data?: unknown }).data;
    if (typeof data === "object" && data !== null) {
      const body = data as ErrorBody;
      if (typeof body.error?.message === "string" && body.error.message.trim()) {
        return body.error.message;
      }
      if (typeof body.message === "string" && body.message.trim()) {
        return body.message;
      }
    }
  }
  return fallback;
}

/** Whether a failed request was refused for sending too many requests (429). */
export function isRateLimited(error: unknown): boolean {
  return (
    typeof error === "object" &&
    error !== null &&
    "status" in error &&
    (error as { status?: unknown }).status === 429
  );
}
