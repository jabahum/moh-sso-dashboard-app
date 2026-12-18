export interface User {
  id: string;
  username: string;
  email?: string;
  firstName?: string;
  lastName?: string;
  enabled: boolean;
  emailVerified: boolean;
  isAdmin: boolean;
  isActive?: boolean;
  realmRoles: string[];
  clientRoles: Record<string, string[]>;
  lastLoginAt?: string | null;
  createdAt?: string;
  updatedAt?: string;
}

export interface CreateUserPayload {
  username: string;
  email: string;
  firstName?: string;
  lastName?: string;
  enabled?: boolean;
  emailVerified?: boolean;
  realmRoles?: string[];
  clientRoles?: Record<string, string[]>;
}

/** A Keycloak sign-in session: one browser, across the applications it opened. */
export interface UserSession {
  id: string;
  ipAddress: string;
  start: number;
  lastAccess: number;
  /** Client UUID to client ID. */
  clients: Record<string, string>;
}

export type UserImportRequest = {
  offset?: number;
  csv: string;
  enabled: boolean;
  email_verified: boolean;
  review_token?: string;
};
export type UserImportRow = {
  row: number;
  username: string;
  email: string;
  first_name: string;
  last_name: string;
  status: "ready" | "invalid" | "duplicate" | "exists" | "created" | "failed" | "not_processed";
  message: string;
  user_id?: string;
};
export type UserImportResult = {
  done: boolean;
  next_offset: number;
  rows: UserImportRow[];
  ready: number;
  created: number;
  skipped: number;
  failed: number;
  review_token?: string;
};
