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
