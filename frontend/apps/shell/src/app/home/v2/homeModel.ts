// Pure helpers for the signed-in Home page. No React and no path aliases, so
// scripts/home-model.test.mjs can run them under plain Node.

export type NoticeLevel = "INFO" | "SUCCESS" | "WARNING" | "CRITICAL";

export type Notice = {
  id: string;
  title: string;
  summary: string | null;
  level: NoticeLevel;
  tag: string | null;
  client_ids?: string[];
  publish_at: string | null;
  published_at?: string | null;
  expires_at: string | null;
  is_pinned: boolean;
  priority: number;
};

export type SystemName = { clientId: string; displayName: string };

export type AssignedIssue = {
  issue_id: string;
  issue_code: string;
  issue: string;
  program?: string | null;
  district?: string | null;
  status?: string | null;
  priority?: string | null;
  date_reported?: string | null;
};

const time = (value: string | null | undefined) => {
  if (!value) return undefined;
  const ms = Date.parse(value);
  return Number.isNaN(ms) ? undefined : ms;
};

export function isActiveNotice(notice: Notice, now: number): boolean {
  const from = time(notice.publish_at);
  const until = time(notice.expires_at);
  return (from === undefined || from <= now) && (until === undefined || until > now);
}

export function isMaintenanceNotice(notice: Notice): boolean {
  return /maintenance/i.test(notice.tag ?? "");
}

function byImportance(a: Notice, b: Notice): number {
  if (a.is_pinned !== b.is_pinned) return a.is_pinned ? -1 : 1;
  if (a.priority !== b.priority) return b.priority - a.priority;
  return (time(b.published_at ?? b.publish_at) ?? 0) - (time(a.published_at ?? a.publish_at) ?? 0);
}

/**
 * A notice is for the person when it names no system or names one they can open.
 * Without system ids (the server already scoped the list to the person), every notice counts.
 */
export function concernsUser(notice: Notice, mySystemIds?: ReadonlySet<string>): boolean {
  if (!mySystemIds) return true;
  const ids = notice.client_ids ?? [];
  return ids.length === 0 || ids.some((id) => mySystemIds.has(id));
}

/** The one notice worth a banner: active maintenance, or a critical notice, for the person's systems. */
export function selectBannerNotice(
  notices: Notice[],
  mySystemIds: ReadonlySet<string> | undefined,
  now: number,
): Notice | undefined {
  return notices
    .filter((n) => isActiveNotice(n, now) && concernsUser(n, mySystemIds))
    .filter((n) => isMaintenanceNotice(n) || n.level === "CRITICAL")
    .sort(byImportance)[0];
}

export function selectForYou(
  notices: Notice[],
  mySystemIds: ReadonlySet<string> | undefined,
  now: number,
  limit = 3,
): Notice[] {
  return notices
    .filter((n) => isActiveNotice(n, now) && concernsUser(n, mySystemIds))
    .sort(byImportance)
    .slice(0, limit);
}

export function affectedSystemNames(notice: Notice, systems: SystemName[]): string[] {
  const names = new Map(systems.map((s) => [s.clientId, s.displayName]));
  return (notice.client_ids ?? []).map((id) => names.get(id)).filter((n): n is string => !!n);
}

export function noticeKind(notice: Notice): { label: string; tone: "warning" | "error" | "info" } {
  if (isMaintenanceNotice(notice)) return { label: "Maintenance", tone: "warning" };
  if (notice.level === "CRITICAL") return { label: "Urgent", tone: "error" };
  if (notice.level === "WARNING") return { label: "Important", tone: "warning" };
  return { label: notice.tag?.trim() || "Info", tone: "info" };
}

// ------------------------------------------------------------- recently used

export const RECENT_APPS_KEY = "moh.home.recentApps";
export const MAX_RECENT_APPS = 4;

export type RecentApp = { id: string; at: number };

type KeyValueStore = Pick<Storage, "getItem" | "setItem">;

export function readRecentApps(store: KeyValueStore | undefined): RecentApp[] {
  try {
    const parsed: unknown = JSON.parse(store?.getItem(RECENT_APPS_KEY) ?? "[]");
    if (!Array.isArray(parsed)) return [];
    return parsed
      .filter((e): e is RecentApp => typeof e?.id === "string" && typeof e?.at === "number")
      .slice(0, MAX_RECENT_APPS);
  } catch {
    return [];
  }
}

export function recordRecentApp(store: KeyValueStore | undefined, id: string, now: number): void {
  if (!store || !id) return;
  const next = [{ id, at: now }, ...readRecentApps(store).filter((e) => e.id !== id)].slice(
    0,
    MAX_RECENT_APPS,
  );
  try {
    store.setItem(RECENT_APPS_KEY, JSON.stringify(next));
  } catch {
    // Storage full or blocked: recently used is a convenience, so skip it.
  }
}

export function usedLabel(at: number, now: number): string {
  const day = (ms: number) => {
    const d = new Date(ms);
    return Date.UTC(d.getFullYear(), d.getMonth(), d.getDate());
  };
  const days = Math.round((day(now) - day(at)) / 86_400_000);
  if (days <= 0) return "Opened today";
  if (days === 1) return "Opened yesterday";
  return `Opened ${days} days ago`;
}

