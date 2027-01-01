/**
 * The message the server gave for a failed request, or fallback. Backend
 * errors come as `{ error: { code, message } }`; a few older routes send
 * `{ message }`. Kept in the shell because it builds against the released
 * @moh-sso/ui.
 */
export function apiErrorMessage(error: unknown, fallback: string): string {
  const data = (error as { data?: { error?: { message?: unknown }; message?: unknown } } | null)
    ?.data;
  if (typeof data?.error?.message === "string" && data.error.message.trim()) {
    return data.error.message;
  }
  if (typeof data?.message === "string" && data.message.trim()) return data.message;
  return fallback;
}

/** Whether a failed request was refused by a rate limit (HTTP 429). */
export function isRateLimited(error: unknown): boolean {
  return (error as { status?: unknown } | null)?.status === 429;
}
