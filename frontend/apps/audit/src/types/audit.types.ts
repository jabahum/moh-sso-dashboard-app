export type Cursor = {
  cursor_created_at?: string | null;
  cursor_id?: string | null;
};

export type AuditListResponse = {
  items: AuditLog[];
  next_cursor: Cursor;
  has_more: boolean;
};

export type AuditActionsResponse = {
  actions: string[];
};

/** A system seen in the audit window; connected systems send their own events. */
export type AuditSystem = {
  id: string;
  connected: boolean;
};

export type AuditSystemsResponse = {
  systems: AuditSystem[];
};

/** portal: the portal's own events; application: events connected systems sent. */
export type AuditSource = "portal" | "application";

export interface AuditFilters {
  from: string;
  to: string;
  action?: string;
  user_id?: string;
  client_id?: string;
  source?: AuditSource;
  /** Part of the actor's username or user ID. */
  actor?: string;
  /** Start of the event's module. */
  module?: string;
  ip?: string;
  success?: "true" | "false";
  limit?: number;
  cursor_id?: string | null;
  cursor_created_at?: string | null;
}

export interface AuditLog {
  id: string;
  createdAt: string;
  action: string;
  username?: string | null;
  userId?: string;
  metadata: {
    ip?: string;
    method?: string;
    status?: number;
    latency_ms?: number;
    user_agent?: string;
    client_id?: string;
    success?: boolean;
    country?: string;
    city?: string;
    [key: string]: unknown;
  };
  ip?: string;
  clientId?: string;
  success?: boolean;
}
