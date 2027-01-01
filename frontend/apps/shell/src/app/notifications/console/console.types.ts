// Types for Admin -> Notifications. They live here, not in @moh-sso/types,
// because the shell builds against the released shared packages.

export type AdminEmailMode = "off" | "always" | "repeated";

export interface NotificationRule {
  type: string;
  label: string;
  category: string;
  severity: string;
  action_needed: boolean;
  admin_email: AdminEmailMode;
  repeat_count: number;
  repeat_window_minutes: number;
  suggested_admin_email: AdminEmailMode;
  customized: boolean;
  last_week: number;
  last_sent_at?: string;
  updated_by?: string;
  updated_at?: string;
}

export interface UpdateNotificationRuleRequest {
  type: string;
  admin_email: AdminEmailMode;
  repeat_count?: number;
  repeat_window_minutes?: number;
}

/**
 * One channel's deliveries of a row's newest notification. An announcement can
 * have thousands on one channel, so the server sends counts; `id`, `status`,
 * `last_error` and the attempts describe the delivery when there is only one.
 */
export interface NotificationActivityDelivery {
  id?: string;
  channel: string;
  /** The status the deliveries reached (for an email, its outbox email's). */
  outcome: string;
  /** The single delivery's own status: what retry and cancel act on. */
  status?: string;
  count: number;
  sent: number;
  failed: number;
  waiting: number;
  cancelled: number;
  last_error?: string;
  attempts?: number;
  max_attempts?: number;
  updated_at: string;
}

export interface NotificationActivityItem {
  notification_id: string;
  type: string;
  title: string;
  message: string;
  severity: string;
  category: string;
  action_needed: boolean;
  recipient: string;
  recipient_role?: string;
  count: number;
  first_at: string;
  last_at: string;
  deliveries: NotificationActivityDelivery[];
}

export interface NotificationActivityPage {
  items: NotificationActivityItem[];
  /** Whether another page follows; matches are not counted. */
  has_more: boolean;
  since: string;
}

export interface NotificationActivityParams {
  search?: string;
  channel?: string;
  status?: string;
  group?: boolean;
  limit?: number;
  offset?: number;
}

export interface NotificationChannelStatus {
  channel: string;
  configured: boolean;
  summary: string;
  details: Record<string, string>;
  total: number;
  sent: number;
  failed: number;
  pending: number;
  stuck: number;
  last_sent_at?: string;
}
