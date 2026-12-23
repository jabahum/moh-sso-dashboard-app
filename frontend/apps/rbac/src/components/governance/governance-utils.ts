/** The message the API gave for a failed call, or the fallback. */
export function apiError(error: unknown, fallback: string) {
  if (typeof error !== "object" || error === null) return fallback;
  const value = error as { data?: { error?: { message?: string }; message?: string } };
  return value.data?.error?.message || value.data?.message || fallback;
}

/** Splits "a, b,,c" into ["a", "b", "c"]. */
export function toList(value: string) {
  return value
    .split(",")
    .map((item) => item.trim())
    .filter(Boolean);
}

/** Turns "client:role, client:other" into { client: ["role", "other"] }. */
export function toClientRoles(value: string) {
  return toList(value).reduce<Record<string, string[]>>((acc, entry) => {
    const [clientId, role] = entry.split(":").map((part) => part.trim());
    if (clientId && role) {
      acc[clientId] = [...(acc[clientId] ?? []), role];
    }
    return acc;
  }, {});
}

/** Plain words for a status or action key such as "remove-permission". */
export function humanize(value: string) {
  const text = value.replace(/[-_]/g, " ").trim();
  return text ? text.charAt(0).toUpperCase() + text.slice(1) : value;
}
