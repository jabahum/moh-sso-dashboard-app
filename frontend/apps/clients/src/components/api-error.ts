/** The server's error message (`data.error.message`, or an older `data.message`), else the fallback. */
export function getApiErrorMessage(error: unknown, fallback: string): string {
  const data = (error as { data?: { error?: { message?: unknown }; message?: unknown } } | null)
    ?.data;
  for (const message of [data?.error?.message, data?.message]) {
    if (typeof message === "string" && message.trim() !== "") return message;
  }
  return fallback;
}
