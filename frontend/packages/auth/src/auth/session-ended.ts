/**
 * True when a failed session check means the session has ended: the server
 * answered 401. Server errors (5xx), rate limits and network failures
 * (FETCH_ERROR, TIMEOUT_ERROR) are not: the user stays signed in.
 *
 * Accepts an RTK Query error ({ status }), or what a rejected
 * `queryFulfilled` / `unwrap()` throws ({ error: { status } }).
 */
export function sessionEnded(failure: unknown): boolean {
  if (!failure || typeof failure !== "object") return false;
  const record = failure as { status?: unknown; error?: unknown };
  if (record.status === 401) return true;
  const inner = record.error;
  return Boolean(
    inner && typeof inner === "object" && (inner as { status?: unknown }).status === 401,
  );
}
