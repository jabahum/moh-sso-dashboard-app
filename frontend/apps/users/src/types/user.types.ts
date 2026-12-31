import type { UserWorkArea } from "../components/user-directory";
export interface User {
  id: string;
  username: string;
  email?: string;
  firstName?: string;
  lastName?: string;
  phoneNumber?: string;
  jobTitle?: string;
  organisation?: string;
  enabled: boolean;
  emailVerified: boolean;
  isAdmin: boolean;
  isActive?: boolean;
  realmRoles: string[];
  clientRoles: Record<string, string[]>;
  lastLoginAt?: string | null;
  /** Keycloak still asks them for a password: not signed up yet, or a temporary one. */
  requirePwdChange?: boolean;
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
  /** An empty string clears the value when updating. */
  phoneNumber?: string;
  jobTitle?: string;
  organisation?: string;
  /**
   * @deprecated Never applied: the server ignores roles sent with a create or
   * update. Give access through the user access API (useUpdateUserAccessMutation
   * in @moh-sso/rbac). Kept so existing callers still compile.
   */
  realmRoles?: string[];
  /** @deprecated Never applied; see realmRoles. */
  clientRoles?: Record<string, string[]>;
  /** Creating only: false skips the email to set a password; left out sends it. */
  sendInvite?: boolean;
}

/**
 * What happened to the email to set a password when an account was created,
 * or enabled before its owner set one. "deferred": created disabled; it is
 * sent when the account is enabled.
 */
export type OnboardingEmailOutcome = "sent" | "failed" | "not_requested" | "deferred";

export interface ToggleUserResult {
  enabled: boolean;
  onboardingEmail?: OnboardingEmailOutcome;
}

export interface CreatedUser extends User {
  onboardingEmail?: OnboardingEmailOutcome;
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
  /** @deprecated Only the removed synchronous import (import/execute) read it. */
  offset?: number;
  request_id?: string;
  filename?: string;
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
  status:
    | "ready"
    | "invalid"
    | "duplicate"
    | "exists"
    | "created"
    | "failed"
    | "not_processed"
    | "processing";
  message: string;
  user_id?: string;
};
export type UserImportResult = {
  /** @deprecated Sent only by the removed synchronous import (import/execute). */
  done?: boolean;
  /** @deprecated Sent only by the removed synchronous import (import/execute). */
  next_offset?: number;
  rows: UserImportRow[];
  ready: number;
  created: number;
  skipped: number;
  failed: number;
  review_token?: string;
};

export type UserImportJob = {
  id: string;
  filename: string;
  status: "queued" | "running" | "completed" | "failed";
  total: number;
  processed: number;
  created: number;
  skipped: number;
  failed: number;
  enabled: boolean;
  email_verified: boolean;
  error?: string;
  created_at: string;
  updated_at: string;
  rows: UserImportRow[];
};

/** Applications given to people: which exist, and each person's client IDs. */
export interface UserApplications {
  applications: { clientId: string; displayName: string }[];
  users: Record<string, string[]>;
}

export type { UserWorkArea } from "../components/user-directory";

/** One request for a page of the Users table (GET /admin/users/directory). */
export interface UserDirectoryQuery {
  q?: string;
  status?: "all" | "active" | "disabled" | "invite-pending";
  neverLoggedIn?: boolean;
  organisation?: string;
  /** A work area (health context id): people there or within it. */
  workArea?: string;
  /** An application's client id. */
  application?: string;
  sort?: "name" | "lastLogin";
  order?: "asc" | "desc";
  page: number;
  pageSize: number;
}

/** A Users table row: the user, with the access the caller may see. */
export type UserDirectoryRow = User & {
  /** Client ids of the applications they can open (callers with rbac:read). */
  applications?: string[];
  /** Their work areas, default first (callers with health_contexts:read). */
  workAreas?: UserWorkArea[];
};

/** One page of the Users table, searched, filtered and sorted on the server. */
export interface UserDirectoryPage {
  users: UserDirectoryRow[];
  /** Users matching the filters. */
  total: number;
  /** All users. */
  allUsers: number;
  /** The page returned: the last one when the page asked for is past it. */
  page: number;
  pageSize: number;
  /** Organisations on all users, A–Z. */
  organisations: string[];
  applications?: { clientId: string; displayName: string }[];
  applicationsUnavailable?: boolean;
  workAreasUnavailable?: boolean;
}

/* Account requests from the public request form. */
export type AccountRequestStatus = "pending" | "approved" | "rejected";

export interface AccountRequest {
  id: string;
  firstName: string;
  lastName: string;
  email: string;
  phoneNumber: string;
  jobTitle: string;
  district: string;
  organisationCategory: string;
  organisation: string;
  /** Client IDs of the applications asked for. */
  applications: string[];
  status: AccountRequestStatus;
  decisionNote?: string;
  reviewedBy?: string;
  reviewedAt?: string;
  userId?: string;
  createdAt: string;
  suggestedUsername?: string;
  suggestedWorkArea?: { contextId: string; name: string };
}

export interface AccountRequestFormChoices {
  districts: string[];
  organisationCategories: string[];
  partners: string[];
  applications: { clientId: string; displayName: string }[];
}

export interface ApproveAccountRequestPayload {
  username: string;
  applications: Record<string, string[]>;
  workArea?: { contextId: string; includeBelow: boolean };
  note: string;
}

export interface ApproveAccountRequestResult {
  request: AccountRequest;
  userId: string;
  username: string;
  onboardingEmail: OnboardingEmailOutcome;
  unfinished?: string[];
}
