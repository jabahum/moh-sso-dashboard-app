import type { AdminEmailMode, NotificationActivityItem, NotificationRule } from "./console.types";

const CHANNEL_LABELS: Record<string, string> = {
  email: "Email",
  in_app: "In-app",
  sms: "SMS",
  webhook: "Webhook",
};

export const CHANNEL_ORDER = ["email", "in_app", "sms", "webhook"];

export function channelLabel(channel: string) {
  return CHANNEL_LABELS[channel] ?? channel;
}

export function statusLabel(status: string) {
  const value = status.toLowerCase();
  return value.charAt(0).toUpperCase() + value.slice(1);
}

/** The chip colour for a delivery status. */
export function statusTone(status: string): "ok" | "waiting" | "failed" | "muted" {
  switch (status.toUpperCase()) {
    case "SENT":
      return "ok";
    case "FAILED":
      return "failed";
    case "CANCELLED":
      return "muted";
    default:
      return "waiting";
  }
}

export function severityLabel(severity: string) {
  const value = severity.toLowerCase();
  if (value === "critical") return "Critical";
  if (value === "warning") return "Warning";
  return "Info";
}

export function severityTagType(severity: string): "red" | "warm-gray" | "blue" {
  const value = severity.toLowerCase();
  if (value === "critical") return "red";
  if (value === "warning") return "warm-gray";
  return "blue";
}

const shortDate = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "short",
  hour: "2-digit",
  minute: "2-digit",
});

/** "17 Dec, 08:05" */
export function formatShortDateTime(value?: string) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return shortDate.format(date);
}

function windowLabel(minutes: number) {
  if (minutes % 1440 === 0) {
    const days = minutes / 1440;
    return days === 1 ? "a day" : `${days} days`;
  }
  if (minutes % 60 === 0) {
    const hours = minutes / 60;
    return hours === 1 ? "an hour" : `${hours} hours`;
  }
  return `${minutes} minutes`;
}

/** How a rule emails admins, in words. */
export function adminEmailLabel(
  mode: AdminEmailMode,
  repeatCount = 3,
  repeatWindowMinutes = 60,
): string {
  switch (mode) {
    case "always":
      return "Email to admins every time";
    case "repeated":
      return `Email if it happens ${repeatCount} times in ${windowLabel(repeatWindowMinutes)}`;
    default:
      return "In-app only";
  }
}

export function ruleDiffersFromSuggestion(rule: NotificationRule) {
  return rule.admin_email !== rule.suggested_admin_email;
}

/** "×4 in 3 days" for a group of repeats, or "" for a single notification. */
export function repeatLabel(item: NotificationActivityItem) {
  if (item.count <= 1) return "";
  const first = new Date(item.first_at).getTime();
  const last = new Date(item.last_at).getTime();
  const days = Math.max(1, Math.ceil((last - first) / 86_400_000));
  return `×${item.count} in ${days === 1 ? "1 day" : `${days} days`}`;
}

export function recipientLabel(item: NotificationActivityItem) {
  if (item.recipient) return item.recipient;
  if (!item.recipient_role || item.recipient_role === "admin") return "Admins";
  return `Role: ${item.recipient_role}`;
}