// ------------------------------------------------------------- your access

const ABILITIES: Array<{ needs: string; better?: string; plain: string; betterPlain?: string }> = [
  { needs: "metrics:read", plain: "View dashboards" },
  {
    needs: "data_quality:read",
    better: "data_quality:write",
    plain: "Review data checks",
    betterPlain: "Run and review data checks",
  },
  {
    needs: "issue_tracker:read",
    better: "issue_tracker:write",
    plain: "Follow reported issues",
    betterPlain: "Report and track issues",
  },
  { needs: "surveillance:read", plain: "View surveillance data" },
  { needs: "outbreak:access", plain: "Work on outbreaks" },
  { needs: "report_browser:read", plain: "Browse reports" },
  { needs: "report_scheduler:create", plain: "Schedule reports" },
  {
    needs: "documents:read",
    better: "documents:write",
    plain: "Read documents",
    betterPlain: "Upload and read documents",
  },
  { needs: "announcements:write", plain: "Write announcements" },
  { needs: "users:write", plain: "Manage user accounts" },
];

/** What the person can do, in plain words, from permissions and the systems they can open. */
export function plainAbilities(
  permissions: readonly string[],
  systemNames: readonly string[],
  maxSystems = 3,
  area?: string,
): string[] {
  const has = new Set(permissions);
  const abilities = ABILITIES.filter((a) => has.has(a.needs)).map((a) => {
    const text = a.better && has.has(a.better) ? (a.betterPlain ?? a.plain) : a.plain;
    return area && a.needs === "metrics:read" ? `View ${area} dashboards` : text;
  });
  const shown = systemNames.slice(0, maxSystems).map((name) => `Open ${name}`);
  const rest = systemNames.length - shown.length;
  if (rest > 0) shown.push(`Open ${rest} more ${rest === 1 ? "application" : "applications"}`);
  return [...abilities, ...shown];
}

// ------------------------------------------------------------- greeting

export function greeting(hour: number): string {
  if (hour < 12) return "Good morning";
  if (hour < 17) return "Good afternoon";
  return "Good evening";
}

export function actionSummary(count: number): string {
  if (count === 0) return "Nothing needs your action right now.";
  if (count === 1) return "1 thing needs you today.";
  return `${count} things need you today.`;
}

const CLOSED_ISSUE = /^(resolved|closed)$/i;

export function openAssignedIssues(issues: AssignedIssue[]): AssignedIssue[] {
  return issues.filter((i) => !CLOSED_ISSUE.test(i.status?.trim() ?? ""));
}

export function issueBadge(issue: AssignedIssue): {
  label: string;
  tone: "error" | "warning" | "info";
} {
  const priority = issue.priority?.trim().toLowerCase() ?? "";
  if (priority === "high" || priority === "critical" || priority === "urgent") {
    return { label: `${issue.priority!.trim()} priority`, tone: "error" };
  }
  if (priority === "medium") return { label: "Medium priority", tone: "warning" };
  const status = issue.status?.trim().replace(/_/g, " ") || "Open";
  return { label: status.charAt(0).toUpperCase() + status.slice(1), tone: "info" };
}

// ------------------------------------------------------------- action items

export type Tone = "error" | "warning" | "info";

export type AppRef = { id: string; name: string; icon?: string };

/** One row of "Needs your action", whatever its source. */
export type ActionItem = {
  id: string;
  app: AppRef;
  section: string;
  title: string;
  detail: string;
  badge: { label: string; tone: Tone };
  link: { label: string; to: string };
  sample?: boolean;
};

export const ISSUE_TRACKER_PATH = "/apps/dwh/issue-tracker/issues";

export function issueToAction(issue: AssignedIssue, app: AppRef): ActionItem {
  const where = [issue.program, issue.district].filter(Boolean).join(", ");
  return {
    id: `issue-${issue.issue_id}`,
    app,
    section: "Registered Issues",
    title: "Issue assigned to you",
    detail: `${issue.issue}${where ? ` · ${where}` : ""}`,
    badge: issueBadge(issue),
    link: {
      label: "Open issue",
      to: `${ISSUE_TRACKER_PATH}?issueCode=${encodeURIComponent(issue.issue_code)}`,
    },
  };
}

/** "Due today", "Due in 2 days", "Overdue", from a due time. */
export function dueBadge(due: number, now: number): { label: string; tone: Tone } {
  const days = Math.ceil((due - now) / 86_400_000);
  if (days < 0) return { label: "Overdue", tone: "error" };
  if (days === 0) return { label: "Due today", tone: "warning" };
  if (days === 1) return { label: "Due tomorrow", tone: "warning" };
  return { label: `Due in ${days} days`, tone: days <= 3 ? "warning" : "info" };
}

/** "Masaka" from "Masaka district", "national" for the country: how Home names an area in a sentence. */
export function areaInSentence(
  name: string | undefined,
  contextType: string | undefined,
): string | undefined {
  if (!name) return undefined;
  if ((contextType ?? "").toUpperCase() === "NATIONAL") return "national";
  return (
    name.replace(/\s+(district|region|city|municipality|sub-?county|facility)$/i, "").trim() || name
  );
}
