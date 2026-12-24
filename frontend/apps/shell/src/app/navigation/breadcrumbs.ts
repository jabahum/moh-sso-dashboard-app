import type { AppBreadcrumbItem } from "@moh-sso/ui";

const LABEL_MAP: Record<string, string> = {
  portal: "Portal",
  apps: "Applications",

  news: "News & Updates",

  dwh: "Data & Statistics",
  "data-visualizer": "Data Visualizer",
  "data-validation": "Data Validation",
  dashboards: "Dashboards",
  documents: "Documents",
  filesvr: "Documents",
  surveillance: "Surveillance",
  "issue-tracker": "Issue Tracker",
  "report-scheduler": "Report Scheduler",

  "case-registers": "Case Registers",
  "external-referrals": "External Referrals",
  "disease-registers": "Disease Registers",

  utilities: "Utilities",
  "self-service": "Self Service",
  timesheet: "Timesheet",
  elearning: "E-learning",
  "leave-plan": "Leave Plan",
  "absence-requests": "Absence Requests",
  "absence-dashboard": "Absence Dashboard",
  eservice: "E-Service",
  "document-upload": "Document Upload",
  "service-access": "Service Access",
  "equipment-request": "Equipment Request",

  settings: "Settings",
  profile: "Profile",
  sessions: "Active Sessions",
  security: "Security",

  rbac: "RBAC",
};

// Path prefixes that have no page of their own, so their crumb is not a link.
const UNLINKED_PATHS = new Set(["/admin/notifications"]);

function toTitleCase(segment: string): string {
  return segment
    .split("-")
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(" ");
}

function decodeSegment(segment: string): string {
  try {
    return decodeURIComponent(segment);
  } catch {
    return segment;
  }
}

function getLabel(segment: string): string {
  const mapped = LABEL_MAP[segment];
  if (mapped) return mapped;
  // A record ID such as HMIS-123 is shown as written, not title-cased.
  if (/[A-Z]/.test(segment) && /\d/.test(segment)) return decodeSegment(segment);
  return toTitleCase(segment);
}

export function buildBreadcrumbs(pathname: string): AppBreadcrumbItem[] {
  const cleanPath = pathname.split("?")[0].split("#")[0];

  const segments = cleanPath.split("/").filter(Boolean);

  const portalIndex = segments.indexOf("portal");
  const effectiveSegments = portalIndex >= 0 ? segments.slice(portalIndex) : segments;

  const items: AppBreadcrumbItem[] = [];
  let currentPath = "";

  effectiveSegments.forEach((segment, index) => {
    currentPath += `/${segment}`;

    const isLast = index === effectiveSegments.length - 1;

    items.push({
      label: getLabel(segment),
      href: isLast || UNLINKED_PATHS.has(currentPath) ? undefined : currentPath,
      current: isLast,
    });
  });

  return items;
}
