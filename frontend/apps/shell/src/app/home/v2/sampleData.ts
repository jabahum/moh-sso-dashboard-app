// Sample content for Home's panels that have no backend yet: data-check tasks,
// access requests, due dates and the systems a notice affects. Shown only when
// config.js sets homeSampleData, and always labelled, so nobody mistakes it for
// their own work. Dates are relative to now so a preview never looks stale.
import {
  dueBadge,
  type ActionItem,
  type AppRef,
  type Notice,
  type RecentApp,
} from "./homeModel.ts";

const DAY = 86_400_000;
const HELP = "/apps/settings/about";

export const SAMPLE_APPS = {
  data: { id: "data-statistics", name: "Data & Statistics" },
  clims: { id: "clims", name: "CLIMS" },
  partners: { id: "partners", name: "Partner Portal", icon: "partners" },
  portal: { id: "dashboard-web", name: "Portal" },
} satisfies Record<string, AppRef>;

export type SampleNotice = Notice & { affects: string[]; when: string };

function day(ms: number, withTime = false): string {
  return new Intl.DateTimeFormat(undefined, {
    weekday: "short",
    day: "numeric",
    month: "short",
    ...(withTime ? { hour: "2-digit", minute: "2-digit", hour12: false } : {}),
  }).format(new Date(ms));
}

/** The next Saturday 18:00 to Sunday 06:00, at least two days away. */
export function sampleMaintenanceWindow(now: number): { start: number; end: number } {
  const start = new Date(now + 2 * DAY);
  start.setDate(start.getDate() + ((6 - start.getDay() + 7) % 7));
  start.setHours(18, 0, 0, 0);
  return { start: start.getTime(), end: start.getTime() + 12 * 3_600_000 };
}

export function sampleActions(
  now: number,
  apps: Partial<Record<keyof typeof SAMPLE_APPS, AppRef>> = {},
): ActionItem[] {
  const app = { ...SAMPLE_APPS, ...apps };
  const approved = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" }).format(
    new Date(now - 7 * DAY),
  );
  return [
    {
      id: "sample-dqa",
      app: app.data,
      section: "Data Validation",
      title: "Flagged records in Masaka district",
      detail: "Rule COM-01: ACT dispensed during ACT stock-out",
      badge: dueBadge(now - DAY, now),
      link: { label: "Review flags", to: "/apps/dwh/data-validation" },
      sample: true,
    },
    {
      id: "sample-issue",
      app: app.data,
      section: "Registered Issues",
      title: "Issue assigned to you",
      detail: "Malaria cases above the weekly threshold in Kalungu HC III",
      badge: dueBadge(now + 2 * DAY, now),
      link: { label: "Open issue", to: "/apps/dwh/issue-tracker/issues" },
      sample: true,
    },
    {
      id: "sample-access",
      app: app.portal,
      section: "Your access request",
      title: app.partners.name,
      detail: `Approved ${approved}. An admin still has to switch it on.`,
      badge: { label: "Approved, not active yet", tone: "info" },
      link: { label: "View request", to: HELP },
      sample: true,
    },
  ];
}

export function sampleNotices(now: number): SampleNotice[] {
  const { start, end } = sampleMaintenanceWindow(now);
  const base = {
    message: "",
    link_url: null,
    is_pinned: false,
    priority: 0,
    publish_at: new Date(now - DAY).toISOString(),
    published_at: new Date(now - DAY).toISOString(),
    expires_at: new Date(end).toISOString(),
  };
  return [
    {
      ...base,
      id: "sample-maintenance",
      title: "CLIMS scheduled maintenance",
      summary: `${day(start, true)} – ${day(end, true)} for scheduled maintenance.`,
      when: `${day(start, true)} – ${day(end, true)}`,
      level: "WARNING",
      tag: "Maintenance",
      priority: 10,
      affects: ["CLIMS"],
    },
    {
      ...base,
      id: "sample-rules",
      title: "Data Validation rule changes",
      summary: null,
      when: `From ${new Intl.DateTimeFormat(undefined, { dateStyle: "medium" }).format(new Date(now + DAY))}`,
      level: "INFO",
      tag: null,
      expires_at: null,
      affects: ["Data & Statistics"],
    },
  ];
}

export function sampleRecent(now: number): Array<RecentApp & { status?: string }> {
  const { start } = sampleMaintenanceWindow(now);
  const on = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short" }).format(
    new Date(start),
  );
  return [
    { id: SAMPLE_APPS.data.id, at: now - 2 * 3_600_000 },
    { id: SAMPLE_APPS.clims.id, at: now - DAY, status: `Maintenance on ${on}` },
  ];
}

export const SAMPLE_WAITING = ["Partner Portal, approved, not switched on yet"];
export const REQUEST_ACCESS_PATH = HELP;
