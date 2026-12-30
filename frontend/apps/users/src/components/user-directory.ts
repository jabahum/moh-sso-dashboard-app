/* Pure helpers for the Users table: sorting, work-area labels and bulk work. */

export type UserSortKey = "name" | "lastLogin";
export type SortDirection = "ASC" | "DESC" | "NONE";
export type UserSort = { key: UserSortKey; direction: SortDirection };

/** A person's work area as the Users table lists it. */
export type UserWorkArea = {
  userId: string;
  contextId: string;
  name: string;
  contextType: string;
  scopeMode: string;
  isDefault: boolean;
  viaGroup: boolean;
};

type Sortable = {
  username: string;
  firstName?: string;
  lastName?: string;
  lastLoginAt?: string | null;
};

export function displayName(user: Sortable): string {
  return [user.firstName, user.lastName].filter(Boolean).join(" ") || user.username;
}

/** Next state when a header is clicked: a new column starts at its natural order. */
export function nextSort(current: UserSort | null, key: UserSortKey): UserSort | null {
  const first: SortDirection = key === "lastLogin" ? "DESC" : "ASC";
  const second: SortDirection = first === "ASC" ? "DESC" : "ASC";
  if (!current || current.key !== key || current.direction === "NONE") {
    return { key, direction: first };
  }
  if (current.direction === first) return { key, direction: second };
  return null;
}

/** Sorts a copy; people who never signed in stay last either way. */
export function sortUsers<T extends Sortable>(users: T[], sort: UserSort | null): T[] {
  if (!sort || sort.direction === "NONE") return users;
  const sign = sort.direction === "ASC" ? 1 : -1;
  return [...users].sort((a, b) => {
    if (sort.key === "name") {
      return (
        sign * displayName(a).localeCompare(displayName(b), undefined, { sensitivity: "base" })
      );
    }
    const at = a.lastLoginAt ? Date.parse(a.lastLoginAt) : NaN;
    const bt = b.lastLoginAt ? Date.parse(b.lastLoginAt) : NaN;
    if (Number.isNaN(at) || Number.isNaN(bt)) {
      return Number.isNaN(at) === Number.isNaN(bt) ? 0 : Number.isNaN(at) ? 1 : -1;
    }
    return sign * (at - bt);
  });
}

/** "Masaka" + "DISTRICT" → "Masaka district"; no repeat when the name has it. */
export function areaName(name: string, contextType: string): string {
  const type = contextType.toLowerCase().replace(/_/g, " ");
  if (type === "national") return `${name} (national)`;
  return name.toLowerCase().endsWith(type) ? name : `${name} ${type}`;
}

/** What the Health context cell shows for one person. */
export function workAreaSummary(areas: UserWorkArea[] | undefined): {
  label: string;
  note?: string;
} {
  if (!areas || areas.length === 0) return { label: "Uganda (national)", note: "Default" };
  const [first, ...rest] = areas;
  const notes: string[] = [];
  if (first.viaGroup) notes.push("Through a group");
  if (rest.length > 0) notes.push(`+${rest.length} more`);
  return { label: areaName(first.name, first.contextType), note: notes.join(" · ") || undefined };
}

export type LimitedRunOptions = {
  /**
   * How long to pause every request after this error before trying the same
   * item again, or undefined to count it as failed. See waitForRateLimit.
   */
  pauseAfter?: (error: unknown) => number | undefined;
  /** Called when a pause starts, with the time it ends. */
  onPause?: (until: number) => void;
  /** Called once per item, when it is done or has failed for good. */
  onSettled?: () => void;
};

/** Pauses one item may cause before it counts as failed. */
const MAX_PAUSES = 3;

/**
 * Runs fn for every item, a few at a time, and reports which failed, so one
 * bad account does not stop the rest. An error options.pauseAfter recognises,
 * such as the server's rate limit, holds every request and retries the item.
 */
export async function forEachLimited<T>(
  items: T[],
  limit: number,
  fn: (item: T) => Promise<void>,
  options: LimitedRunOptions = {},
): Promise<{ done: T[]; failed: { item: T; error: unknown }[] }> {
  const done: T[] = [];
  const failed: { item: T; error: unknown }[] = [];
  let next = 0;
  let pausedUntil = 0;
  let paused: Promise<void> = Promise.resolve();
  const worker = async () => {
    while (next < items.length) {
      const item = items[next++];
      for (let pauses = 0; ; pauses += 1) {
        await paused;
        try {
          await fn(item);
          done.push(item);
          break;
        } catch (error) {
          const wait = pauses < MAX_PAUSES ? options.pauseAfter?.(error) : undefined;
          if (wait === undefined) {
            failed.push({ item, error });
            break;
          }
          const until = Date.now() + wait;
          if (until > pausedUntil) {
            pausedUntil = until;
            paused = new Promise((resolve) => setTimeout(resolve, wait));
            options.onPause?.(until);
          }
        }
      }
      options.onSettled?.();
    }
  };
  await Promise.all(Array.from({ length: Math.max(1, Math.min(limit, items.length)) }, worker));
  return { done, failed };
}

/** The server counts requests in one-minute windows (backend ratelimit). */
export const RATE_LIMIT_WINDOW_MS = 60_000;

/** A pause long enough for the server's rate-limit window to start again. */
export function waitForRateLimit(error: unknown): number | undefined {
  const status = (error as { status?: unknown } | null)?.status;
  return status === 429 ? RATE_LIMIT_WINDOW_MS : undefined;
}

/** "ada, bob and 3 others" */
export function nameList(names: string[], max = 3): string {
  if (names.length <= max) {
    return names.length <= 1
      ? (names[0] ?? "")
      : `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`;
  }
  const rest = names.length - max;
  return `${names.slice(0, max).join(", ")} and ${rest} other${rest === 1 ? "" : "s"}`;
}

/** Where someone is in signing up, from Keycloak still asking them for a password. */
export type SignUpState = "invite-pending" | "invited-when-enabled" | "must-set-password";

export const SIGN_UP_LABELS: Record<SignUpState, string> = {
  "invite-pending": "Invite pending",
  "invited-when-enabled": "Invited when enabled",
  "must-set-password": "Must set a new password",
};

export function signUpState(user: {
  enabled?: boolean;
  isActive?: boolean;
  requirePwdChange?: boolean;
  lastLoginAt?: string | null;
}): SignUpState | null {
  if (!user.requirePwdChange) return null;
  // Someone who has signed in before was given a temporary password.
  if (user.lastLoginAt) return "must-set-password";
  return (user.enabled ?? user.isActive ?? false) ? "invite-pending" : "invited-when-enabled";
}

/** Who enabling emailed a link to set a password, and whose email failed. */
export function enableInvites(results: { username: string; onboardingEmail?: string }[]): {
  emailed: string[];
  failed: string[];
} {
  return {
    emailed: results.filter((r) => r.onboardingEmail === "sent").map((r) => r.username),
    failed: results.filter((r) => r.onboardingEmail === "failed").map((r) => r.username),
  };
}
