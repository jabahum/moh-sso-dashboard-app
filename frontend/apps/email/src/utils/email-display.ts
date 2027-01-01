import type { EmailOutboxItem } from "../types";

/** The Carbon tag colour for an outbox email's status. */
export function getStatusTagType(status?: string) {
  switch (status) {
    case "SENT":
      return "green";
    case "FAILED":
      return "red";
    case "PROCESSING":
      return "blue";
    case "RETRYING":
      return "magenta";
    case "CANCELLED":
      return "warm-gray";
    case "PENDING":
      return "gray";
    default:
      return "cool-gray";
  }
}

export function getRecipients(email?: EmailOutboxItem | null) {
  return email?.message?.to?.map((recipient) => recipient.email).join(", ") || "—";
}

export function getSubject(email?: EmailOutboxItem | null) {
  return email?.message?.subject || "—";
}
