/** The message the API gave for a failed request, or fallback. */
export function getApiErrorMessage(error: unknown, fallback: string): string {
  if (!error || typeof error !== "object") {
    return fallback;
  }
  const maybeError = error as {
    data?: { message?: unknown; error?: { message?: unknown } };
    error?: unknown;
  };
  if (typeof maybeError.data?.error?.message === "string") return maybeError.data.error.message;
  if (typeof maybeError.data?.message === "string") return maybeError.data.message;
  if (typeof maybeError.error === "string") return maybeError.error;
  return fallback;
}
