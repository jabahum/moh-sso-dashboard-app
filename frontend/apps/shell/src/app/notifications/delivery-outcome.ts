import type { NotificationDelivery } from "@moh-sso/types";

/** The outbox email an email delivery was handed to. */
export type DeliveryEmail = {
  outbox_id: string;
  status: string;
  attempts: number;
  max_attempts: number;
  last_error?: string;
  sent_at?: string;
};

/**
 * A delivery as the admin API returns it. `outcome` is the status the
 * delivery reached: for an email handed to the email outbox, that email's
 * status, so an email that failed to send reads FAILED. Kept here rather than
 * in @moh-sso/types because the shell builds against the published types.
 */
export type DeliveryWithOutcome = NotificationDelivery & {
  outcome?: string;
  email?: DeliveryEmail | null;
};

export const EMAIL_OUTBOX_PATH = "/admin/emails";

/**
 * Whether the retry API accepts the delivery: a waiting one is sent now and a
 * failed one starts again. One being sent, already sent or cancelled is
 * refused, so a retry never sends a message twice.
 */
export function isRetryable(delivery: { status: string }): boolean {
  return ["PENDING", "RETRY", "FAILED"].includes(String(delivery.status).toUpperCase());
}

/** Whether the cancel API accepts the delivery: only one still waiting. */
export function isCancellable(delivery: { status: string }): boolean {
  return ["PENDING", "RETRY"].includes(String(delivery.status).toUpperCase());
}

export function deliveryOutcome(delivery: NotificationDelivery): string {
  return (delivery as DeliveryWithOutcome).outcome || delivery.status;
}

export function deliveryEmail(delivery: NotificationDelivery): DeliveryEmail | null {
  return (delivery as DeliveryWithOutcome).email ?? null;
}

/** The outbox page with this email's details open. */
export function outboxEmailPath(outboxId: string): string {
  return `${EMAIL_OUTBOX_PATH}?email=${encodeURIComponent(outboxId)}`;
}

/** The Carbon tag colour for a delivery status or outcome. */
export function deliveryStatusTagType(
  status: string,
): "green" | "red" | "magenta" | "blue" | "gray" {
  switch (String(status).toUpperCase()) {
    case "SENT":
      return "green";
    case "FAILED":
      return "red";
    case "RETRY":
      return "magenta";
    case "PENDING":
    case "PROCESSING":
      return "blue";
    default:
      return "gray";
  }
}

/** The Deliveries page showing every delivery of one notification. */
export function notificationDeliveriesPath(notificationId: string): string {
  return `/admin/notifications/deliveries?search=${encodeURIComponent(notificationId)}`;
}
